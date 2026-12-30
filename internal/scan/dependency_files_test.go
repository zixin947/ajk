package scan

import (
	"crypto/sha256"
	"encoding/base64"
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
		// Populate each ecosystem with its own installation evidence.
		if dir == "node_modules" {
			for _, file := range []string{".package-lock.json", ".yarn-integrity", ".modules.yaml", ".yarn-state.yml", "pkg/tests/private.key", "@scope/pkg/fixtures/.env.example", ".pnpm/pkg@1/node_modules/pkg/test.db", "module.key/index.js"} {
				write(t, filepath.Join(root, file), "{}")
			}
			for path, name := range map[string]string{"module.key": "module.key", "pkg": "pkg", "@scope/pkg": "@scope/pkg", ".pnpm/pkg@1/node_modules/pkg": "pkg"} {
				write(t, filepath.Join(root, path, "package.json"), `{"name":"`+name+`","version":"1.0.0"}`)
			}
		} else {
			write(t, filepath.Join(root, "pyvenv.cfg"), "")
			for _, file := range []string{"pkg/test.pem", "pkg/fixture/test.db"} {
				write(t, filepath.Join(root, "lib/site-packages", file), "{}")
			}
			write(t, filepath.Join(root, "lib/site-packages/pkg-1.dist-info/RECORD"), "pkg/test.pem,"+recordDigest("{}")+",2\npkg/fixture/test.db,"+recordDigest("{}")+",2\npkg-1.dist-info/RECORD,,\n")
		}
		link := "pkg/tests/private.key"
		if dir != "node_modules" {
			link = "lib/site-packages/pkg/test.pem"
		}
		if e := os.Symlink(filepath.Join(root, link), filepath.Join(root, "link.pem")); e != nil && os.PathSeparator != '\\' {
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
		if r.Items[0].Protected == "" || r.Items[0].DefaultSelected {
			t.Errorf("%s: %q", name, r.Items[0].Protected)
		}
	}
}

func recordDigest(data string) string {
	h := sha256.Sum256([]byte(data))
	return "sha256=" + base64.RawURLEncoding.EncodeToString(h[:])
}
