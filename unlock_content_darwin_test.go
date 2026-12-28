package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
)

func TestUnlockContent(t *testing.T) {
	h := testenv.Home(t)
	repo := filepath.Join(h, "code/demo")
	wt := filepath.Join(repo, ".claude/worktrees/demo")
	selectionFile(t, filepath.Join(repo, "package.json"), "{}", true)
	selectionFile(t, filepath.Join(repo, ".gitignore"), "node_modules/\n", true)
	real, e := exec.LookPath("git")
	if e != nil {
		t.Fatal(e)
	}
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command(real, append([]string{"-C", repo, "-c", "user.name=Tester", "-c", "user.email=test@example.org"}, args...)...)
		if b, e := cmd.CombinedOutput(); e != nil {
			t.Fatal(e, string(b))
		}
	}
	git("init", "-b", "main")
	git("add", ".")
	git("commit", "-m", "base")
	git("worktree", "add", "--detach", wt)
	dead := exec.Command("/usr/bin/true")
	if e := dead.Run(); e != nil {
		t.Fatal(e)
	}
	git("worktree", "lock", "--reason", fmt.Sprintf("claude agent demo (pid %d start 123)", dead.Process.Pid), wt)
	file := filepath.Join(wt, "node_modules/pkg/login.json")
	selectionFile(t, filepath.Join(filepath.Dir(file), "index.js"), "sample", true)
	selectionFile(t, filepath.Join(filepath.Dir(file), "package.json"), `{"name":"pkg","version":"1"}`, true)
	r := scan.Run(h, appdir.Config{}, []string{repo})
	p := safety.Policy{Home: h, Roots: r.Roots}
	var i scan.Item
	for _, item := range r.Items {
		if item.Path == wt {
			i = item
		}
	}
	ins := safety.NewInspector(t.Context(), p)
	i.Protected = ins.Inspect(t.Context(), i)
	ins.Attach(&i)
	if !i.Unlockable {
		t.Fatal(i.Protected)
	}
	t.Setenv("REAL_GIT", real)
	t.Setenv("INJECT_PATH", file)
	t.Setenv("PATH", h+":"+os.Getenv("PATH"))
	// A new file appears after unlock. The callback must reject it before
	// any further Git checks or removal, and restore the original lock.
	shim := `#!/bin/sh
case " $* " in
 *" worktree unlock "*)
  "$REAL_GIT" "$@" || exit 1
  echo keep > "$INJECT_PATH"
  exit 0 ;;
 *" worktree lock "*) ;;
 *) if test -f "$INJECT_PATH"; then echo late > "$HOME/too-late"; exit 1; fi ;;
esac
exec "$REAL_GIT" "$@"
`
	if e := os.WriteFile(filepath.Join(h, "git"), []byte(shim), 0700); e != nil {
		t.Fatal(e)
	}
	res := p.Delete(t.Context(), i)
	if !strings.Contains(res.Error, "登录") || res.Bytes != 0 {
		t.Fatal("missed unlock recheck", res)
	}
	if _, e := os.Stat(filepath.Join(h, "too-late")); !os.IsNotExist(e) {
		t.Fatal("Git ran before content check")
	}
	if _, e := os.Stat(file); e != nil {
		t.Fatal(e)
	}
	if _, e := os.Stat(filepath.Join(repo, ".git/worktrees/demo/locked")); e != nil {
		t.Fatal("lock not restored", e)
	}
}
