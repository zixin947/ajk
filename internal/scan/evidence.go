package scan

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type evidence struct {
	Timestamp time.Time
	Message   struct{ Content json.RawMessage }
	Payload   struct{ Type, Name, Input string }
}

func (e evidence) writes(owner string) []string {
	var out []string
	if owner == "claudecode" {
		var blocks []struct {
			Type, Name string
			Input      struct {
				FilePath     string `json:"file_path"`
				NotebookPath string `json:"notebook_path"`
			}
		}
		if json.Unmarshal(e.Message.Content, &blocks) == nil {
			for _, b := range blocks {
				if b.Type != "tool_use" {
					continue
				}
				switch b.Name {
				case "Write", "Edit", "MultiEdit":
					out = append(out, b.Input.FilePath)
				case "NotebookEdit":
					out = append(out, b.Input.NotebookPath)
				}
			}
		}
	}
	if owner == "codex" && e.Payload.Type == "custom_tool_call" && e.Payload.Name == "exec" {
		toolCalls(e.Payload.Input, "apply_patch", func(p, _ string) {
			e.Payload.Name = "apply_patch"
			e.Payload.Input = p
			out = append(out, e.writes(owner)...)
		})
	} else if owner == "codex" && e.Payload.Type == "custom_tool_call" && e.Payload.Name == "apply_patch" {
		for _, line := range strings.Split(e.Payload.Input, "\n") {
			if name, ok := strings.CutPrefix(line, "*** Add File: "); ok && !strings.Contains(name, "${") {
				out = append(out, name)
			}
		}
	}
	return out
}

func mayContainFileMutation(line []byte) bool {
	return bytes.Contains(line, []byte("Write")) ||
		bytes.Contains(line, []byte("Edit")) ||
		bytes.Contains(line, []byte("apply_patch"))
}

func (s *scanner) recentEvidence(since time.Time) {
	// platformWrites remembers what it read, and reads what is new in any case.
	if since.IsZero() || platformWrites != nil {
		return
	}
	var recent []Item
	for _, v := range s.result.Items {
		if s.ctx.Err() != nil {
			return
		}
		if v.Kind != AgentSession {
			recent = append(recent, v)
			continue
		}
		if info, e := os.Lstat(v.Path); e == nil && !info.ModTime().Before(since) {
			recent = append(recent, v)
		}
	}
	// Use a private slice. Only carry forward restrictions on products.
	r := newScanner()
	r.ctx = s.ctx
	r.result.Roots = s.result.Roots
	r.result.Items = recent
	r.evidence()
	for _, i := range r.result.Items {
		if i.Protected == "包含仅报告文件" {
			for j := range s.result.Items {
				if s.result.Items[j].ID == i.ID {
					s.result.Items[j].Protected = i.Protected
				}
			}
		}
	}
}
func (s *scanner) evidence() {
	seen := map[string]Item{}
	budget := int64(128 << 20)
	records := s.result.Items
	if platformWrites != nil {
		seen, records = platformWrites(s), nil
	}
	for _, record := range records {
		if s.ctx.Err() != nil {
			return
		}
		if (record.Agent != "codex" && record.Agent != "claudecode") || record.Kind != AgentSession || record.Project.Root == "" {
			continue
		}
		cwd, e := filepath.EvalSymlinks(record.Project.Root)
		if e != nil {
			continue
		}
		allowed := false
		for _, root := range s.result.Roots {
			if contains(root, cwd) {
				allowed = true
				break
			}
		}
		if !allowed {
			continue
		}
		if budget <= 0 {
			s.warn(fmt.Errorf("文件归因已达读取上限"))
			break
		}
		f, e := os.Open(record.Path)
		if e != nil {
			continue
		}
		reader, close, e := RecordReader(f)
		if e != nil {
			f.Close()
			continue
		}
		limit := min(budget, int64(4<<20))
		lr := &io.LimitedReader{R: reader, N: limit}
		lines := bufio.NewScanner(lr)
		lines.Buffer(nil, 1<<20)
		for s.ctx.Err() == nil && lines.Scan() {
			raw := lines.Bytes()
			if !mayContainFileMutation(raw) {
				continue
			}
			var event evidence
			if json.Unmarshal(raw, &event) != nil || event.Timestamp.IsZero() {
				continue
			}
			for _, name := range event.writes(record.Agent) {
				if name == "" {
					continue
				}
				if !filepath.IsAbs(name) {
					name = filepath.Join(cwd, name)
				}
				path, e := filepath.EvalSymlinks(name)
				if e != nil || !contains(cwd, path) {
					continue
				}
				info, e := os.Lstat(path)
				if e != nil || !info.Mode().IsRegular() {
					continue
				}
				if prev, ok := seen[path]; ok && !event.Timestamp.Before(*prev.CreatedAt) {
					continue
				}
				rel, e := filepath.Rel(cwd, path)
				if e != nil {
					continue
				}
				output, e := git(s.ctx, cwd, "--literal-pathspecs", "ls-files", "--others", "--exclude-standard", "-z", "--", filepath.ToSlash(rel))
				if e != nil || output != filepath.ToSlash(rel)+"\x00" {
					continue
				}
				seen[path] = Item{Path: path, ID: fmt.Sprintf("%x", sha256.Sum256([]byte(path))), Agent: record.Agent, Project: record.Project, Kind: AgentFile, DeleteMode: ReportOnly, Protected: "Agent 写入证据，仅报告", Session: filepath.Base(record.Path), CreatedAt: &event.Timestamp}
			}
		}
		budget -= limit - lr.N
		close()
		f.Close()
	}
	for path, item := range seen {
		for n, parent := range s.result.Items {
			if (parent.Kind.BuildLike() || parent.Kind == Dependency) && contains(parent.Path, path) {
				s.result.Items[n].Protected = "包含仅报告文件"
			}
		}
		s.result.Items = append(s.result.Items, item)
	}
}
