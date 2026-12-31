package main

import (
	"encoding/json"
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestEvidence(t *testing.T) {
	h := testenv.Home(t)
	repo := filepath.Join(h, "repo")
	must := func(e error) {
		if e != nil {
			t.Fatal(e)
		}
	}
	must(exec.Command("git", "init", repo).Run())
	write := func(p, s string) { must(os.MkdirAll(filepath.Dir(p), 0700)); must(os.WriteFile(p, []byte(s), 0600)) }
	write(filepath.Join(repo, ".gitignore"), "ignored\n")
	for _, f := range []string{"one", "two", "edited", "multi", "notebook.ipynb", "ignored", "tracked"} {
		write(filepath.Join(repo, f), "test")
	}
	must(exec.Command("git", "-C", repo, "add", "tracked").Run())
	line := func(v any) string { b, e := json.Marshal(v); must(e); return string(b) + "\n" }
	stamp := time.Now().Format(time.RFC3339)
	uuid := "00000000-0000-0000-0000-000000000001.jsonl"
	write(filepath.Join(h, ".claude/projects/example", uuid),
		line(map[string]any{"cwd": repo, "timestamp": stamp, "message": map[string]any{"content": []any{
			map[string]any{"type": "tool_use", "name": "Write", "input": map[string]string{"file_path": filepath.Join(repo, "one")}},
			map[string]any{"type": "tool_use", "name": "Edit", "input": map[string]string{"file_path": filepath.Join(repo, "edited")}},
			map[string]any{"type": "tool_use", "name": "MultiEdit", "input": map[string]string{"file_path": filepath.Join(repo, "multi")}},
			map[string]any{"type": "tool_use", "name": "NotebookEdit", "input": map[string]string{"notebook_path": filepath.Join(repo, "notebook.ipynb")}},
		}}}))
	write(filepath.Join(h, ".codex/sessions/2026/01/01/rollout-2026-01-01T01-01-01-"+uuid), line(map[string]any{"type": "session_meta", "payload": map[string]string{"cwd": repo}})+line(map[string]any{"type": "response_item", "timestamp": stamp, "payload": map[string]string{"type": "custom_tool_call", "name": "apply_patch", "input": "*** Add File: two\n*** Add File: ignored\n*** Add File: tracked"}}))
	r := scan.RunWithDiscovery(h, appdir.Config{Roots: []string{repo}}, nil, false)
	n := 0
	found := map[string]bool{}
	for _, i := range r.Items {
		if i.Kind != scan.AgentFile {
			continue
		}
		n++
		found[filepath.Base(i.Path)] = true
		if i.Protected == "" || i.DefaultSelected || i.DeleteMode != scan.ReportOnly || filepath.Base(i.Path) == "tracked" || filepath.Base(i.Path) == "ignored" {
			t.Fatal(i)
		}
		p := safety.Policy{Home: h, Roots: r.Roots}
		i.Protected = ""
		for _, mode := range []scan.DeleteMode{scan.ReportOnly, scan.Permanent, scan.Trash} {
			i.DeleteMode = mode
			if p.Delete(t.Context(), i).Error == "" {
				t.Fatal("deleted report")
			}
		}
	}
	if n != 5 || !found["one"] || !found["two"] || !found["edited"] || !found["multi"] || !found["notebook.ipynb"] {
		t.Fatal(n, found)
	}
}
