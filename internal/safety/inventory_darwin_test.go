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

func TestInventoryDirtyWorktree(t *testing.T) {
	home, e := filepath.EvalSymlinks(testenv.Home(t))
	must(t, e)
	main := filepath.Join(home, "main")
	tree := filepath.Join(home, "linked")
	must(t, os.Mkdir(main, 0700))
	git := func(dir string, args ...string) string {
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=test", "-c", "user.email=test@example.invalid"}, args...)...)
		b, e := cmd.CombinedOutput()
		if e != nil {
			t.Fatal(e, string(b))
		}
		return string(b)
	}
	git(main, "init", "-b", "main")
	for file, data := range map[string]string{"package.json": "{}", "package-lock.json": "{}", ".gitignore": "node_modules/\n.verify/\n", "source.js": "original"} {
		must(t, os.WriteFile(filepath.Join(main, file), []byte(data), 0600))
	}
	git(main, "add", ".")
	git(main, "commit", "-qm", "initial")
	git(main, "worktree", "add", "--detach", tree)
	source := filepath.Join(tree, "source.js")
	must(t, os.WriteFile(source, []byte("changed"), 0600))
	deps := filepath.Join(tree, "node_modules")
	must(t, os.MkdirAll(filepath.Join(deps, "pkg"), 0700))
	must(t, os.WriteFile(filepath.Join(deps, "pkg", "package.json"), []byte(`{"name":"pkg","version":"1"}`), 0600))
	must(t, os.Mkdir(filepath.Join(tree, ".verify"), 0700))
	before := git(tree, "status", "--porcelain")
	r := scan.Run(home, appdir.Config{}, []string{main})
	var child scan.Item
	var blocked bool
	for _, v := range r.Items {
		if v.Path == deps {
			child = v
		}
		if v.Path == tree && v.Protected != "" {
			blocked = true
		}
	}
	if before == "" || !blocked || child.Path == "" || child.Protected != "" {
		t.Fatal(before, blocked, child.Protected)
	}
	policy := Policy{Home: home, Roots: r.Roots}
	if result := policy.Delete(t.Context(), child); result.Error != "" {
		t.Fatal(result.Error)
	}
	if _, e := os.Stat(deps); !os.IsNotExist(e) {
		t.Fatal("dependencies remain")
	}
	if b, e := os.ReadFile(source); e != nil || string(b) != "changed" || before != git(tree, "status", "--porcelain") {
		t.Fatal("source or status changed")
	}
}
