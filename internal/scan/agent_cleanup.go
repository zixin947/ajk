package scan

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/zixin947/ajk/internal/agent"
	"github.com/zixin947/ajk/internal/appdir"
)

const (
	AgentVersion Kind = "agent-version"
	AgentCache   Kind = "agent-cache"
)

func (i *Item) AgentCleanup() bool { return i.Kind == AgentVersion || i.Kind == AgentCache }
func (s *scanner) agentCleanup() {
	if runtime.GOOS != "darwin" {
		return
	}
	home, e := filepath.EvalSymlinks(s.home)
	if e != nil {
		return
	}
	for _, p := range s.plugins {
		for _, i := range agentTargets(home, p.ID, "", "") {
			if i.StorageKind == "blob" {
				s.result.Meter.put(i.ID, Source{Location: i.Path})
			}
			s.result.Items = append(s.result.Items, i)
		}
	}
}

// AgentAllowed derives the allowlist again instead of trusting item fields.
// After the atomic rename, the staging name stands in for the original one.
func AgentAllowed(home string, i Item, stage string) bool {
	if runtime.GOOS != "darwin" || !i.DirectCleanup() || i.DeleteMode != Permanent || !i.Rebuildable {
		return false
	}
	h, e := filepath.EvalSymlinks(home)
	if e != nil {
		return false
	}
	if stage != "" && (!strings.HasPrefix(filepath.Base(stage), "."+filepath.Base(i.Path)+".ajk-deleting-") || filepath.Dir(stage) != filepath.Dir(i.Path)) {
		return false
	}
	if i.Kind == ToolCache {
		return toolAllowed(h, i, stage)
	}
	for _, v := range agentTargets(h, i.Agent, i.Path, stage) {
		if v.DeleteMode == Permanent && v.Path == i.Path && v.ID == i.ID && v.Kind == i.Kind && v.Version == i.Version && v.StorageKind == i.StorageKind && i.SameBlob(v) {
			return true
		}
	}
	return false
}

func agentArtifact(home, agent, path, version string) Item {
	i := Item{ID: fmt.Sprintf("%x", sha256.Sum256([]byte(path))), Path: path, Agent: agent, Version: version, Project: Project{Root: home, Name: "Agent 程序和缓存"}, Kind: AgentVersion, DeleteMode: Permanent, Rebuildable: true, Notice: "旧版程序，删除后无法撤销"}
	if agent == "cursor" && version != "" {
		i.DeleteMode = ReportOnly
		i.Protected = "无法核实 Cursor 旧版目录是否改动"
		i.Notice = "没有可核实的安装完成时间或本地文件清单"
	}
	if version == "" {
		i.Kind = AgentCache
		i.Notice = "OpenCode 会按需重新下载依赖，离线时可能无法使用"
	}
	return i
}

var releaseNumber = regexp.MustCompile(`^(0|[1-9][0-9]{0,6})\.(0|[1-9][0-9]{0,6})\.(0|[1-9][0-9]{0,6})$`)
var cursorRelease = regexp.MustCompile(`^[0-9]{4}\.[0-9]{2}\.[0-9]{2}-[a-f0-9]{7,40}$`)

func executableFile(path string) bool {
	f, e := os.Lstat(path)
	return e == nil && f.Mode().IsRegular() && f.Size() > 0 && f.Mode().Perm()&0100 != 0
}

var cursorBlob func(home, root, original, stage string) *Item
var standaloneTargets func(string, string, string) []Item

