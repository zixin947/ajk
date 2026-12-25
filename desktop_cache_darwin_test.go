package main

import (
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDesktopCacheBoundaries(t *testing.T) {
	h, _ := filepath.EvalSymlinks(testenv.Home(t))
	for _, name := range []string{"Claude", "Cursor", "Codex"} {
		for _, dir := range []string{"Cache", "Code Cache", "GPUCache", "Local Storage", "Cookies", "Session Storage", "IndexedDB"} {
			f := map[string]string{"Cache": "Cache_Data/1234567890abcdef_0", "Code Cache": "js/index-dir/the-real-index", "GPUCache": "data_0"}[dir]
			if f == "" {
				f = "data"
			}
			fixtureFile(t, filepath.Join(h, "Library/Application Support", name, dir, f), "cache")
		}
	}
	r := scan.Run(h, appdir.Config{}, nil)
	if len(r.Items) != 9 {
		t.Fatal(len(r.Items))
	}
	for _, i := range r.Items {
		if i.Kind != scan.AgentCache || !strings.HasSuffix(i.Path, "Cache") || i.DefaultSelected {
			t.Fatal(i)
		}
		if e := i.CheckPackages(t.Context()); e != nil {
			t.Fatal(e)
		}
		extra := filepath.Join(i.Path, "my-notes.txt")
		fixtureFile(t, extra, "mine")
		if i.CheckPackages(t.Context()) == nil {
			t.Fatal("unrecognized file accepted")
		}
		if e := os.Remove(extra); e != nil {
			t.Fatal(e)
		}
		staged := i
		staged.Path = filepath.Join(filepath.Dir(i.Path), "."+filepath.Base(i.Path)+".ajk-deleting-test")
		if e := os.Rename(i.Path, staged.Path); e != nil {
			t.Fatal(e)
		}
		if !scan.AgentAllowed(h, i, staged.Path) {
			t.Fatal(staged)
		}
		if e := staged.CheckPackages(t.Context()); e != nil {
			t.Fatal(e)
		}
		fixtureFile(t, filepath.Join(staged.Path, "my-notes.txt"), "mine")
		if staged.CheckPackages(t.Context()) == nil {
			t.Fatal("staged extra file accepted")
		}
		bad := i
		bad.Path = filepath.Join(filepath.Dir(i.Path), "Local Storage")
		if scan.AgentAllowed(h, bad, "") {
			t.Fatal(bad)
		}
	}
}
