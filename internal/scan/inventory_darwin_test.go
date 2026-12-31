package scan

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/testenv"
)

func TestInventoryReadOnly(t *testing.T) {
	home := testenv.Home(t)
	base := t.TempDir()
	t.Setenv("TMPDIR", base)
	root := filepath.Join(home, "projects", "demo")
	for _, rel := range []string{"dist-native", "backup-recovered", "verifyABC", "runtime/.tmp", "plugin-artifacts", ".tool-scratch", ".verify"} {
		path := filepath.Join(root, rel)
		write(t, filepath.Join(path, "package.json"), "{}")
		write(t, filepath.Join(path, "node_modules/pkg/package.json"), "{}")
		write(t, filepath.Join(path, "notes.txt"), "irreplaceable")
	}
	write(t, filepath.Join(root, "dist-native", "large"), strings.Repeat("x", 11<<20))
	write(t, filepath.Join(home, ".t3/scratch/work/node_modules/example.js"), "keep")
	for n := 0; n < 12; n++ {
		write(t, filepath.Join(base, "sample-"+string(rune('a'+n)), "data"), "keep")
	}
	mustTemp(t, os.Symlink(root, filepath.Join(base, "sample-link")))
	r := Run(home, appdir.Config{}, []string{root})
	r.InteractiveDefaults(nil)
	for _, i := range r.Items {
		if i.DefaultSelected || i.DeleteMode != ReportOnly {
			t.Fatal(i.Path)
		}
	}
	if !HeldLocation(home, filepath.Join(home, ".t3/worktrees/w/node_modules")) {
		t.Fatal("T3")
	}
	for range 2 {
		s := newScanner()
		s.home = home
		s.inventoryRoots = []string{base}
		inventoryMac(s)
		matched, group := false, false
		for _, v := range s.result.Inventory {
			if v.Path == filepath.Join(root, "dist-native") && v.Bytes >= 10<<20 {
				matched = true
			}
			if strings.HasPrefix(v.Project, "sample ") && len(v.Members) == 12 {
				group = true
			}
		}
		if !matched || !group || len(s.result.Items) != 0 {
			t.Fatal(matched, group, len(s.result.Items))
		}
	}
}
