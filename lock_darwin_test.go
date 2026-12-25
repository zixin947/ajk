package main

import (
	"context"
	"fmt"
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"testing/synctest"
)

func TestClaudeLock(t *testing.T) {
	// Git and occupancy probes must reach the injected remove failure even
	// on a busy runner. Only the test clock controls their deadlines.
	synctest.Test(t, testClaudeLock)
}

func testClaudeLock(t *testing.T) {
	h, _ := filepath.EvalSymlinks(testenv.Home(t))
	repo := filepath.Join(h, "code", "repo")
	wt := filepath.Join(repo, ".claude/worktrees/demo")
	g := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=Tester", "-c", "user.email=test@example.org"}, args...)...)
		if b, e := cmd.CombinedOutput(); e != nil {
			t.Fatal(e, string(b))
		}
	}
	if e := os.MkdirAll(repo, 0700); e != nil {
		t.Fatal(e)
	}
	g("init", "-b", "main")
	g("commit", "--allow-empty", "-m", "base")
	g("worktree", "add", "--detach", wt)
	dead := exec.Command("/usr/bin/true")
	if e := dead.Run(); e != nil {
		t.Fatal(e)
	}
	reason := fmt.Sprintf("claude agent demo (pid %d start 123)", dead.Process.Pid)
	probe := func() (scan.Item, safety.Policy) {
		r := scan.Run(h, appdir.Config{}, []string{repo})
		p := safety.Policy{Home: h, Roots: r.Roots}
		for _, v := range r.Items {
			if v.Path == wt {
				ins := safety.NewInspector(context.Background(), p)
				v.Protected = ins.Inspect(t.Context(), v)
				ins.Attach(&v)
				if v.DefaultSelected {
					t.Fatal("selected by default")
				}
				return v, p
			}
		}
		t.Fatal("no worktree", r)
		return scan.Item{}, p
	}
	for _, lock := range []string{"", "human", fmt.Sprintf("claude session demo (pid %d start 123)", os.Getpid())} {
		g("worktree", "lock", "--reason", lock, wt)
		if i, _ := probe(); i.DeleteMode != scan.ReportOnly || i.Protected == "" {
			t.Fatal(i)
		}
		g("worktree", "unlock", wt)
	}
	g("worktree", "lock", "--reason", reason, wt)
	i, p := probe()
	if i.DeleteMode != scan.GitWorktreeRemove || i.Protected != "" {
		t.Fatal(i)
	}
	g("worktree", "unlock", wt)
	g("worktree", "lock", "--reason", "human", wt)
	if r := p.Delete(t.Context(), i); r.Error == "" {
		t.Fatal("replacement lock removed")
	}
	g("worktree", "unlock", wt)
	g("worktree", "lock", "--reason", reason, wt)
	i, p = probe()
	real, e := exec.LookPath("git")
	if e != nil {
		t.Fatal(e)
	}
	t.Setenv("REAL_GIT", real)
	t.Setenv("PATH", h+":"+os.Getenv("PATH"))
	if e := os.WriteFile(filepath.Join(h, "git"), []byte(`#!/bin/sh
case " $* " in *" worktree remove "*) echo blocked > "$HOME/tried";exit 1;; esac
exec "$REAL_GIT" "$@"
`), 0700); e != nil {
		t.Fatal(e)
	}
	if r := p.Delete(t.Context(), i); r.Error == "" {
		t.Fatal("expected failure")
	}
	if _, e := os.Stat(filepath.Join(h, "tried")); e != nil {
		t.Fatal("did not reach removal", e)
	}
	if j, _ := probe(); j.LockReason != reason {
		t.Fatal("did not restore", j)
	}
	t.Setenv("PATH", filepath.Dir(real)+":"+os.Getenv("PATH"))
	i, p = probe()
	if r := p.Delete(t.Context(), i); r.Error != "" {
		t.Fatal(r)
	}
	if _, e := os.Stat(wt); !os.IsNotExist(e) {
		t.Fatal(e)
	}
}
