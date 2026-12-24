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

func junction(t *testing.T, link, target string) {
	t.Helper()
	must(t, os.MkdirAll(filepath.Dir(link), 0700))
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
}

// own makes a folder only the user has, and a check that all of it is there.
func own(t *testing.T, dir string) func() {
	t.Helper()
	files := []string{"main.js", filepath.Join("src", "deep", "work.js")}
	for _, name := range files {
		must(t, os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0700))
		must(t, os.WriteFile(filepath.Join(dir, name), []byte("mine"), 0600))
	}
	return func() {
		t.Helper()
		for _, name := range files {
			if b, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(b) != "mine" {
				t.Errorf("LOST the user's own file %s: %v", name, err)
			}
		}
	}
}

// npm link, workspaces and pnpm put junctions into node_modules. Where they
// lead is not part of what is removed.
func TestWindowsJunctionInDependency(t *testing.T) {
	home, err := filepath.EvalSymlinks(testenv.Home(t))
	must(t, err)
	root := filepath.Join(home, "code")
	app := filepath.Join(root, "app")
	modules := filepath.Join(app, "node_modules")
	must(t, os.MkdirAll(filepath.Join(modules, "real"), 0700))
	must(t, os.WriteFile(filepath.Join(app, "package.json"), []byte("{}"), 0600))
	must(t, os.WriteFile(filepath.Join(modules, "real", "index.js"), []byte("x"), 0600))
	kept := own(t, filepath.Join(home, "mylib"))
	junction(t, filepath.Join(modules, "mylib"), filepath.Join(home, "mylib"))
	junction(t, filepath.Join(modules, "@scope", "mylib"), filepath.Join(home, "mylib"))
	p := Policy{Home: home, Roots: []string{root}}
	r := scan.RunWithDiscovery(home, appdir.Config{}, p.Roots, false)
	for _, i := range r.Items {
		if i.Path == modules {
			if r := p.Delete(t.Context(), i); r.Error != "" {
				t.Error(r.Error)
			}
			if _, err := os.Lstat(modules); !os.IsNotExist(err) {
				t.Error("left behind", err)
			}
			kept()
			return
		}
	}
	t.Fatal("not listed", r.Items, r.Warnings)
}

func TestWindowsJunctionInWorktree(t *testing.T) {
	for name, link := range map[string]string{
		"inside": filepath.Join("node_modules", "mylib"),
		"scoped": filepath.Join("node_modules", "@scope", "mylib"),
		"whole":  "node_modules",
	} {
		t.Run(name, func(t *testing.T) {
			p, wt, _ := tree(t, "[core]\nautocrlf = false\n")
			kept := own(t, filepath.Join(p.Home, "mylib"))
			if name != "whole" {
				must(t, os.MkdirAll(filepath.Join(wt, "node_modules", "real"), 0700))
				must(t, os.WriteFile(filepath.Join(wt, "node_modules", "real", "index.js"), []byte("x"), 0600))
			}
			junction(t, filepath.Join(wt, link), filepath.Join(p.Home, "mylib"))
			i := listed(t, p, wt)
			if name == "whole" {
				if i.Protected == "" {
					t.Error("a link in place of node_modules is not a dependency")
				}
			} else {
				removed(t, p, i)
			}
			kept()
		})
	}
}

// Windows keeps a folder's old name in git when only its case changed.
func TestWindowsTrackedUnderAnotherCase(t *testing.T) {
	home, err := filepath.EvalSymlinks(testenv.Home(t))
	must(t, err)
	repo := filepath.Join(home, "code", "repo")
	must(t, os.MkdirAll(filepath.Join(repo, "app", "dist"), 0700))
	run := func(args ...string) {
		t.Helper()
		if b, err := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=T", "-c", "user.email=t@example.org"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, b)
		}
	}
	run("init", "-b", "main")
	must(t, os.WriteFile(filepath.Join(repo, ".gitignore"), []byte("dist/\n"), 0600))
	must(t, os.WriteFile(filepath.Join(repo, "app", "package.json"), []byte("{}"), 0600))
	must(t, os.WriteFile(filepath.Join(repo, "app", "dist", "keep.js"), []byte("mine"), 0600))
	run("add", "-f", ".")
	run("commit", "-m", "base")
	must(t, os.WriteFile(filepath.Join(repo, "app", "dist", "keep.js"), []byte("changed since"), 0600))
	must(t, os.Rename(filepath.Join(repo, "app"), filepath.Join(repo, "tmp")))
	must(t, os.Rename(filepath.Join(repo, "tmp"), filepath.Join(repo, "App")))
	r := scan.RunWithDiscovery(home, appdir.Config{}, []string{filepath.Join(home, "code")}, false)
	for _, i := range r.Items {
		if filepath.Base(i.Path) == "dist" {
			reason := NewInspector(t.Context(), Policy{Home: home, Roots: r.Roots}).Inspect(t.Context(), i)
			if reason != "Git 跟踪文件" {
				t.Errorf("tracked file not seen: %q", reason)
			}
			return
		}
	}
	t.Fatal("not listed", r.Items)
}
