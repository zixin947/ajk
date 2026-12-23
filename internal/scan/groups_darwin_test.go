package scan

import (
	"github.com/zixin947/ajk/internal/appdir"
	"path/filepath"
	"testing"
)

func TestLoosePackages(t *testing.T) {
	h, e := filepath.EvalSymlinks(sandbox(t))
	if e != nil {
		t.Fatal(e)
	}
	d := filepath.Join(h, "code/demo")
	write(t, filepath.Join(d, "README"), "")
	for _, pkg := range []string{"web", "api", "nested"} {
		p := filepath.Join(d, pkg)
		write(t, filepath.Join(p, "package.json"), "{}")
		write(t, filepath.Join(p, "package-lock.json"), "{}")
		mkdir(t, filepath.Join(p, "node_modules"))
	}
	if _, e := git(t.Context(), filepath.Join(d, "nested"), "init"); e != nil {
		t.Fatal(e)
	}
	cfg := appdir.Config{Roots: []string{d}}
	cfg.Protect.Projects = []string{filepath.Join(d, "web")}
	for _, roots := range [][]string{nil, {d}} {
		r := Run(h, cfg, roots)
		if len(r.Items) != 3 {
			t.Fatal(r)
		}
		for _, i := range r.Items {
			dir := filepath.Dir(i.Path)
			want := d
			if filepath.Base(dir) == "nested" {
				want = dir
			}
			if i.Project.Root != want || i.RestoreDir != dir || Protected(cfg.Protect, i) != (filepath.Base(dir) == "web") {
				t.Fatal(i)
			}
		}
	}
}
