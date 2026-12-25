package cli

import (
	"bytes"
	"encoding/json"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkspaceReports(t *testing.T) {
	h, e := filepath.EvalSymlinks(testenv.Home(t))
	mustClean(t, e)
	root := filepath.Join(h, "code")
	main := filepath.Join(root, "main")
	mustClean(t, os.MkdirAll(main, 0700))
	git := func(args ...string) {
		c := exec.Command("git", append([]string{"-C", main, "-c", "user.name=test", "-c", "user.email=test@example.org"}, args...)...)
		if b, e := c.CombinedOutput(); e != nil {
			t.Fatal(string(b), e)
		}
	}
	git("init", "-b", "main")
	git("commit", "--allow-empty", "-m", "base")
	locked := filepath.Join(root, "locked")
	gone := filepath.Join(root, "gone")
	git("worktree", "add", "-b", "locked", locked)
	git("worktree", "lock", "--reason", "note\x1b\n"+strings.Repeat("界", 240), locked)
	git("worktree", "add", "-b", "gone", gone)
	mustClean(t, os.RemoveAll(gone))
	missing := filepath.Join(root, "missing")
	mustClean(t, os.MkdirAll(missing, 0700))
	mustClean(t, os.WriteFile(filepath.Join(missing, ".git"), []byte("gitdir: "+filepath.Join(root, "deleted/.git/worktrees/missing")), 0600))
	realGit, e := exec.LookPath("git")
	mustClean(t, e)
	t.Setenv("REAL_GIT", realGit)
	t.Setenv("MISSING", missing)
	mustClean(t, os.WriteFile(filepath.Join(h, "git"), []byte(`#!/bin/sh
if [ "$1" = "-C" ] && [ "$2" = "$MISSING" ]; then
 echo unsafe > "$HOME/unsafe"
 exit 1
fi
exec "$REAL_GIT" "$@"
`), 0700))
	t.Setenv("PATH", h+":"+os.Getenv("PATH"))
	var b bytes.Buffer
	if runScan([]string{"--json"}, &b, &b) != 0 {
		t.Fatal(b.String())
	}
	var r scan.Result
	mustClean(t, json.Unmarshal(b.Bytes(), &r))
	want := map[string]string{missing: "missing-main", gone: "registration-only", locked: "locked"}
	for _, i := range r.Items {
		if i.Kind != scan.Worktree {
			continue
		}
		if want[i.Path] != i.WorkspaceState || i.DefaultSelected || i.DeleteMode != scan.ReportOnly || i.Protected == "" {
			t.Fatal(i)
		}
		if i.Path != missing && i.Project.Root != main {
			t.Fatal(i)
		}
		if i.Path == gone && i.Size.Status != "unknown" {
			t.Fatal(i)
		}
		if i.Path == locked && (!strings.HasPrefix(i.LockReason, "note") || strings.ContainsAny(i.LockReason, "\n\x1b") || len([]rune(i.LockReason)) > 160 || i.ProgramState == "") {
			t.Fatal(i)
		}
		delete(want, i.Path)
		b.Reset()
		runClean([]string{"--yes", "--id", i.ID}, &b, false, &b, &b)
	}
	if _, e := os.Stat(filepath.Join(h, "unsafe")); !os.IsNotExist(e) {
		t.Fatal("git invoked in orphan")
	}
	if len(want) != 0 {
		t.Fatal(want)
	}
	for _, p := range []string{missing, locked, filepath.Join(main, ".git/worktrees/gone")} {
		_, e := os.Stat(p)
		mustClean(t, e)
	}
}
