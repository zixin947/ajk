package scan

import (
	"github.com/zixin947/ajk/internal/appdir"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestPnpmScope(t *testing.T) {
	h := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", filepath.Join(h, "xdg"))
	root := PnpmCache(h)
	i := Item{Tool: "pnpm-v11", Kind: ToolCache, ExtraPaths: []string{root}}
	if i.CheckScope(h, appdir.Protection{}) != "" || i.CheckScope(h, appdir.Protection{Paths: []string{filepath.Join(root, "v12/metadata/test")}}) == "" {
		t.Fatal("secondary path")
	}
	i.Path = filepath.Join(h, "Library/pnpm/store/v11")
	if !Protected(appdir.Protection{Paths: []string{filepath.Join(root, "v12/metadata")}}, i) || Protected(appdir.Protection{Paths: []string{filepath.Join(h, "other")}}, i) {
		t.Fatal("protection updated after scan")
	}
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	if i.CheckScope(h, appdir.Protection{}) == "" {
		t.Fatal("changed root")
	}
}
func TestToolGitLayout(t *testing.T) {
	d, e := filepath.EvalSymlinks(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	run := func(args ...string) string {
		c := exec.Command("git", args...)
		c.Dir = d
		out, e := c.CombinedOutput()
		if e != nil {
			t.Fatal(e, string(out))
		}
		return strings.TrimSpace(string(out))
	}
	run("init", "-q", "src")
	if e = os.WriteFile(filepath.Join(d, "src/example"), []byte("ok"), 0600); e != nil {
		t.Fatal(e)
	}
	run("-C", "src", "add", "example")
	run("-C", "src", "-c", "user.name=test", "-c", "user.email=test@example.org", "commit", "-qm", "demo")
	head := run("-C", "src", "rev-parse", "HEAD")
	for _, tool := range []string{"npm", "uv"} {
		i := Item{Path: filepath.Join(d, tool), Kind: ToolCache, Tool: tool}
		if e = os.MkdirAll(filepath.Join(i.Path, "content-v2"), 0700); e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(i.Path, "CACHEDIR.TAG"), []byte(cacheSignature), 0600); e != nil {
			t.Fatal(e)
		}
		repo := filepath.Join(i.Path, "tmp/git-cloneabc123")
		if tool == "uv" {
			repo = filepath.Join(i.Path, "git-v0/checkouts/1234567890abcdef", head[:12])
		}
		run("clone", "-q", "src", repo)
		why := func(s string) string { return i.EntryReasonAt(filepath.Join(s, ".git"), ".git") }
		if tool == "uv" {
			if why(repo) == "" {
				t.Fatal("missing checkout evidence")
			}
			db := filepath.Join(i.Path, "git-v0/db/1234567890abcdef")
			run("init", "-q", db)
			run("-C", db, "fetch", "-q", filepath.Join(d, "src"), "HEAD:refs/remotes/origin/HEAD")
			if why(repo) == "" {
				t.Fatal("accepted checkout without completion marker")
			}
			if e = os.WriteFile(filepath.Join(repo, ".ok"), nil, 0600); e != nil {
				t.Fatal(e)
			}
			if why(db) != "" {
				t.Fatal("uv db")
			}
			if e = os.WriteFile(filepath.Join(db, "mine"), nil, 0600); e != nil {
				t.Fatal(e)
			}
			if why(db) == "" {
				t.Fatal("accepted extra db file")
			}
			if e = os.Remove(filepath.Join(db, "mine")); e != nil {
				t.Fatal(e)
			}
		}
		if why(repo) != "" || why(filepath.Join(d, "src")) == "" {
			t.Fatal(tool, "layout")
		}
		if e = os.WriteFile(filepath.Join(repo, "private.txt"), []byte("keep"), 0600); e != nil {
			t.Fatal(e)
		}
		if why(repo) == "" {
			t.Fatal(tool, "foreign")
		}
	}
}

func TestNpmGitClones(t *testing.T) {
	root, e := filepath.EvalSymlinks(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	run := func(dir string, args ...string) string {
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=test", "-c", "user.email=test@example.org"}, args...)...)
		out, e := cmd.CombinedOutput()
		if e != nil {
			t.Fatal(e, string(out))
		}
		return strings.TrimSpace(string(out))
	}
	run(root, "init", "-q", "src")
	src := filepath.Join(root, "src")
	write := func(repo, value string) {
		if err := os.WriteFile(filepath.Join(repo, "example"), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(src, "original")
	run(src, "add", ".")
	run(src, "commit", "-qm", "original")
	first := run(src, "rev-parse", "HEAD")
	write(src, "next")
	run(src, "commit", "-qam", "next")
	for _, mode := range []string{"mirror", "shallow"} {
		t.Run(mode, func(t *testing.T) {
			i := Item{Path: filepath.Join(root, mode), Tool: "npm", Kind: ToolCache}
			repo := filepath.Join(i.Path, "tmp/git-cloneAbC123")
			for _, d := range []string{repo, filepath.Join(i.Path, "content-v2")} {
				if err := os.MkdirAll(d, 0700); err != nil {
					t.Fatal(err)
				}
			}
			meta := filepath.Join(repo, ".git")
			if mode == "mirror" {
				run(root, "clone", "-q", "--mirror", "file://"+src, meta)
				run(repo, "init", "-q")
				run(repo, "checkout", "-q", first)
			} else {
				run(root, "clone", "--depth=1", "-q", "file://"+src, repo)
				if verifyCheckout(t.Context(), repo, false) == nil {
					t.Fatal("accepted shallow outside npm")
				}
			}
			if !i.managedClone(meta) {
				t.Fatal("rejected clean clone")
			}
			write(repo, "mine")
			if i.managedClone(meta) {
				t.Fatal("accepted user edit")
			}
			run(repo, "stash", "-q")
			if i.managedClone(meta) {
				t.Fatal("accepted stash")
			}
			run(repo, "stash", "drop", "stash@{0}")
			run(repo, "checkout", "-qb", "new-work")
			write(repo, "private")
			run(repo, "commit", "-qam", "mine")
			if i.managedClone(meta) {
				t.Fatal("accepted local branch")
			}
		})
	}
}
