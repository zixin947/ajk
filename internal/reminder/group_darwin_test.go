package reminder

import (
	"github.com/zixin947/ajk/internal/agent"
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func init() { agent.Register(agent.Plugin{ID: "fixture"}) }

func TestLooseAuto(t *testing.T) {
	h := testenv.Home(t)
	d := filepath.Join(h, "code/demo")
	old := time.Now().Add(-720 * time.Hour)
	for _, n := range []string{"web/node_modules", "web/package.json", "README", "api/main.py"} {
		p := filepath.Join(d, n)
		if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
			t.Fatal(e)
		}
		if n == "web/node_modules" {
			if e := os.Mkdir(p, 0700); e != nil {
				t.Fatal(e)
			}
		} else if e := os.WriteFile(p, []byte("{}"), 0600); e != nil {
			t.Fatal(e)
		}
		if n != "api/main.py" {
			if e := os.Chtimes(p, old, old); e != nil {
				t.Fatal(e)
			}
		}
	}
	r := scan.Run(h, appdir.Config{}, nil)
	if len(r.Items) != 1 || eligible(r.Items[0], time.Now(), 14) || r.Items[0].DefaultSelected {
		t.Fatal(r.Items)
	}
}

func TestUnrelatedPythonManifest(t *testing.T) {
	h := testenv.Home(t)
	d := filepath.Join(h, "code/demo")
	for _, n := range []string{"requirements.txt", "tools/.venv/pyvenv.cfg", "tools/.venv/bin/activate", "tools/.venv/bin/python", "api/.venv/bin/activate", "api/.venv/bin/python", "api/requirements.txt", "api/.venv/pyvenv.cfg"} {
		p := filepath.Join(d, n)
		if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(p, nil, 0600); e != nil {
			t.Fatal(e)
		}
	}
	old := time.Now().Add(-60 * 24 * time.Hour)
	if e := filepath.Walk(d, func(p string, _ os.FileInfo, e error) error {
		if e != nil {
			return e
		}
		return os.Chtimes(p, old, old)
	}); e != nil {
		t.Fatal(e)
	}
	testenv.Remember(t, "fixture", filepath.Join(d, "api"))
	r := scan.Run(h, appdir.Config{}, nil)
	if len(r.Items) != 2 {
		t.Fatal(r.Items)
	}
	for _, i := range r.Items {
		dir := filepath.Dir(i.Path)
		if filepath.Base(dir) == "tools" {
			if i.Restore != "none" || i.DefaultSelected || eligible(i, time.Now(), 14) {
				t.Fatal(i)
			}
		} else if i.Restore != "listed" || i.RestoreDir != dir || !i.DefaultSelected {
			t.Fatal(i)
		}
	}
}

func TestNoAgentAuto(t *testing.T) {
	h := testenv.Home(t)
	dir := filepath.Join(h, "code/demo")
	out := filepath.Join(dir, ".next")
	if e := os.MkdirAll(out, 0700); e != nil {
		t.Fatal(e)
	}
	manifest := filepath.Join(dir, "package.json")
	if e := os.WriteFile(manifest, []byte("{}"), 0600); e != nil {
		t.Fatal(e)
	}
	old := time.Now().Add(-60 * 24 * time.Hour)
	for _, file := range []string{out, manifest} {
		if e := os.Chtimes(file, old, old); e != nil {
			t.Fatal(e)
		}
	}
	for _, recorded := range []bool{false, true} {
		if recorded {
			testenv.Remember(t, "fixture", dir)
		}
		r := scan.Run(h, appdir.Config{}, nil)
		if len(r.Items) != 1 || eligible(r.Items[0], time.Now(), 14) != recorded {
			t.Fatal(recorded, r.Items)
		}
	}
}

func TestInteractiveOnlyArtifacts(t *testing.T) {
	for _, mode := range []string{"idle", "finder", "bundle"} {
		t.Run(mode, func(t *testing.T) {
			h := testenv.Home(t)
			root := filepath.Join(h, "code", "demo")
			put := func(name string) {
				p := filepath.Join(root, name)
				if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, []byte("{}"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			put("package.json")
			put(".next/index.js")
			if mode == "bundle" {
				put(".next/App.app/Contents/Info.plist")
				put(".next/App.app/Contents/Resources/docx/templates/default.docx")
			}
			at := time.Now().Add(-120 * 24 * time.Hour)
			if err := filepath.Walk(root, func(p string, _ os.FileInfo, err error) error {
				if err != nil {
					return err
				}
				return os.Chtimes(p, at, at)
			}); err != nil {
				t.Fatal(err)
			}
			testenv.Remember(t, "fixture", root)
			if mode == "finder" {
				put(".next/.DS_Store")
			}
			r := scan.Run(h, appdir.Config{}, nil)
			wantAuto := mode == "idle"
			if len(r.Items) != 1 || r.Items[0].DefaultSelected != wantAuto || eligible(r.Items[0], time.Now(), 14) != wantAuto {
				t.Fatal("unattended plan", r.Items)
			}
			r.InteractiveDefaults(nil)
			if !r.Items[0].DefaultSelected || eligible(r.Items[0], time.Now(), 14) != wantAuto {
				t.Fatal("picker", r.Items[0])
			}
		})
	}
}
