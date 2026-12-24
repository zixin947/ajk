package safety

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	must(t, os.MkdirAll(filepath.Dir(path), 0700))
	must(t, os.WriteFile(path, []byte(text), 0600))
}

func repository(t *testing.T, ignore string) (home, repo string, git func(...string)) {
	t.Helper()
	home, err := filepath.EvalSymlinks(testenv.Home(t))
	must(t, err)
	repo = filepath.Join(home, "code", "repo")
	git = func(args ...string) {
		t.Helper()
		if b, err := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=T", "-c", "user.email=t@example.org"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, b)
		}
	}
	write(t, filepath.Join(repo, ".gitignore"), ignore)
	git("init", "-b", "main")
	return home, repo, git
}

// refused scans, and wants the folder kept even when the user picks it.
func refused(t *testing.T, home, path, file string) {
	t.Helper()
	idle := time.Now().AddDate(0, 0, -30)
	must(t, filepath.WalkDir(filepath.Join(home, "code"), func(p string, _ os.DirEntry, _ error) error { return os.Chtimes(p, idle, idle) }))
	r := scan.RunWithDiscovery(home, appdir.Config{}, []string{filepath.Join(home, "code")}, false)
	for _, i := range r.Items {
		if i.Path != path {
			continue
		}
		policy := Policy{Home: home, Roots: r.Roots}
		if NewInspector(t.Context(), policy).Inspect(t.Context(), i) == "" {
			t.Error("offered for cleaning")
		}
		if r := policy.Delete(t.Context(), i); r.Error == "" {
			t.Error("deleted")
		}
	}
	if _, err := os.Stat(file); err != nil {
		t.Error("LOST the user's own file", err)
	}
}

// Whatever a junction outside of the rebuildable folders leads to, git may
// follow it, or leave it behind and still report success.
func TestWindowsWorktreeLeadsOutside(t *testing.T) {
	for _, name := range []string{"venv behind it", "empty"} {
		t.Run(name, func(t *testing.T) {
			p, wt, git := tree(t, "[core]\nautocrlf = false\n")
			write(t, filepath.Join(wt, ".gitignore"), "node_modules/\nvenv/\n")
			git(wt, "commit", "-am", "ignore")
			git(filepath.Join(p.Home, "main"), "merge", "topic")
			outside := filepath.Join(p.Home, "envs")
			must(t, os.MkdirAll(outside, 0700))
			if name != "empty" {
				write(t, filepath.Join(outside, "venv", "pyvenv.cfg"), "")
				write(t, filepath.Join(outside, "venv", "main.py"), "mine")
			}
			write(t, filepath.Join(wt, "node_modules", "a", "i.js"), "x")
			junction(t, filepath.Join(wt, "node_modules", "lib"), outside)
			junction(t, filepath.Join(wt, "tools"), outside)
			i := listed(t, p, wt)
			i.Protected = ""
			if r := p.Delete(t.Context(), i); r.Error == "" {
				t.Error("reported success")
			}
			for _, path := range []string{outside, filepath.Join(wt, "tools"), filepath.Join(wt, "node_modules", "lib")} {
				if _, err := os.Lstat(path); err != nil {
					t.Error("a refusal changed something", err)
				}
			}
			if name != "empty" {
				if _, err := os.Stat(filepath.Join(outside, "venv", "main.py")); err != nil {
					t.Error("LOST the user's own file", err)
				}
			}
		})
	}
}

// The scan does not look into these folders, or only leaves the choice to the
// user. Neither makes what is inside rebuildable.
func TestWindowsWorktreeOwnFiles(t *testing.T) {
	for name, files := range map[string][]string{
		"hidden":     {`.tools\venv\pyvenv.cfg`, `.tools\venv\main.py`},
		"vendor":     {`vendor\venv\pyvenv.cfg`, `vendor\venv\main.py`},
		"notignored": {`dist\measured.csv`},
	} {
		t.Run(name, func(t *testing.T) {
			p, wt, git := tree(t, "[core]\nautocrlf = false\n")
			write(t, filepath.Join(wt, ".gitignore"), "node_modules/\nvenv/\n*.csv\n")
			git(wt, "commit", "-am", "ignore")
			git(filepath.Join(p.Home, "main"), "merge", "topic")
			for _, f := range files {
				write(t, filepath.Join(wt, f), "mine")
			}
			i := listed(t, p, wt)
			if i.Protected == "" {
				t.Error("not protected")
			}
			i.Protected = ""
			if r := p.Delete(t.Context(), i); r.Error == "" {
				t.Error("deleted")
			}
			if _, err := os.Stat(filepath.Join(wt, files[len(files)-1])); err != nil {
				t.Error("LOST the user's own file", err)
			}
		})
	}
}

// MSBuild lists the files it copies next to the program. The program may have
// written to them since.
func TestWindowsChangedCopyInBin(t *testing.T) {
	for name, content := range map[string]string{"same": "as shipped", "changed": "saved by the program"} {
		t.Run(name, func(t *testing.T) {
			home, repo, git := repository(t, "bin/\nobj/\n")
			out := filepath.Join(repo, "bin", "Debug", "net8.0")
			write(t, filepath.Join(repo, "app.csproj"), "<Project/>")
			write(t, filepath.Join(repo, "data", "app.db"), "as shipped")
			git("add", ".")
			git("commit", "-m", "base")
			write(t, filepath.Join(out, "app.dll"), "x")
			write(t, filepath.Join(out, "app.deps.json"), "{}")
			write(t, filepath.Join(out, "app.runtimeconfig.json"), "{}")
			write(t, filepath.Join(out, "data", "app.db"), content)
			list := ""
			for _, f := range []string{"app.dll", "app.deps.json", "app.runtimeconfig.json", `data\app.db`} {
				list += filepath.Join(out, f) + "\r\n"
			}
			write(t, filepath.Join(repo, "obj", "Debug", "net8.0", "app.csproj.FileListAbsolute.txt"), list)
			write(t, filepath.Join(repo, "obj", "project.assets.json"), "{}")
			if name == "changed" {
				refused(t, home, filepath.Join(repo, "bin"), filepath.Join(out, "data", "app.db"))
				return
			}
			r := scan.RunWithDiscovery(home, appdir.Config{}, []string{filepath.Join(home, "code")}, false)
			for _, i := range r.Items {
				if filepath.Base(i.Path) == "bin" && i.Protected == "" {
					return
				}
			}
			t.Error("an unchanged copy is no reason to protect", r.Items)
		})
	}
}

// Only the case of ASCII letters is alike for git.
func TestWindowsTrackedUnderAnotherAlphabet(t *testing.T) {
	home, repo, git := repository(t, "dist/\n")
	keep := filepath.Join("dist", "keep.js")
	write(t, filepath.Join(repo, "проект [1]", "package.json"), "{}")
	write(t, filepath.Join(repo, "проект [1]", keep), "v1")
	git("add", "-f", ".")
	git("commit", "-m", "base")
	write(t, filepath.Join(repo, "проект [1]", keep), "v2")
	must(t, os.Rename(filepath.Join(repo, "проект [1]"), filepath.Join(repo, "tmp")))
	must(t, os.Rename(filepath.Join(repo, "tmp"), filepath.Join(repo, "Проект [1]")))
	refused(t, home, filepath.Join(repo, "Проект [1]", "dist"), filepath.Join(repo, "Проект [1]", keep))
}
