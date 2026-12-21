package scan

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/testenv"
)

func sandbox(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(testenv.Home(t))
	if err != nil {
		t.Fatal(err)
	}
	return dir
}
func mkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0700); err != nil {
		t.Fatal(err)
	}
}
func write(t *testing.T, path, body string) {
	t.Helper()
	mkdir(t, filepath.Dir(path))
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
}
func scanRoot(root string) Result { return Run(root, appdir.Config{}, []string{root, root}) }

func TestRules(t *testing.T) {
	for name, r := range rules {
		for _, marker := range r.markers {
			t.Run(name+"/"+marker, func(t *testing.T) {
				root := sandbox(t)
				path := filepath.Join(root, name)
				mkdir(t, path)
				if got := scanRoot(root); len(got.Items) != 0 {
					t.Fatal(got)
				}
				base := root
				if r.inside {
					base = path
				}
				write(t, filepath.Join(base, marker), "")
				got := scanRoot(root)
				if len(got.Items) != 1 || got.Items[0].Kind != r.kind || got.Items[0].DefaultSelected || got.Items[0].Path != path {
					t.Fatal(got)
				}
			})
		}
	}
}

func TestPruneAndLinks(t *testing.T) {
	root := sandbox(t)
	write(t, filepath.Join(root, "package.json"), "")
	for _, dir := range []string{"vendor", "Pods", "node_modules", "Dropbox", ".hidden"} {
		write(t, filepath.Join(root, dir, "package.json"), "")
		mkdir(t, filepath.Join(root, dir, "dist"))
	}
	if err := os.Symlink(root, filepath.Join(root, "loop")); err != nil {
		t.Log(err)
	}
	if err := os.Symlink(root, filepath.Join(root, "node_modules", "loop")); err != nil {
		t.Log(err)
	}
	file := filepath.Join(root, "node_modules", "a")
	write(t, file, "hello")
	mkdir(t, filepath.Join(root, "dist"))
	if err := os.Link(file, filepath.Join(root, "dist", "b")); err != nil {
		t.Fatal(err)
	}
	got := Run(root, appdir.Config{}, []string{root, filepath.Join(root, "node_modules")})
	if len(got.Items) != 2 || got.TotalBytes != 5 || len(got.Warnings) != 0 {
		t.Fatal(got)
	}
}

func TestWorktree(t *testing.T) {
	root := sandbox(t)
	repo := filepath.Join(root, "main")
	dir := filepath.Join(root, "worktree")
	write(t, filepath.Join(dir, ".git"), "gitdir: ../main/.git/worktrees/w\n")
	write(t, filepath.Join(dir, "sub", "package.json"), "")
	path := filepath.Join(dir, "sub", "dist")
	mkdir(t, path)
	old := time.Now().Add(-8 * 24 * time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	got := scanRoot(root)
	if len(got.Items) != 1 || got.Items[0].Project.Root != repo || !got.Items[0].DefaultSelected {
		t.Fatal(got)
	}
}

func TestPermission(t *testing.T) {
	root := sandbox(t)
	write(t, filepath.Join(root, "package.json"), "")
	mkdir(t, filepath.Join(root, "node_modules"))
	write(t, filepath.Join(root, "dist", "ok"), "x")
	dir := filepath.Join(root, "dist", "blocked")
	mkdir(t, dir)
	if err := os.Chmod(dir, 0); err != nil {
		t.Skip(err)
	}
	defer os.Chmod(dir, 0700)
	if _, err := os.ReadDir(dir); err == nil {
		t.Skip("permissions not enforced")
	}
	got := scanRoot(root)
	if len(got.Items) != 2 || got.Items[0].Size.Status != "partial" || got.TotalBytes != 1 || got.Items[0].Protected == "" {
		t.Fatal(got)
	}
}

func TestUnknown(t *testing.T) {
	item := Item{Path: sandbox(t)}
	weigh(&item, time.Now().Add(-time.Second))
	if item.Size.Status != "unknown" {
		t.Fatal(item)
	}
}
