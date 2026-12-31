package sqlite

import (
	"errors"
	"golang.org/x/sys/unix"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestSnapshotRetry(t *testing.T) {
	for _, mode := range []string{"db", "wal", "continuous", "unsupported", "stale", "no-wal", "journal"} {
		t.Run(mode, func(t *testing.T) {
			h := t.TempDir()
			t.Setenv("TMPDIR", h)
			s := Source{Paths: []string{"sample.db"}, Root: "dir", From: "projects"}
			db := filepath.Join(h, s.Paths[0])
			if b, e := exec.Command("/usr/bin/sqlite3", "-init", os.DevNull, db, "create table projects(dir); insert into projects values('/project');").CombinedOutput(); e != nil {
				t.Fatal(e, string(b))
			}
			wal := db + "-wal"
			if mode != "db" && mode != "no-wal" {
				if e := os.WriteFile(wal, []byte("invalid"), 0600); e != nil {
					t.Fatal(e)
				}
			}
			if mode == "stale" {
				old := time.Now().Add(-8 * 24 * time.Hour)
				if e := os.Chtimes(wal, old, old); e != nil {
					t.Fatal(e)
				}
			}
			if mode == "journal" {
				if e := os.WriteFile(db+"-journal", []byte("x"), 0600); e != nil {
					t.Fatal(e)
				}
			}
			calls := 0
			orig := cloneFile
			defer func() { cloneFile = orig }()
			cloneFile = func(src, dest string, flags int) error {
				if !private(filepath.Dir(dest)) {
					t.Fatal("public temporary directory")
				}
				if src == db {
					calls++
				}
				if mode == "stale" || mode == "unsupported" || mode == "no-wal" {
					return unix.ENOTSUP
				}
				if e := orig(src, dest, flags); e != nil {
					return e
				}
				if src == db && (mode == "continuous" || mode == "db" && calls == 1) {
					later := time.Now().Add(time.Duration(calls) * time.Hour)
					if e := os.Chtimes(db, later, later); e != nil {
						t.Fatal(e)
					}
				}
				if mode == "wal" && src == wal && calls == 1 {
					if e := os.Remove(wal); e != nil {
						t.Fatal(e)
					}
				}
				return nil
			}
			roots, e := s.Projects(t.Context(), h)
			switch mode {
			case "unsupported", "continuous", "journal":
				if !errors.Is(e, ErrRecentWAL) {
					t.Fatal("missing global veto", e)
				}
			default:
				if e != nil || len(roots) != 1 || roots[0] != "/project" {
					t.Fatal(roots, e)
				}
			}
			if (mode == "wal" || mode == "db") && calls != 2 || mode == "continuous" && calls != 3 || mode == "journal" && calls != 0 {
				t.Error("attempts", calls)
			}
			if files, _ := os.ReadDir(tempRoot()); len(files) != 0 {
				t.Fatal("clone left behind", files)
			}
		})
	}
}
func TestCleanupAbandoned(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	root := tempRoot()
	mk := func(name string) string {
		dir := filepath.Join(root, name)
		if e := os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(filepath.Join(dir, "state"), nil, 0600); e != nil {
			t.Fatal(e)
		}
		return dir
	}
	stale, live, other := mk("read-123456"), mk("read-123457"), mk("other")
	if e := os.Symlink(other, filepath.Join(root, "read-123458")); e != nil {
		t.Fatal(e)
	}
	f := lock(live)
	if f == nil {
		t.Fatal("lock unavailable")
	}
	defer f.Close()
	Cleanup()
	if _, e := os.Stat(stale); !os.IsNotExist(e) {
		t.Fatal("abandoned clone not removed")
	}
	for _, d := range []string{live, other} {
		if _, e := os.Stat(filepath.Join(d, "state")); e != nil {
			t.Fatal(e)
		}
	}
}
