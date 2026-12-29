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
