package main

import (
	"bufio"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
)

// Keep the connection open outside the project. Only a reader which sees
// committed WAL frames will find the new project.
func liveWAL(t *testing.T, db, create, insert string) {
	t.Helper()
	selectionFile(t, db, "", false)
	cmd := exec.CommandContext(t.Context(), "/usr/bin/sqlite3", "-init", os.DevNull, "-bail", db)
	in, e := cmd.StdinPipe()
	if e != nil {
		t.Fatal(e)
	}
	out, e := cmd.StdoutPipe()
	if e != nil {
		t.Fatal(e)
	}
	cmd.Stderr = os.Stderr
	if e := cmd.Start(); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { in.Close(); cmd.Wait() })
	fmt.Fprintln(in, "PRAGMA journal_mode=WAL; PRAGMA wal_autocheckpoint=0;", create, "; PRAGMA wal_checkpoint(TRUNCATE);", insert, ";")
	fmt.Fprintln(in, ".print ready")
	lines := bufio.NewScanner(out)
	for lines.Scan() {
		if lines.Text() == "ready" {
			return
		}
	}
	t.Fatal("could not create WAL")
}

func TestWALSelection(t *testing.T) {
	for _, tc := range []struct{ file, create, insert string }{
		{".local/share/opencode/opencode.db", "CREATE TABLE session(directory TEXT, time_updated INTEGER)", "INSERT INTO session VALUES ('%s',%d)"},
		{".zcode/cli/db/db.sqlite", "CREATE TABLE session(directory TEXT, time_updated INTEGER)", "INSERT INTO session VALUES ('%s',%d)"},
		{".minimax/v2/sqlite/runtime-state.sqlite", "CREATE TABLE local_runtime_sessions(workspace_dir TEXT, updated_at_ms INTEGER)", "INSERT INTO local_runtime_sessions VALUES ('%s',%d)"},
		{".t3/userdata/statev2.sqlite", "CREATE TABLE projection_projects(workspace_root TEXT,deleted_at TEXT, project_id TEXT)", "INSERT INTO projection_projects VALUES ('%s',NULL,'%d')"},
		{".hermes/state.db", "CREATE TABLE sessions(cwd TEXT,started_at INTEGER)", "INSERT INTO sessions VALUES ('%s',%d)"},
		{".local/share/devin/cli/sessions.db", "CREATE TABLE sessions(working_directory TEXT,created_at INTEGER)", "INSERT INTO sessions VALUES ('%s',%d)"},
		{".gemini/antigravity-cli/conversation_summaries.db", "CREATE TABLE conversation_summaries(workspace_uris TEXT,last_modified_time INTEGER)", "INSERT INTO conversation_summaries VALUES ('[\"file://%s\"]',%d)"},
		{".sankuai/CatPawAI/sqliteDB/globalCache.sqlite", "CREATE TABLE t_conversations(workspace_id TEXT,update_time INTEGER)", "INSERT INTO t_conversations VALUES ('%s',%d)"},
	} {
		t.Run(tc.file, func(t *testing.T) {
			h := testenv.Home(t)
			recent := selectionProject(t, h, "code/active")
			idle := selectionProject(t, h, "code/idle")
			for _, p := range []string{recent, idle} {
				selectionFile(t, filepath.Join(h, ".claude/projects", filepath.Base(p), "00000000-0000-4000-8000-000000000001.jsonl"), fmt.Sprintf(`{"cwd":%q}`, p), true)
			}
			db := filepath.Join(h, tc.file)
			liveWAL(t, db, tc.create, fmt.Sprintf(tc.insert, recent, time.Now().UnixMilli()))
			type stamp struct {
				Born, Access, Write, Change syscall.Timespec
				ID                          uint64
				Size                        int64
			}
			snapshot := func() map[string]stamp {
				result := map[string]stamp{}
				names, e := os.ReadDir(filepath.Dir(db))
				if e != nil {
					t.Fatal(e)
				}
				for _, d := range names {
					f, e := d.Info()
					if e != nil {
						t.Fatal(e)
					}
					st := f.Sys().(*syscall.Stat_t)
					result[d.Name()] = stamp{st.Birthtimespec, st.Atimespec, st.Mtimespec, st.Ctimespec, st.Ino, f.Size()}
				}
				return result
			}
			digest := func() [32]byte {
				var b []byte
				for _, suffix := range []string{"", "-wal", "-shm"} {
					data, e := os.ReadFile(db + suffix)
					if e != nil {
						t.Fatal(e)
					}
					b = append(b, data...)
				}
				return sha256.Sum256(b)
			}
			hashes, before := digest(), snapshot()
			for _, roots := range [][]string{nil, {filepath.Join(h, "code")}} {
				r := scan.Run(h, appdir.Config{}, roots)
				if i := selectedProject(t, r, recent); i.DefaultSelected || i.Protected != "" {
					t.Errorf("WAL only project selectable %v: %v", roots, r.Warnings)
				}
				if !selectedProject(t, r, idle).DefaultSelected {
					t.Errorf("unrelated project lost default %v: %v", roots, r.Warnings)
				}
				if after := snapshot(); !reflect.DeepEqual(after, before) {
					t.Errorf("database or sidecar changed: %v -> %v", before, after)
				}
			}
			if digest() != hashes {
				t.Error("database contents changed")
			}
		})
	}
}
func TestUnreadableWAL(t *testing.T) {
	for _, old := range []bool{false, true} {
		h := testenv.Home(t)
		p := selectionProject(t, h, "code/idle")
		selectionFile(t, filepath.Join(h, ".claude/projects/app/00000000-0000-4000-8000-000000000001.jsonl"), fmt.Sprintf(`{"cwd":%q}`, p), true)
		db := filepath.Join(h, ".local/share/opencode/opencode.db")
		selectionFile(t, db, "", false)
		if err := exec.Command("/usr/bin/sqlite3", "-init", os.DevNull, db, "CREATE TABLE session(directory TEXT,time_updated INTEGER)").Run(); err != nil {
			t.Fatal(err)
		}
		selectionFile(t, db+"-wal", "broken", old)
		for _, roots := range [][]string{nil, {p}} {
			r := scan.Run(h, appdir.Config{}, roots)
			i := selectedProject(t, r, p)
			if i.DefaultSelected != old || i.Protected != "" || !old && (!strings.Contains(strings.Join(r.Warnings, " "), "WAL") || i.ProjectActivity != "") {
				t.Errorf("old=%v selected=%v warnings=%v", old, i.DefaultSelected, r.Warnings)
			}
		}
	}
}
