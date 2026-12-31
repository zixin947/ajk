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

func TestActivityScope(t *testing.T) {
	for _, mode := range []string{"wal", "no-table", "symlink", "bad-header", "huge-header"} {
		t.Run(mode, func(t *testing.T) {
			h := testenv.Home(t)
			p := selectionProject(t, h, "code/idle")
			q := selectionProject(t, h, "code/active")
			for _, d := range []string{p, q} {
				selectionFile(t, filepath.Join(h, ".claude/projects", filepath.Base(d), "00000000-0000-4000-8000-000000000001.jsonl"), fmt.Sprintf(`{"cwd":%q}`, d), true)
			}
			switch mode {
			case "wal", "no-table":
				db := filepath.Join(h, ".local/share/opencode/opencode.db")
				selectionFile(t, db, "", false)
				sql := "CREATE TABLE other(v);"
				if mode == "wal" {
					sql = fmt.Sprintf("CREATE TABLE session(directory TEXT,time_updated INTEGER); INSERT INTO session VALUES ('%s', %d);", q, time.Now().Add(-60*24*time.Hour).UnixMilli())
				}
				if b, err := exec.Command("/usr/bin/sqlite3", "-init", os.DevNull, db, sql).CombinedOutput(); err != nil {
					t.Fatal(err, string(b))
				}
				if mode == "wal" {
					selectionFile(t, db+"-wal", "uncheckpointed", false)
				}
			case "symlink":
				if err := os.Symlink(filepath.Join(h, "code"), filepath.Join(h, ".copilot")); err != nil {
					t.Fatal(err)
				}
			default:
				f := filepath.Join(h, ".copilot/session-state")
				b := "{"
				if mode == "huge-header" {
					b = strings.Repeat("x", 1<<20)
				}
				selectionFile(t, filepath.Join(f, "a/events.jsonl"), b, false)
				selectionFile(t, filepath.Join(f, "b/events.jsonl"), fmt.Sprintf(`{"cwd":%q}`, p), true)
				selectionFile(t, filepath.Join(f, "c/events.jsonl"), fmt.Sprintf(`{"data":{"context":{"cwd":%q}}}`, q), false)
			}
			for _, roots := range [][]string{nil, {filepath.Join(h, "code")}} {
				r := scan.Run(h, appdir.Config{}, roots)
				// The second Copilot header links p to this source. An oversized
				// first header makes its activity incomplete, even if p looks old.
				wantIdle := mode != "wal" && mode != "huge-header"
				if selectedProject(t, r, p).DefaultSelected != wantIdle {
					t.Error("incorrect default for idle project", roots)
				}
				if mode != "no-table" && mode != "symlink" && selectedProject(t, r, q).DefaultSelected {
					t.Error("activity or uncertainty ignored", roots)
				}
			}
		})
	}
}

func TestClaudeHistory(t *testing.T) {
	h := testenv.Home(t)
	p := selectionProject(t, h, "code/idle")
	q := selectionProject(t, h, "code/recent")
	missing := selectionProject(t, h, "code/unknown")
	outside := selectionProject(t, h, "unlisted/deep/root/elsewhere")
	old := time.Now().Add(-50 * 24 * time.Hour).UnixMilli()
	now := time.Now().UnixMilli()
	f := filepath.Join(h, ".claude/history.jsonl")
	row := func(root string, stamp int64) string {
		return fmt.Sprintf(`{"display":"private-text","pastedContents":{},"project":%q,"timestamp":%d}`+"\n", root, stamp)
	}
	selectionFile(t, f, row(p, old)+row(q, now)+row(q, old)+row(missing, old)+row(missing, now/1000)+row(outside, old), true)
	for _, roots := range [][]string{nil, {filepath.Join(h, "code")}} {
		r := scan.Run(h, appdir.Config{}, roots)
		if i := selectedProject(t, r, p); !i.DefaultSelected || i.NoRecord || i.Agent != "" || len(i.Project.Agents) != 0 {
			t.Error("old history should enable only the existing idle candidate", roots)
		}
		i := selectedProject(t, r, q)
		at, err := time.Parse(time.RFC3339Nano, i.ProjectActivity)
		if i.DefaultSelected || i.NoRecord || err != nil || at.UnixMilli() != now {
			t.Error("recent timestamp lost", roots)
		}
		if selectedProject(t, r, missing).DefaultSelected {
			t.Error("invalid unit authorized default")
		}
		body, _ := json.Marshal(r)
		if strings.Contains(string(body), "private-text") || strings.Contains(string(body), outside) {
			t.Error("leaked prompt or expanded scan roots")
		}
		r.Remember()
		paths, _ := appdir.Resolve()
		data, _ := os.ReadFile(filepath.Join(paths.State, "projects.json"))
		if strings.Contains(string(data), "private-text") || strings.Contains(string(data), p) {
			t.Error("history persisted")
		}
	}
	disabled := appdir.Config{Preferences: appdir.Preferences{Agents: map[string]bool{"claudecode": false}}}
	if selectedProject(t, scan.Run(h, disabled, nil), p).DefaultSelected {
		t.Error("used disabled history")
	}
}

func TestHistoryTruncationScoped(t *testing.T) {
	h := testenv.Home(t)
	p := selectionProject(t, h, "code/claude")
	other := selectionProject(t, h, "code/pi")
	selectionFile(t, filepath.Join(h, ".claude/projects/demo/00000000-0000-4000-8000-000000000001.jsonl"), fmt.Sprintf(`{"cwd":%q}`, p), true)
	selectionFile(t, filepath.Join(h, ".pi/agent/sessions/a/session.jsonl"), fmt.Sprintf(`{"cwd":%q}`, other), true)
	f := filepath.Join(h, ".claude/history.jsonl")
	selectionFile(t, f, "", false)
	if err := os.Truncate(f, (32<<20)+1); err != nil {
		t.Fatal(err)
	}
	for _, roots := range [][]string{nil, {filepath.Join(h, "code")}} {
		r := scan.Run(h, appdir.Config{}, roots)
		if selectedProject(t, r, p).DefaultSelected || !selectedProject(t, r, other).DefaultSelected {
			t.Fatal("history truncation not isolated", roots)
		}
	}
}
