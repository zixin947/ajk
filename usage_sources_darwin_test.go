package main

import (
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/clean"
	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"os"
	"path/filepath"
	"testing"
)

func TestMeterSources(t *testing.T) {
	home, _ := filepath.EvalSymlinks(testenv.Home(t))
	const cursor = "Library/Application Support/Cursor/"
	const oc = ".local/share/opencode/"
	files := []string{
		".codex/rollout-images/sub/file", ".codex/log/codex-tui.log", ".codex/state_5.sqlite", ".codex/state_5.sqlite-shm", ".codex/state_5.sqlite-wal", ".codex/state_5.sqlite-journal",
		cursor + "User/globalStorage/state.vscdb.backup", cursor + "User/workspaceStorage/a/state.vscdb", cursor + "User/workspaceStorage/b/state.vscdb-wal",
		oc + "tool-output/1", oc + "log/run", oc + "opencode.db",
		".copilot/session-store.db", ".copilot/session-state/a/events.jsonl", ".copilot/session-state/a/memo", ".copilot/logs/run",
		".gemini/history/checkpoint", ".gemini/tmp/demo/chats/session-1.json", ".gemini/tmp/demo/output",
		".claude/plugins/cache/temp_abc/part", cursor + "blob_storage/odd", "Library/Application Support/Claude/blob_storage/odd", "Library/Application Support/Codex/blob_storage/odd",
		".pi/agent/sessions/demo/1.jsonl", ".pi/agent/sessions/demo/2.jsonl",
	}
	for _, name := range append(files, cursor+"User/workspaceStorage/state.vscdb", cursor+"User/workspaceStorage/a/nested/state.vscdb", cursor+"User/globalStorage/state.vscdb.backup-wal", ".claude/plugins/cache/plugin/temp_x/other", ".codex/log/other.log") {
		path := filepath.Join(home, name)
		if os.MkdirAll(filepath.Dir(path), 0700) != nil || os.WriteFile(path, []byte("abc"), 0600) != nil {
			t.Fatal(name)
		}
	}
	if err := os.Link(filepath.Join(home, files[len(files)-1]), filepath.Join(home, ".codex/rollout-images/link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(filepath.Join(home, files[len(files)-1]), filepath.Join(home, ".pi/agent/sessions/demo/3.jsonl")); err != nil {
		t.Fatal(err)
	}
	r := scan.Run(home, appdir.Config{}, nil)
	if r.TotalBytes != int64(3*len(files)) || r.ReclaimableBytes != 0 {
		t.Fatalf("total %d want %d", r.TotalBytes, len(files)*3)
	}
	p, _ := appdir.Resolve()
	for _, i := range r.Items {
		if !scan.IsRecord(i) || i.DefaultSelected || i.DeleteMode != scan.ReportOnly {
			t.Fatal(i)
		}
		plan := clean.Plan{}
		if plan.Prepare(t.Context(), p, home, r, map[string]bool{i.ID: true}, false) == nil {
			t.Fatal(i)
		}
		policy := safety.Policy{Home: home, Roots: []string{home}}
		i.DeleteMode = scan.Permanent
		i.Protected = ""
		i.Rebuildable = true
		if policy.Delete(t.Context(), i).Error == "" {
			t.Fatal("forged delete", i)
		}
		for _, path := range []string{i.Path, filepath.Dir(i.Path)} {
			i.Path = path
			i.Kind = scan.Dependency
			if policy.Delete(t.Context(), i).Error == "" {
				t.Fatal("forged parent", path)
			}
		}
	}
	for _, name := range files {
		if _, e := os.Stat(filepath.Join(home, name)); e != nil {
			t.Fatal(name)
		}
	}
	var cfg appdir.Config
	cfg.Preferences.Agents = map[string]bool{"cursor": false}
	if got := scan.Run(home, cfg, nil).TotalBytes; got != r.TotalBytes-12 {
		t.Fatal(got)
	}
}

func TestMeterGap(t *testing.T) {
	home, _ := filepath.EvalSymlinks(testenv.Home(t))
	if err := os.MkdirAll(filepath.Join(home, ".codex"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(home, filepath.Join(home, ".codex/rollout-images")); err != nil {
		t.Fatal(err)
	}
	r := scan.Run(home, appdir.Config{}, nil)
	if len(r.Meter.Gaps) != 1 || r.Meter.Gaps[0].Code != "symlink" || r.TotalBytes != 0 {
		t.Fatal(r.Meter)
	}
}

func TestUsageHeaderConflict(t *testing.T) {
	home, _ := filepath.EvalSymlinks(testenv.Home(t))
	root := filepath.Join(home, ".copilot/session-state")
	for name, line := range map[string]string{"a": `{"data":{"context":{"cwd":"/a"}}}`, "b": `{"cwd":"/b","data":{"context":{"cwd":"/a"}}}`} {
		d := filepath.Join(root, name)
		if os.MkdirAll(d, 0700) != nil || os.WriteFile(filepath.Join(d, "events.jsonl"), []byte(line), 0600) != nil {
			t.Fatal(d)
		}
	}
	r := scan.Run(home, appdir.Config{}, nil)
	n := 0
	for c := range r.Occupancy {
		if c.Kind != "session" {
			continue
		}
		n++
		if filepath.Base(filepath.Dir(c.Item.Path)) == "b" && c.Reason != "ambiguous" {
			t.Fatal(c)
		}
	}
	if n != 2 {
		t.Fatal(n)
	}
}
