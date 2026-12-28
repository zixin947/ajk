package scan

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestBuildDatabase(t *testing.T) {
	for _, dir := range []string{".next", ".turbo", "dist", "build", "target", ".gradle", ".dart_tool", "__pycache__", "storybook-static", ".svelte-kit", ".nuxt", ".output", ".parcel-cache", ".angular/cache", "out", "bin", "obj", "cmake-build-debug", ".build", "..build.ajk-deleting-AAAAAAAAAAAAAAAAAAAAAAAAAA"} {
		t.Run(dir, func(t *testing.T) {
			root := filepath.Join(sandbox(t), dir)
			mkdir(t, filepath.Join(root, "inner"))
			write(t, filepath.Join(root, "inner", "asset.db"), "data")
			if e := os.Symlink(filepath.Join(root, "inner", "asset.db"), filepath.Join(root, "alias.sqlite")); e != nil && os.PathSeparator != '\\' {
				t.Fatal(e)
			}
			check := func(want bool) {
				t.Helper()
				r := Result{Items: []Item{{Kind: Build, Path: root, Rebuildable: true}}}
				measure(&r, func(int) {})
				if i := r.Items[0]; (i.Protected != "") != want || want && i.DefaultSelected {
					t.Fatalf("%s: %+v", dir, i)
				}
			}
			check(runtime.GOOS == "darwin")
			if e := os.Remove(filepath.Join(root, "inner", "asset.db")); e != nil {
				t.Fatal(e)
			}
			check(false)
			for _, name := range []string{"store.sqlite", "user.DB", "a.SQLite3-Wal", "a.db3-shm", "test.DB-journal", "inner/.env", "inner/private.key"} {
				f := filepath.Join(root, name)
				write(t, f, "")
				check(true)
				if err := os.Remove(f); err != nil {
					t.Fatal(err)
				}
			}
			for _, n := range []string{"build.db", "build.db-wal", "build.db-shm", "build.db-journal"} {
				write(t, filepath.Join(root, n), "")
			}
			check(dir != ".build" && dir != "..build.ajk-deleting-AAAAAAAAAAAAAAAAAAAAAAAAAA")
			write(t, filepath.Join(root, "user.db"), "")
			check(true)
		})
	}
}
func TestDatabaseScope(t *testing.T) {
	for _, i := range []Item{{Kind: TestOutput}, {Kind: ToolCache, Tool: "xcode-derived"}, {Kind: ToolCache, Tool: "cargo-registry-src"}} {
		i.Path = sandbox(t)
		write(t, filepath.Join(i.Path, "build.db"), "")
		if i.ChecksRootFiles() {
			t.Fatal(i)
		}
		r := Result{Items: []Item{i}}
		measure(&r, func(int) {})
		// macOS now protects databases in reports at every depth.
		if i.Kind == TestOutput && (r.Items[0].Protected != "") != (runtime.GOOS == "darwin") {
			t.Fatal(r.Items)
		}
		if i.Tool == "xcode-derived" && (i.EntryReason("build.db") != "" || i.EntryReason("user.db") == "") {
			t.Fatal(i)
		}
	}
}
