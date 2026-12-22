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
		if got, _ := restore(v, h); got != x.want {
			t.Fatal(got)
		}
	}
}
