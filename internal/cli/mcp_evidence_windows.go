package cli

import (
	"context"
	"crypto/rand"
	"errors"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zixin947/ajk/internal/dupes"
)

// An allowlist, not a marshaled Report. No commands, conversation text,
// absolute paths, warning strings, cleanup IDs or references to the scanner.
type evidenceGroup struct {
	Group      string   `json:"group"`
	Source     string   `json:"source" jsonschema:"review 只读线索；candidate 需人工选择的候选，并不代表可安全删除"`
	Kind       string   `json:"kind"`
	Path       string   `json:"path" jsonschema:"项目相对路径；分组只涉及清单中的成员"`
	Files      int      `json:"files"`
	Bytes      int64    `json:"bytes"`
	HasList    bool     `json:"hasList"`
	Examples   []string `json:"examples,omitempty"`
	Agent      string   `json:"agent,omitempty"`
	At         string   `json:"at,omitempty" jsonschema:"关联运行或任务结束时间，不是任务标识"`
	Script     string   `json:"script,omitempty"`
	Launcher   string   `json:"launcher,omitempty"`
	Index      string   `json:"index,omitempty"`
	Sidecars   int      `json:"sidecars,omitempty"`
	Referenced bool     `json:"referenced" jsonschema:"曾被提及或引用；false 也不能证明已无用途"`
	Protection string   `json:"protection,omitempty" jsonschema:"非空表示必须保留：ancestor 上级目录，source 可能是原始输入，reproduce 复现线索，retained 保留或引用"`
	Peer       string   `json:"peer,omitempty" jsonschema:"相关项目路径，非清理目标"`
	Matched    int      `json:"matched,omitempty" jsonschema:"通过内容核对的文件或归档成员数量"`
	Evidence   string   `json:"evidence,omitempty"`
	Signs      []string `json:"signs,omitempty"`
	Keep       string   `json:"keep,omitempty" jsonschema:"可能保留的另一份；快速比对并非完整内容核验"`
	LastUse    string   `json:"lastUse,omitempty"`
}

type evidenceSnapshot struct {
	index    *investigation
	key      string
	at       string
	groups   []evidenceGroup
	names    map[string][]string
	warnings int
}

func projectEvidence(root string, r *dupes.Report, gaps int) *evidenceSnapshot {
	s := &evidenceSnapshot{
		key: rand.Text(), at: time.Now().UTC().Format(time.RFC3339), groups: []evidenceGroup{},
		names: map[string][]string{}, warnings: gaps + len(r.Warnings),
	}
	relative := func(path string) string {
		if path == "" {
			return ""
		}
		rel, err := filepath.Rel(root, path)
		if err != nil || !filepath.IsLocal(rel) {
			s.warnings++
			return ""
		}
		return filepath.ToSlash(rel)
	}
	add := func(g evidenceGroup, names []string) {
		if g.Path == "" {
			return
		}
		g.Group = s.key + ":" + strconv.Itoa(len(s.groups))
		if len(names) != 0 {
			for i, name := range names {
				if !filepath.IsLocal(name) || filepath.Clean(name) != filepath.FromSlash(name) {
					s.warnings++
					return
				}
				names[i] = filepath.ToSlash(name)
			}
			g.HasList = true
			g.Examples = names[:min(3, len(names))]
			s.names[g.Group] = names
		}
		s.groups = append(s.groups, g)
	}
	for _, v := range r.Review {
		g := evidenceGroup{
			Source: "review", Kind: v.Kind, Path: relative(v.Path), Agent: v.Agent,
			Files: max(1, len(v.Names)), Bytes: v.Bytes, At: v.At.UTC().Format(time.RFC3339),
			Script: relative(v.Script), Launcher: relative(v.Launcher), Index: relative(v.Index),
			Sidecars: v.Sidecars, Referenced: v.Referenced, Protection: v.Protection, Evidence: v.Evidence,
			Peer: relative(v.Peer), Matched: v.Matched,
		}
		switch why := reviewWords[v.Evidence]; {
		case why != "":
			g.Signs = []string{why}
		case v.Kind == "script":
			g.Signs = []string{"临时脚本实际运行，至少一周未见复用，未发现静态引用"}
		case v.Index != "":
			g.Signs = []string{"同一任务的清单列出了文件，未确认具体写入命令"}
		default:
			g.Signs = []string{"文件与成功运行的输出和时间吻合"}
		}
		add(g, slices.Clone(v.Names))
	}
	for _, u := range r.Units {
		g := evidenceGroup{
			Source: "candidate", Kind: u.Kind, Path: relative(u.Path), Keep: relative(u.Keep),
			Files: u.Files, Bytes: u.Bytes, Referenced: u.Mentioned > 0, Evidence: u.Why,
		}
		if why := whys[u.Why]; why != "" {
			g.Signs = append(g.Signs, why)
		}
		for _, sign := range u.Signs {
			if text := signWords[sign]; text != "" {
				g.Signs = append(g.Signs, text)
			}
		}
		if u.Since != nil {
			g.LastUse = u.Since.UTC().Format(time.RFC3339)
		}
		add(g, nil)
	}
	return s
}