func agentTargets(home, agent, original, stage string) []Item {
	var out []Item
	if agent == "codex" && standaloneTargets != nil {
		out = standaloneTargets(home, original, stage)
	} else {
		out = cliTargets(home, agent, original, stage)
	}
	app := map[string]string{"claudecode": "Claude", "codex": "Codex", "cursor": "Cursor"}[agent]
	if app == "" {
		return out
	}
	root := filepath.Join(home, "Library/Application Support", app)
	if !realDir(root) {
		return out
	}
	if agent == "cursor" && cursorBlob != nil {
		if i := cursorBlob(home, root, original, stage); i != nil {
			out = append(out, *i)
		}
	}
	for _, name := range []string{"Cache", "Code Cache", "GPUCache"} {
		path := filepath.Join(root, name)
		actual := path
		if path == original && stage != "" {
			actual = stage
		}
		if !realDir(actual) {
			continue
		}
		i := agentArtifact(home, agent, path, "")
		i.Notice = app + " 桌面版网页缓存，退出应用后可清理"
		out = append(out, i)
	}
	return out
}
func cliTargets(home, agent, original, stage string) []Item {
	var dir string
	var bins []string
	switch agent {
	case "opencode":
		root := filepath.Join(home, ".cache/opencode")
		if !realDir(root) || !marker(root, "package.json") || !marker(root, "version") {
			return nil
		}
		path := filepath.Join(root, "node_modules")
		actual := path
		if stage != "" {
			actual = stage
		}
		if !realDir(actual) {
			return nil
		}
		return []Item{agentArtifact(home, agent, path, "")}
	case "claudecode":
		dir = "claude"
		bins = []string{"claude"}
		staging := filepath.Join(home, ".cache/claude/staging")
		if _, e := os.Lstat(staging); !os.IsNotExist(e) {
			if !realDir(staging) {
				return nil
			}
			if entries, e := os.ReadDir(staging); e != nil || len(entries) > 0 {
				return nil
			}
		}
	case "cursor":
		dir = "cursor-agent"
		bins = []string{"cursor-agent", "agent"}
	default:
		return nil
	}
	root := filepath.Join(home, ".local/share", dir, "versions")
	if !realDir(root) {
		return nil
	}
	var current string
	for _, bin := range bins {
		link := filepath.Join(home, ".local/bin", bin)
		st, e := os.Lstat(link)
		if e != nil || st.Mode()&os.ModeSymlink == 0 {
			return nil
		}
		target, e := filepath.EvalSymlinks(link)
		if e != nil || !executableFile(target) || current != "" && target != current {
			return nil
		}
		current = target
	}
	if agent == "cursor" {
		if filepath.Base(current) != "cursor-agent" {
			return nil
		}
		current = filepath.Dir(current)
	}
	if filepath.Dir(current) != root {
		return nil
	}
	list, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	// Ambiguous ordering, incomplete installs and unknown entries fail closed.
	type release struct{ name, key string }
	var versions []release
	keys := map[string]bool{}
	for _, entry := range list {
		name := entry.Name()
		actual := filepath.Join(root, name)
		if stage != "" && actual == stage {
			name = filepath.Base(original)
		}
		key := ""
		if agent == "cursor" {
			if !cursorRelease.MatchString(name) || !entry.IsDir() || !executableFile(filepath.Join(actual, "cursor-agent")) {
				return nil
			}
			key = name[:10]
			if _, e := time.Parse("2006.01.02", key); e != nil {
				return nil
			}
		} else {
			if !releaseNumber.MatchString(name) || !executableFile(actual) {
				return nil
			}
			for _, part := range strings.Split(name, ".") {
				n, _ := strconv.Atoi(part)
				key += fmt.Sprintf("%07d", n)
			}
		}
		if keys[key] {
			return nil
		}
		keys[key] = true
		versions = append(versions, release{name, key})
	}
	slices.SortFunc(versions, func(a, b release) int { return strings.Compare(a.key, b.key) })
	if len(versions) < 3 || versions[len(versions)-1].name != filepath.Base(current) {
		return nil
	}
	var out []Item
	for _, v := range versions[:len(versions)-2] {
		out = append(out, agentArtifact(home, agent, filepath.Join(root, v.name), v.name))
	}
	return out
}

// ProtectBlob converts every failed inspection to a display-only row.
// In particular a whitelisted or stale result never regains authority.
func (i *Item) ProtectBlob() {
	if i.Kind != AgentCache || i.StorageKind != "blob" {
		return
	}
	i.DefaultSelected = false
	switch {
	case i.Protected == "白名单":
		i.BlobState = "protected"
	case i.BlobState == "invalid":
	case i.Size.Status != "complete" || i.Protected == "占用状态未知" || i.Protected == "Cursor 运行状态未知":
		i.BlobState = "unknown"
	case i.Protected == "Cursor 正在运行":
		i.BlobState = "running"
	case i.Protected == "正被占用":
		i.BlobState = "busy"
	case i.Protected != "" && i.BlobState == "ready":
		i.BlobState = "protected"
	}
	if i.BlobState != "ready" || i.Protected != "" {
		i.DeleteMode = ReportOnly
		i.Rebuildable = false
		if i.Protected == "" {
			i.Protected = "无法确认临时文件状态"
		}
	}
}

// A cached or changed layout cannot grant permission, even under the same ID.
func (i Item) SameBlob(fresh Item) bool {
	if i.StorageKind != "blob" {
		return fresh.StorageKind != "blob"
	}
	return i.Kind == AgentCache && fresh.Kind == AgentCache && i.BlobState == "ready" && i.Protected == "" && i.Size.Status == "complete" && i.blobVersion != "" && i.blobVersion == fresh.blobVersion && i.blobProof != "" && i.blobProof == fresh.blobProof
}

// CursorRemainder measures just the fixed location after an attempted
// deletion. It cannot discover projects or create a new growth observation.
func CursorRemainder(ctx context.Context, home string, c appdir.Config) Result {
	if collectStorage == nil || cursorBlob == nil {
		return Result{}
	}
	s := newScanner()
	s.ctx = ctx
	s.home = home
	s.plugins = slices.DeleteFunc(s.plugins, func(p agent.Plugin) bool { return p.ID != "cursor" })
	for j, p := range s.plugins {
		s.plugins[j].Storage = slices.DeleteFunc(slices.Clone(p.Storage), func(l agent.Storage) bool { return l.Kind != "blob" })
	}
	if len(s.plugins) == 0 {
		return Result{}
	}
	h, e := filepath.EvalSymlinks(home)
	if e != nil {
		return Result{Meter: Meter{Gaps: []Gap{{"cursor", "blob", filepath.Join(home, "Library/Application Support/Cursor/blob_storage"), "io"}}}}
	}
	s.addCursorBlob(h, c)
	collectStorage(s)
	measureContext(ctx, &s.result, func(int, int) {})
	return s.result
}

func (s *scanner) addCursorBlob(h string, c appdir.Config) {
	if i := cursorBlob(h, filepath.Join(h, "Library/Application Support/Cursor"), "", ""); i != nil {
		s.result.Meter.put(i.ID, Source{Location: i.Path})
		if Protected(c.Protect, *i) {
			i.Protected = "白名单"
		}
		s.result.Items = append(s.result.Items, *i)
	}
}
