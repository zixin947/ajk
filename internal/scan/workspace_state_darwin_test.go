package scan

import (
	"github.com/zixin947/ajk/internal/appdir"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestMissingNeedsLocalParent(t *testing.T) {
	h, _ := filepath.EvalSymlinks(t.TempDir())
	if !missingLocal(h, filepath.Join(h, "gone")) || missingLocal(h, filepath.Join(h, "offline", "repo")) || missingLocal(h, "/Volumes/Offline/main") {
		t.Fatal("unverified absence")
	}
	if e := os.Symlink(h, filepath.Join(h, "alias")); e != nil {
		t.Fatal(e)
	}
	if missingLocal(h, filepath.Join(h, "alias", "gone")) {
		t.Fatal("symlink")
	}
}

func TestBareMainNotMissing(t *testing.T) {
	for _, mode := range []string{"promoted", "clone", "partial"} {
		t.Run(mode, func(t *testing.T) {
			h, e := filepath.EvalSymlinks(sandbox(t))
			if e != nil {
				t.Fatal(e)
			}
			repo := filepath.Join(h, "main")
			wt := filepath.Join(h, "code", "work")
			git := func(dir string, args ...string) {
				cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=Tester", "-c", "user.email=test@example.org"}, args...)...)
				if b, e := cmd.CombinedOutput(); e != nil {
					t.Fatal(e, string(b))
				}
			}
			mkdir(t, repo)
			git(repo, "init", "-b", "main")
			git(repo, "commit", "--allow-empty", "-m", "base")
			if mode == "clone" {
				bare := filepath.Join(h, "bare.git")
				git(h, "clone", "--bare", repo, bare)
				git(bare, "worktree", "add", "--detach", wt)
			} else {
				git(repo, "worktree", "add", "--detach", wt)
				git(repo, "config", "core.bare", "true")
				if e := os.Rename(repo, repo+"-old"); e != nil {
					t.Fatal(e)
				}
				if mode == "promoted" {
					if e := os.Rename(filepath.Join(repo+"-old", ".git"), repo); e != nil {
						t.Fatal(e)
					}
				} else {
					write(t, filepath.Join(repo, "HEAD"), "ref: refs/heads/main\n")
				}
			}
			write(t, filepath.Join(wt, "package.json"), "{}")
			write(t, filepath.Join(wt, "node_modules", "data"), "kept")
			if mode != "clone" {
				write(t, filepath.Join(h, "git"), "#!/bin/sh\ntouch \"$HOME/called\"\nexit 1\n")
				if e := os.Chmod(filepath.Join(h, "git"), 0700); e != nil {
					t.Fatal(e)
				}
				t.Setenv("PATH", h+":"+os.Getenv("PATH"))
			}
			r := Run(h, appdir.Config{}, []string{wt})
			if len(r.Items) != 1 || r.Items[0].Kind != Dependency || r.Items[0].WorkspaceState != "" {
				t.Fatal(r.Items)
			}
			if _, e := os.Stat(filepath.Join(h, "called")); !os.IsNotExist(e) {
				t.Fatal("invoked Git for broken pointer")
			}
		})
	}
}