type evidenceReader struct {
	mu   sync.Mutex
	load func(context.Context) (*evidenceSnapshot, error)
	snap *evidenceSnapshot
}

type listInput struct {
	Cursor  string `json:"cursor,omitempty" jsonschema:"下一页用上一次返回的 nextCursor，首页省略"`
	Refresh bool   `json:"refresh,omitempty" jsonschema:"仅在项目变化时从首页重新扫描，使旧分组和游标失效"`
}

type evidencePage struct {
	Snapshot   string          `json:"snapshot,omitempty" jsonschema:"调查工具必须传入此编号，刷新后失效"`
	ScannedAt  string          `json:"scannedAt"`
	Warnings   int             `json:"warnings" jsonschema:"非零表示扫描有缺口，须说明不确定性；详情只在本机查看"`
	Total      int             `json:"total"`
	Groups     []evidenceGroup `json:"groups"`
	NextCursor string          `json:"nextCursor,omitempty"`
}

func (r *evidenceReader) list(ctx context.Context, _ *mcp.CallToolRequest, in listInput) (*mcp.CallToolResult, evidencePage, error) {
	var page evidencePage
	if !r.mu.TryLock() {
		return nil, page, errors.New("正在读取项目，请稍后重试")
	}
	defer r.mu.Unlock()
	if in.Cursor != "" && (in.Refresh || r.snap == nil) {
		return nil, page, errors.New("请从首页开始")
	}
	if r.snap == nil || in.Refresh {
		r.snap = nil
		s, err := r.load(ctx)
		if err != nil || ctx.Err() != nil {
			// Scanner errors can name sessions and files in other projects.
			return nil, page, errors.New("无法完成扫描，请在本机检查项目和会话是否可读")
		}
		r.snap = s
	}
	s := r.snap
	start := 0
	if in.Cursor != "" {
		key, offset, _ := strings.Cut(in.Cursor, "/")
		n, err := strconv.Atoi(offset)
		if key != s.key || err != nil || n <= 0 || n >= len(s.groups) {
			return nil, page, errors.New("游标无效或已过期，请从首页开始")
		}
		start = n
	}
	end := min(len(s.groups), start+12)
	page = evidencePage{ScannedAt: s.at, Warnings: s.warnings, Total: len(s.groups), Groups: s.groups[start:end]}
	if s.index != nil {
		page.Snapshot = s.key
	}
	if end < len(s.groups) {
		page.NextCursor = s.key + "/" + strconv.Itoa(end)
	}
	return nil, page, nil
}

type filesInput struct {
	Group  string `json:"group" jsonschema:"来自当前 ajk_evidence 快照且 hasList 为 true 的 group"`
	Offset int    `json:"offset,omitempty" jsonschema:"首页为 0，下一页用 nextOffset"`
}

type filePage struct {
	Group      string   `json:"group"`
	Total      int      `json:"total"`
	Names      []string `json:"names"`
	NextOffset int      `json:"nextOffset,omitempty"`
}

func (r *evidenceReader) files(_ context.Context, _ *mcp.CallToolRequest, in filesInput) (*mcp.CallToolResult, filePage, error) {
	var page filePage
	if !r.mu.TryLock() {
		return nil, page, errors.New("正在读取项目，请稍后重试")
	}
	defer r.mu.Unlock()
	if r.snap == nil || len(r.snap.names[in.Group]) == 0 {
		return nil, page, errors.New("分组无效或没有文件清单，请先查看 ajk_evidence")
	}
	names := r.snap.names[in.Group]
	if in.Offset < 0 || in.Offset >= len(names) {
		return nil, page, errors.New("文件偏移量越界")
	}
	end := min(len(names), in.Offset+50)
	page = filePage{Group: in.Group, Total: len(names), Names: names[in.Offset:end]}
	if end < len(names) {
		page.NextOffset = end
	}
	return nil, page, nil
}
