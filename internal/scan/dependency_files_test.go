package scan

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDependencyRoot(t *testing.T) {
	h := sandbox(t)
	for _, dir := range []string{"node_modules", ".venv", "venv"} {
		root := filepath.Join(h, dir)
		mkdir(t, root)
		for _, name := range []string{".package-lock.json", ".yarn-integrity", ".modules.yaml", ".yarn-state.yml", "pyvenv.cfg", "pkg/package.json", "pkg/tests/private.key", "@scope/pkg/.env", ".pnpm/pkg@1/node_modules/pkg/test.db", "lib/site-packages/pkg/test.pem", "module.key/index.js"} {
			p := filepath.Join(root, name)
			mkdir(t, filepath.Dir(p))
			write(t, p, "{}")
		}
		if e := os.Symlink(filepath.Join(root, "pkg/tests/private.key"), filepath.Join(root, "link.pem")); e != nil && os.PathSeparator != '\\' {
			t.Fatal(e)
		}
		measureOne := func(t *testing.T, want bool) {
			t.Helper()
			r := Result{Items: []Item{{Kind: Dependency, Path: root, Rebuildable: true, LastActivity: time.Now().Add(-30 * 24 * time.Hour)}}}
			measure(&r, func(int) {})
			i := r.Items[0]
			if (i.Protected != "") != want || want && i.DefaultSelected {
				t.Fatalf("%s: protected=%q selected=%t", dir, i.Protected, i.DefaultSelected)
			}
		}
		measureOne(t, false)
		for _, name := range []string{"private.KEY", "id_ed25519", ".ENV", ".env.local", "CERT.PEM", "user.db", "data.SQLite", "a.sqlite3", "B.db3", "u.DB-WAL", "cache.sqlite-SHM", "a.sqlite3-journal", "b.db3-wal"} {
			t.Run(dir+"/"+name, func(t *testing.T) {
				p := filepath.Join(root, name)
				write(t, p, "test")
				defer os.Remove(p)
				measureOne(t, true)
			})
		}
	}
}

func TestLeftoverDependencyStage(t *testing.T) {
	h := sandbox(t)
	for _, name := range []string{"node_modules", ".venv", "dist", "build"} {
		p := filepath.Join(h, "."+name+".ajk-deleting-AAAAAAAAAAAAAAAAAAAAAAAAAA")
		mkdir(t, p)
		write(t, filepath.Join(p, "user.db"), "data")
		r := Result{Items: []Item{{Kind: Build, Path: p, Rebuildable: true}}}
		measure(&r, func(int) {})
		want := name != "dist" && name != "build"
		if (r.Items[0].Protected != "") != want {
			t.Errorf("%s: %q", name, r.Items[0].Protected)
		}
	}
}
