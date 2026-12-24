package safety

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
)

// Beginners make a venv and then write their program inside of it.
func TestWindowsOwnFilesInVenv(t *testing.T) {
	for name, own := range map[string]string{
		"plain":  "",
		"file":   "main.py",
		"folder": filepath.Join("myapp", "main.py"),
	} {
		for _, folder := range []string{"venv", "env", ".venv"} {
			t.Run(name+" "+folder, func(t *testing.T) {
				home, err := filepath.EvalSymlinks(testenv.Home(t))
				must(t, err)
				app := filepath.Join(home, "code", "app")
				venv := filepath.Join(app, folder)
				files := []string{"pyvenv.cfg", ".gitignore", `Lib\site-packages\six.py`, `Scripts\python.exe`, `Include\x.h`}
				if own != "" {
					files = append(files, own)
				}
				for _, f := range files {
					must(t, os.MkdirAll(filepath.Dir(filepath.Join(venv, f)), 0700))
					must(t, os.WriteFile(filepath.Join(venv, f), []byte("x"), 0600))
				}
				must(t, os.WriteFile(filepath.Join(app, "requirements.txt"), []byte("six"), 0600))
				idle := time.Now().AddDate(0, 0, -30)
				must(t, filepath.WalkDir(app, func(p string, _ os.DirEntry, _ error) error { return os.Chtimes(p, idle, idle) }))
				r := scan.RunWithDiscovery(home, appdir.Config{}, []string{filepath.Join(home, "code")}, false)
				if len(r.Items) != 1 || r.Items[0].Path != venv {
					t.Fatal(r.Items, r.Warnings)
				}
				i := r.Items[0]
				if own == "" {
					if i.Protected != "" || !i.DefaultSelected {
						t.Fatalf("an idle venv is chosen: %q %v", i.Protected, i.DefaultSelected)
					}
					return
				}
				first, _, _ := strings.Cut(own, `\`)
				if !strings.Contains(i.Protected, first) || i.DefaultSelected {
					t.Errorf("own file not seen: %q %v", i.Protected, i.DefaultSelected)
				}
				i.Protected = ""
				if r := (Policy{Home: home, Roots: r.Roots}).Delete(t.Context(), i); r.Error == "" {
					t.Error("deleted")
				}
				if _, err := os.Stat(filepath.Join(venv, own)); err != nil {
					t.Error("LOST the user's own file", err)
				}
			})
		}
	}
}

// iCloud for Windows writes the name of its folder without a space.
func TestWindowsCloudFolder(t *testing.T) {
	home, err := filepath.EvalSymlinks(testenv.Home(t))
	must(t, err)
	path := filepath.Join(home, "iCloudDrive", "app", "node_modules")
	must(t, os.MkdirAll(path, 0700))
	if (Policy{Home: home, Roots: []string{home}}).Validate(path) == nil {
		t.Error("cloud folder accepted")
	}
}
