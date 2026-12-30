package sqlite

import (
	"errors"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestRecentDirectoriesFirst(t *testing.T) {
	h := t.TempDir()
	cmd := exec.Command("/usr/bin/sqlite3", "-init", "/dev/null", filepath.Join(h, "demo.db"), "CREATE TABLE demo(dir TEXT,t INTEGER); WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i<2050) INSERT INTO demo SELECT printf('/test/%04d',i),1700000000000+i FROM n;")
	if out, e := cmd.CombinedOutput(); e != nil {
		t.Fatal(e, string(out))
	}
	s := Source{Paths: []string{"demo.db"}, Root: "dir", Used: "t", From: "demo"}
	rows, e := s.Activity(t.Context(), h)
	if !errors.Is(e, ErrLimit) || len(rows) != 2048 || !rows["/test/2050"].Equal(time.UnixMilli(1700000002050)) || !rows["/test/0001"].IsZero() {
		t.Fatal(e, len(rows))
	}
	s.From = "missing"
	if _, e = s.Activity(t.Context(), h); !errors.Is(e, ErrSchema) {
		t.Fatal(e)
	}
}
