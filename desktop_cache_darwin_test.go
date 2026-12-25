package main

import (
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"path/filepath"
	"strings"
	"testing"
)

func TestDesktopCacheBoundaries(t *testing.T) {
	h, _ := filepath.EvalSymlinks(testenv.Home(t))
	for _, name := range []string{"Claude", "Cursor", "Codex"} {
		for _, dir := range []string{"Cache", "Code Cache", "GPUCache", "Local Storage", "Cookies", "Session Storage", "IndexedDB"} {
			fixtureFile(t, filepath.Join(h, "Library/Application Support", name, dir, "data"), "cache")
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
		bad := i
		bad.Path = filepath.Join(filepath.Dir(i.Path), "Local Storage")
		if scan.AgentAllowed(h, bad, "") {
			t.Fatal(bad)
		}
	}
}
