package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/clean"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"github.com/zixin947/ajk/internal/trend"
)

func TestSharedDatabases(t *testing.T) {
	h := testenv.Home(t)
	roots := map[string]string{
		".codex/goals_1.sqlite": "codex", ".codex/queue_1.sqlite": "codex", ".codex/turn_metadata_1.sqlite": "codex", ".codex/thread_history_1.sqlite": "codex", ".codex/memories_1.sqlite": "codex", ".codex/future_29.sqlite": "codex", ".codex/other.db": "codex",
		".t3/userdata/statev2.sqlite": "t3", ".gemini/antigravity-cli/conversation_summaries.db": "antigravity", ".local/share/devin/cli/sessions.db": "devin", ".hermes/state.db": "hermes", ".minimax/v2/sqlite/runtime-state.sqlite": "minimax", ".zcode/cli/db/db.sqlite": "zcode", ".sankuai/CatPawAI/sqliteDB/globalCache.sqlite": "catpaw", ".local/share/opencode/opencode.db": "opencode",
	}
	expected := map[string]string{}
	for path, agent := range roots {
		for _, suffix := range []string{"", "-wal", "-journal", "-shm"} {
			path := filepath.Join(h, path+suffix)
			selectionFile(t, path, "123", true)
			expected[path] = agent
		}
	}
	for _, file := range []string{".codex/retired.sqlite-wal", ".codex/retired.sqlite-shm"} {
		path := filepath.Join(h, file)
		selectionFile(t, path, "123", true)
		expected[path] = "codex"
	}
	for _, file := range []string{".codex/db.sqlite.backup", ".codex/files/test.sqlite", ".codex/notes.txt", ".codex/goals_1.sqlite.bad"} {
		selectionFile(t, filepath.Join(h, file), "ignored", true)
	}
	paths, _ := appdir.Resolve()
	for _, r := range []scan.Result{scan.RunUsage(h, appdir.Config{}), scan.Run(h, appdir.Config{}, nil)} {
		found := map[string]bool{}
		for c := range r.Occupancy {
			if c.Item == nil || c.Kind != "database" || expected[c.Item.Path] != c.Agent || c.Bytes != 3 || c.Status != "complete" || c.Item.DefaultSelected || c.Item.DeleteMode != scan.ReportOnly || found[c.Item.Path] {
				t.Errorf("bad observation %+v", c)
				continue
			}
			found[c.Item.Path] = true
			if plan := new(clean.Plan); plan.Prepare(t.Context(), paths, h, r, map[string]bool{c.Item.ID: true}, false) == nil {
				t.Fatal("authorized report-only file")
			}
		}
		if len(found) != len(expected) || r.TotalBytes != int64(3*len(expected)) {
			t.Errorf("got %d/%d files %d bytes", len(found), len(expected), r.TotalBytes)
		}
	}
}
func TestRecordCoverage(t *testing.T) {
	for _, tc := range []struct{ agent, root, ext string }{{"claudecode", ".claude/projects", ".jsonl"}, {"pi", ".pi/agent/sessions", ".jsonl"}, {"workbuddy", ".workbuddy/projects", ".jsonl"}, {"workbuddy", ".workbuddy-ai/projects", ".jsonl"}} {
		t.Run(tc.root, func(t *testing.T) {
			h := testenv.Home(t)
			for _, name := range []string{"a", "b", "c", "d"} {
				selectionFile(t, filepath.Join(h, tc.root, name, "00000000-0000-4000-8000-000000000001"+tc.ext), "{}", true)
			}
			dir := filepath.Join(h, tc.root, "b")
			if e := os.Chmod(dir, 0); e != nil {
				t.Fatal(e)
			}
			defer os.Chmod(dir, 0700)
			if _, e := os.ReadDir(dir); e == nil {
				t.Skip("permission enforcement unavailable")
			}
			for _, r := range []scan.Result{scan.RunUsage(h, appdir.Config{}), scan.Run(h, appdir.Config{}, nil)} {
				count := 0
				denied := false
				for c := range r.Occupancy {
					if c.Agent != tc.agent {
						continue
					}
					if c.Code == "denied" {
						denied = true
					}
					if c.Item != nil && c.Kind == "session" {
						count++
					}
				}
				if count != 3 || !denied {
					t.Errorf("sessions=%d denied=%v", count, denied)
				}
			}
		})
	}
}
func TestCursorInterruptedUsage(t *testing.T) {
	h := testenv.Home(t)
	parent := filepath.Join(h, "Library/Application Support/Cursor")
	stage := filepath.Join(parent, ".blob_storage.ajk-deleting-ABCDEFGHIJKLMNOPQRSTUVWXYZ")
	selectionFile(t, filepath.Join(stage, "page/0"), "sample", true)
	selectionFile(t, filepath.Join(parent, ".blob_storage.ajk-deleting-unknown/page/0"), "unrelated", true)
	paths, _ := appdir.Resolve()
	for _, r := range []scan.Result{scan.RunUsage(h, appdir.Config{}), scan.Run(h, appdir.Config{}, nil), scan.CursorRemainder(t.Context(), h, appdir.Config{})} {
		n := 0
		for c := range r.Occupancy {
			if c.Item == nil || c.Item.Path != stage || c.Bytes != 6 || c.Kind != "blob" || !strings.Contains(c.Item.Notice, "上次") || c.Item.Kind != scan.AgentStorage || c.Item.DeleteMode != scan.ReportOnly || c.Item.Rebuildable {
				t.Fatal(c)
			}
			if plan := new(clean.Plan); plan.Prepare(t.Context(), paths, h, r, map[string]bool{c.Item.ID: true}, false) == nil {
				t.Fatal("stage authorized")
			}
			n++
		}
		if n != 1 {
			t.Error("missing interrupted directory", n)
		}
	}
}

