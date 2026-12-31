package safety

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
)

// A stale reverse pointer never authorizes removing the checkout. The
// forward pointer still selects the index for its individual dependencies.
func TestMismatchedRegistrationIndex(t *testing.T) {
	for _, mode := range []string{"move", "copy", "other"} {
		for _, layout := range []string{"directory", "symlink"} {
			t.Run(mode+"/"+layout, func(t *testing.T) {
				h, err := filepath.EvalSymlinks(testenv.Home(t))
				must(t, err)
				repo := filepath.Join(h, "main")
				wt := filepath.Join(h, "work")
				git := func(dir string, args ...string) {
					t.Helper()
					cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=Test", "-c", "user.email=test@example.org"}, args...)...)
					if out, e := cmd.CombinedOutput(); e != nil {
						t.Fatal(e, string(out))
					}
				}
				git(h, "init", "-b", "main", repo)
				git(repo, "commit", "--allow-empty", "-m", "base")
				git(repo, "worktree", "add", "--detach", wt)
				for _, name := range []string{"committed", "staged", "untracked"} {
					project := filepath.Join(wt, name)
					dep := filepath.Join(project, "node_modules")
					must(t, os.MkdirAll(dep, 0700))
					must(t, os.WriteFile(filepath.Join(project, "package.json"), []byte("{}"), 0600))
					must(t, os.WriteFile(filepath.Join(dep, ".package-lock.json"), []byte(name), 0600))
				}
				git(wt, "add", "-f", "committed/node_modules/.package-lock.json")
				git(wt, "commit", "-m", "tracked dependency")
				git(wt, "add", "-f", "staged/node_modules/.package-lock.json")
				switch mode {
				case "move":
					must(t, os.Rename(wt, wt+"-moved"))
					wt += "-moved"
				case "copy":
					must(t, os.CopyFS(wt+"-copy", os.DirFS(wt)))
					wt += "-copy"
				case "other":
					peer := filepath.Join(h, "peer")
					git(repo, "worktree", "add", "--detach", peer)
					must(t, os.WriteFile(filepath.Join(repo, ".git/worktrees/work/gitdir"), []byte(filepath.Join(peer, ".git")+"\n"), 0600))
				}
				if layout == "symlink" {
					must(t, os.Rename(filepath.Join(repo, ".git"), filepath.Join(h, "metadata")))
					must(t, os.Symlink(filepath.Join(h, "metadata"), filepath.Join(repo, ".git")))
				}
				result := scan.Run(h, appdir.Config{}, []string{wt})
				inspector := Inspector{Policy: Policy{Home: h, Roots: result.Roots}}
				want := map[string]string{"committed": "Git 跟踪文件", "staged": "Git 跟踪文件", "untracked": ""}
				for _, item := range result.Items {
					name := filepath.Base(filepath.Dir(item.Path))
					reason, ok := want[name]
					if !ok || item.Kind != scan.Dependency {
						t.Fatal(item)
					}
					if got := inspector.Inspect(t.Context(), item); got != reason {
						t.Fatalf("%s: got %q want %q", name, got, reason)
					}
					delete(want, name)
				}
				if len(want) != 0 {
					t.Fatal(want)
				}
			})
		}
	}
}
