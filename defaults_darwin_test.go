package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
)

func selectionFile(t *testing.T, file, body string, old bool) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	if old {
		stamp := time.Now().Add(-45 * 24 * time.Hour)
		if err := os.Chtimes(file, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
}
func selectionProject(t *testing.T, h, name string) string {
	p := filepath.Join(h, name)
	selectionFile(t, filepath.Join(p, "package.json"), "{}", true)
	selectionFile(t, filepath.Join(p, "node_modules/sample"), "demo", true)
	old := time.Now().Add(-45 * 24 * time.Hour)
	if err := os.Chtimes(filepath.Join(p, "node_modules"), old, old); err != nil {
		t.Fatal(err)
	}
	return p
}
func selectedProject(t *testing.T, r scan.Result, p string) scan.Item {
	t.Helper()
	for _, i := range r.Items {
		if i.Path == filepath.Join(p, "node_modules") {
			return i
		}
	}
	t.Fatal("missing dependency", p, r.Warnings)
	return scan.Item{}
}
func TestNoRecordDefault(t *testing.T) {
	h := testenv.Home(t)
	for _, name := range []string{"code/old", "IdeaProjects/demo", "strange/path/to/repo"} {
		p := selectionProject(t, h, name)
		for _, roots := range [][]string{nil, {p}} {
			r := scan.Run(h, appdir.Config{Roots: []string{p}}, roots)
			if i := selectedProject(t, r, p); i.DefaultSelected || !i.NoRecord || i.Protected != "" {
				t.Errorf("unrecorded %s roots=%v selected=%v noRecord=%v protection=%q", name, roots, i.DefaultSelected, i.NoRecord, i.Protected)
			}
		}
	}
}
func TestRememberedDefault(t *testing.T) {
	h := testenv.Home(t)
	p := selectionProject(t, h, "code/demo")
	f := filepath.Join(h, ".claude/projects/demo/00000000-0000-4000-8000-000000000000.jsonl")
	selectionFile(t, f, fmt.Sprintf(`{"cwd":%q}`, p), true)
	r := scan.Run(h, appdir.Config{}, nil)
	if !selectedProject(t, r, p).DefaultSelected {
		t.Fatal("idle recorded project not selected")
	}
	r.Remember()
	if err := os.Remove(f); err != nil {
		t.Fatal(err)
	}
	for _, roots := range [][]string{nil, {p}} {
		if !selectedProject(t, scan.Run(h, appdir.Config{}, roots), p).DefaultSelected {
			t.Fatal("lost project after expiry", roots)
		}
	}
	cfg := appdir.Config{Preferences: appdir.Preferences{Agents: map[string]bool{"claudecode": false}}}
	if selectedProject(t, scan.Run(h, cfg, nil), p).DefaultSelected {
		t.Fatal("disabled source still authorized selection")
	}
}
func TestRecentVeto(t *testing.T) {
	for _, mode := range []string{"copilot", "conflict", "workbuddy", "workbuddy-ai", "gemini", "opencode", "seconds", "missing", "overlimit"} {
		t.Run(mode, func(t *testing.T) {
			h := testenv.Home(t)
			p := selectionProject(t, h, "code/recent")
			other := selectionProject(t, h, "code/idle")
			for _, d := range []string{p, other} {
				selectionFile(t, filepath.Join(h, ".pi/agent/sessions/a", filepath.Base(d)+".jsonl"), fmt.Sprintf(`{"cwd":%q}`, d), true)
			}
			switch mode {
			case "copilot", "conflict", "overlimit":
				v := fmt.Sprintf(`{"type":"session.start","data":{"context":{"cwd":%q}}}`, p)
				if mode == "conflict" {
					v = fmt.Sprintf(`{"cwd":%q,`, other) + v[1:]
				}
				if mode == "overlimit" {
					v = strings.Repeat("{}\n", 64) + v
				}
				selectionFile(t, filepath.Join(h, ".copilot/session-state/demo/events.jsonl"), v, false)
			case "workbuddy", "workbuddy-ai":
				selectionFile(t, filepath.Join(h, "."+mode, "projects/a/b/test.jsonl"), fmt.Sprintf(`{"cwd":%q}`, p), false)
			case "gemini":
				selectionFile(t, filepath.Join(h, ".gemini/tmp/hash/.project_root"), p, true)
				selectionFile(t, filepath.Join(h, ".gemini/tmp/hash/chats/session-a.json"), "{}", false)
			default:
				db := filepath.Join(h, ".local/share/opencode/opencode.db")
				selectionFile(t, db, "", false)
				now := time.Now().UnixMilli()
				if mode == "seconds" {
					now /= 1000
				}
				sql := fmt.Sprintf("CREATE TABLE session(directory TEXT, time_updated INTEGER); INSERT INTO session VALUES ('%s',%d),('%s',%d);", p, now, other, time.Now().Add(-60*24*time.Hour).UnixMilli())
				if mode == "missing" {
					sql = fmt.Sprintf("CREATE TABLE session(directory TEXT); INSERT INTO session VALUES ('%s');", p)
				}
				if b, e := exec.Command("/usr/bin/sqlite3", "-init", os.DevNull, db, sql).CombinedOutput(); e != nil {
					t.Fatal(e, string(b))
				}
			}
			for _, roots := range [][]string{nil, {filepath.Join(h, "code")}} {
				r := scan.Run(h, appdir.Config{}, roots)
				if i := selectedProject(t, r, p); i.DefaultSelected || i.Protected != "" {
					t.Errorf("recent or unknown still selected or blocked: %s %v", mode, roots)
				}
				if mode != "overlimit" && mode != "conflict" && !selectedProject(t, r, other).DefaultSelected {
					t.Errorf("unrelated project blocked %s %v", mode, roots)
				}
			}
		})
	}
}
func TestVetoOnly(t *testing.T) {
	h := testenv.Home(t)
	p := selectionProject(t, h, "code/fresh")
	outside := selectionProject(t, h, "unlisted/deeper/than/shallow")
	for k, d := range []string{p, outside} {
		selectionFile(t, filepath.Join(h, fmt.Sprintf(".workbuddy/projects/deep/%d.jsonl", k)), fmt.Sprintf(`{"cwd":%q}`, d), true)
		selectionFile(t, filepath.Join(h, fmt.Sprintf(".copilot/session-state/%d/events.jsonl", k)), fmt.Sprintf(`{"type":"session.start","data":{"context":{"cwd":%q}}}`, d), true)
		selectionFile(t, filepath.Join(h, fmt.Sprintf(".gemini/tmp/%d/.project_root", k)), d, true)
		selectionFile(t, filepath.Join(h, fmt.Sprintf(".gemini/tmp/%d/chats/session-a.json", k)), "{}", true)
	}
	r := scan.Run(h, appdir.Config{}, nil)
	r.Remember()
	if i := selectedProject(t, r, p); i.DefaultSelected || len(i.Project.Agents) != 0 {
		t.Fatal(i)
	}
	for _, i := range r.Items {
		if strings.HasPrefix(i.Path, outside+"/") {
			t.Fatal("expanded scope")
		}
	}
	paths, _ := appdir.Resolve()
	data, e := os.ReadFile(filepath.Join(paths.State, "projects.json"))
	if e != nil || !json.Valid(data) || strings.Contains(string(data), outside) || strings.Contains(string(data), p) {
		t.Fatal("persisted veto", e)
	}
}

func TestOldVetoDoesNotSupplyMissingActivity(t *testing.T) {
	h := testenv.Home(t)
	project := filepath.Join(h, "code", "empty")
	dir := filepath.Join(project, ".pytest_cache")
	selectionFile(t, filepath.Join(dir, "CACHEDIR.TAG"), "Signature: 8a477f597d28d172789f06886806bc55", true)
	old := time.Now().Add(-45 * 24 * time.Hour)
	if e := os.Chtimes(dir, old, old); e != nil {
		t.Fatal(e)
	}
	db := filepath.Join(h, ".local/share/opencode/opencode.db")
	selectionFile(t, db, "", false)
	sql := fmt.Sprintf("CREATE TABLE session(directory TEXT, time_updated INTEGER); INSERT INTO session VALUES ('%s',%d);", project, old.UnixMilli())
	if b, e := exec.Command("/usr/bin/sqlite3", "-init", os.DevNull, db, sql).CombinedOutput(); e != nil {
		t.Fatal(e, string(b))
	}
	r := scan.Run(h, appdir.Config{}, nil)
	for _, i := range r.Items {
		if i.Path == dir {
			if i.DefaultSelected || r.ReclaimableBytes != 0 {
				t.Fatal("supplemental timestamp enabled cleanup")
			}
			return
		}
	}
	t.Fatal("missing test output")
}