func TestGrowthLinkScope(t *testing.T) {
	for _, path := range []string{".codex/sessions", ".codex/archived_sessions", "Library/Application Support/Cursor/User/workspaceStorage/demo"} {
		t.Run(path, func(t *testing.T) {
			h := testenv.Home(t)
			dir := filepath.Join(h, path)
			id := "codex"
			db := ".codex/logs_2.sqlite"
			if strings.Contains(path, "Cursor") {
				id = "cursor"
				db = "Library/Application Support/Cursor/User/globalStorage/state.vscdb"
			}
			p, _ := appdir.Resolve()
			at := time.Now()
			sample := func(size int64, expectSpike bool) {
				t.Helper()
				file := filepath.Join(h, db)
				selectionFile(t, file, "", true)
				if e := os.Truncate(file, size); e != nil {
					t.Fatal(e)
				}
				r := scan.Run(h, appdir.Config{}, nil)
				at = at.Add(time.Hour)
				// The sparse fixture alone must never trigger a disk spike.
				if tr := trend.Record(p, r, at, false); tr != nil {
					for _, a := range tr.Agents {
						if a.Spike {
							t.Fatal("sparse spike", a)
						}
					}
				}
				// Simulate a fully allocated file to exercise the separate link-scope rule.
				for j := range r.Items {
					if r.Items[j].Path == file {
						r.Items[j].Allocated = &size
					}
				}
				tr := trend.Record(p, r, at, true)
				var got bool
				if tr != nil {
					for _, v := range tr.Agents {
						if v.Agent == id {
							got = v.Spike
							if v.Net < 0 {
								t.Errorf("false drop %+v", v)
							}
						}
					}
				}
				if got != expectSpike {
					t.Fatalf("bytes %d spike=%t gaps=%v", size, got, r.Meter.Gaps)
				}
			}
			selectionFile(t, filepath.Join(dir, "state.vscdb"), "plain", true)
			sample(1, false)
			take := dir + "-real"
			if e := os.Rename(dir, take); e != nil {
				t.Fatal(e)
			}
			if e := os.Symlink(take, dir); e != nil {
				t.Fatal(e)
			}
			sample(6<<30, false)
			sample(12<<30, true)
			if e := os.Remove(dir); e != nil {
				t.Fatal(e)
			}
			if e := os.Rename(take, dir); e != nil {
				t.Fatal(e)
			}
			sample(18<<30, false)
			sample(24<<30, true)
		})
	}
}
func TestWorkBuddyScopeUpgrade(t *testing.T) {
	h := testenv.Home(t)
	for n := range 2 {
		selectionFile(t, filepath.Join(h, ".workbuddy/projects/a/b", fmt.Sprint(n)+".jsonl"), "{}", true)
	}
	n := 0
	r := scan.RunUsage(h, appdir.Config{})
	for c := range r.Occupancy {
		if c.Agent == "workbuddy" && c.Kind == "session" {
			n++
		}
	}
	if n != 2 {
		t.Fatal(n)
	}
}
func TestDatabaseSidecarOnly(t *testing.T) {
	h := testenv.Home(t)
	for _, file := range []string{".cursor/chats/a/b/store.db-wal", ".gemini/antigravity/conversations/abc.db-shm", ".local/share/opencode/opencode-next.db-journal"} {
		selectionFile(t, filepath.Join(h, file), "123", true)
	}
	r := scan.RunUsage(h, appdir.Config{})
	if r.TotalBytes != 9 {
		t.Errorf("missing sidecars: %d", r.TotalBytes)
	}
	for c := range r.Occupancy {
		if c.Item == nil || c.Kind == "session" || c.Item.DeleteMode != scan.ReportOnly {
			t.Errorf("bad sidecar %+v", c)
		}
	}
}
