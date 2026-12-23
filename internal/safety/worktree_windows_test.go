package safety

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
)

// tree makes a repository with one worktree of an agent. The user's settings
// are in the home, where git looks for them outside of AJK.
func tree(t *testing.T, settings string) (Policy, string, func(dir string, args ...string)) {
	t.Helper()
	home, err := filepath.EvalSymlinks(testenv.Home(t))
	must(t, err)
	must(t, os.WriteFile(filepath.Join(home, ".gitconfig"), []byte(settings), 0600))
	git := func(dir string, args ...string) {
		t.Helper()
		b, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=Tester", "-c", "user.email=test@example.org"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("%v %s", err, b)
		}
	}
	main, wt := filepath.Join(home, "main"), filepath.Join(home, ".fixture", "worktrees", "topic")
	git(home, "init", "-b", "main", main)
	must(t, os.WriteFile(filepath.Join(main, "package.json"), []byte("{\n}\n"), 0600))
	must(t, os.WriteFile(filepath.Join(main, ".gitignore"), []byte("node_modules/\n"), 0600))
	git(main, "add", ".")
	git(main, "commit", "-m", "base")
	git(main, "worktree", "add", "-b", "topic", wt)
	return Policy{Home: home, Roots: []string{filepath.Join(home, ".fixture", "worktrees"), main}}, wt, git
}

func listed(t *testing.T, p Policy, path string) scan.Item {
	t.Helper()
	r := scan.RunWithDiscovery(p.Home, appdir.Config{}, p.Roots, false)
	for _, i := range r.Items {
		if i.Path == path && i.Kind == scan.Worktree {
			return i
		}
	}
	t.Fatal("worktree not listed", r.Items, r.Warnings)
	return scan.Item{}
}

func removed(t *testing.T, p Policy, item scan.Item) {
	t.Helper()
	if item.Protected != "" {
		t.Fatal("untouched worktree protected: ", item.Protected)
	}
	if r := p.Delete(t.Context(), item); r.Error != "" {
		left, _ := os.ReadDir(item.Path)
		t.Fatal(r.Error, left)
	}
	if _, err := os.Lstat(item.Path); !os.IsNotExist(err) {
		t.Fatal("left behind", err)
	}
}

// deep is below a folder too long for programs that do not ask for long paths.
func deep(t *testing.T, dir string) {
	t.Helper()
	for range 9 {
		dir = filepath.Join(dir, strings.Repeat("d", 28))
	}
	must(t, os.MkdirAll(dir, 0700))
	must(t, os.WriteFile(filepath.Join(dir, "index.js"), []byte("x"), 0600))
}

// A worktree is checked out with the line endings the user set for git. Judged
// without that setting, every file of it looks changed.
func TestWindowsLineEndings(t *testing.T) {
	t.Run("untouched", func(t *testing.T) {
		p, wt, _ := tree(t, "[core]\nautocrlf = true\n")
		removed(t, p, listed(t, p, wt))
	})
	t.Run("changed", func(t *testing.T) {
		p, wt, _ := tree(t, "[core]\nautocrlf = true\n")
		must(t, os.WriteFile(filepath.Join(wt, "package.json"), []byte("{\r\n\"a\":1}\r\n"), 0600))
		if i := listed(t, p, wt); !strings.Contains(i.Protected, "未提交") {
			t.Fatal(i.Protected)
		}
	})
	// The setting of the repository goes before the user's.
	t.Run("repository", func(t *testing.T) {
		p, wt, git := tree(t, "[core]\nautocrlf = true\n")
		git(wt, "config", "core.autocrlf", "false")
		if i := listed(t, p, wt); !strings.Contains(i.Protected, "未提交") {
			t.Fatal("not the answer git gives there: ", i.Protected)
		}
	})
}

func TestWindowsLongPaths(t *testing.T) {
	t.Run("remove", func(t *testing.T) {
		p, wt, _ := tree(t, "[core]\nautocrlf = false\n")
		deep(t, filepath.Join(wt, "node_modules"))
		removed(t, p, listed(t, p, wt))
	})
	// Only the user has this file. git must see it before anything is removed.
	t.Run("own file", func(t *testing.T) {
		p, wt, _ := tree(t, "[core]\nautocrlf = false\n")
		deep(t, filepath.Join(wt, "notes"))
		if i := listed(t, p, wt); !strings.Contains(i.Protected, "未跟踪") {
			t.Fatal("unseen file: ", i.Protected)
		}
	})
}
