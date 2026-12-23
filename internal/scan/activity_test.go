package scan

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestActiveProject(t *testing.T) {
	h := sandbox(t)
	mkdir(t, filepath.Join(h, ".git"))
	write(t, filepath.Join(h, "pnpm-lock.yaml"), "")
	write(t, filepath.Join(h, "app/package.json"), "")
	d := filepath.Join(h, "app/node_modules")
	mkdir(t, d)
	old := time.Now().Add(-200 * time.Hour)
	if e := os.Chtimes(d, old, old); e != nil {
		t.Fatal(e)
	}
	i := scanRoot(h).Items[0]
	if i.Restore != "locked" || i.RestoreCommand != "pnpm install --frozen-lockfile" || i.ProjectActivity == "" {
		t.Fatal(i)
	}
	if i.DefaultSelected {
		t.Fatal("active project")
	}
}
func TestRestoreState(t *testing.T) {
	h := sandbox(t)
	v := filepath.Join(h, ".venv")
	for _, x := range []struct{ name, want string }{{"", "none"}, {"requirements-dev.txt", "listed"}, {"uv.lock", "locked"}} {
		if x.name != "" {
			write(t, filepath.Join(h, x.name), "")
		}
		if got, _, _ := restore(v, h); got != x.want {
			t.Fatal(got)
		}
	}
}

func TestIncompleteProjectDoesNotExcludeSibling(t *testing.T) {
	h := sandbox(t)
	old := time.Now().Add(-720 * time.Hour)
	for _, n := range []string{"bad", "good"} {
		root := filepath.Join(h, n)
		mkdir(t, filepath.Join(root, ".next"))
		write(t, filepath.Join(root, "package.json"), "{}")
		for _, file := range []string{".next", "package.json"} {
			if err := os.Chtimes(filepath.Join(root, file), old, old); err != nil {
				t.Fatal(err)
			}
		}
	}
	// Exceed the traversal limit to simulate an unreadable subtree even as root.
	deep := filepath.Join(h, "bad")
	for range 18 {
		deep = filepath.Join(deep, "dir")
	}
	mkdir(t, deep)
	r := scanRoot(h)
	if len(r.Items) != 2 || len(r.Warnings) == 0 || !r.ReadableRoot {
		t.Fatal(r)
	}
	for _, item := range r.Items {
		good := filepath.Base(filepath.Dir(item.Path)) == "good"
		if item.DefaultSelected != good || (item.ProjectActivity != "") != good {
			t.Fatal(item)
		}
	}
}
