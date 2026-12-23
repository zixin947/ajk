package gui

import (
	"context"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/agent"
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
)

func init() {
	cwd := func(b []byte) (string, error) { return string(b), nil }
	agent.Register(agent.Plugin{ID: "fixture", Records: []agent.Record{{Dir: "sessions", Pattern: "^[a-z]+$", Cwd: cwd}}, ProjectRoots: func(ctx context.Context, home string) ([]string, error) {
		if _, err := os.Stat(filepath.Join(home, "block")); err == nil {
			<-ctx.Done()
		}
		return nil, nil
	}})
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func put(t *testing.T, path, text string) {
	t.Helper()
	must(t, os.MkdirAll(filepath.Dir(path), 0700))
	must(t, os.WriteFile(path, []byte(text), 0600))
}

// lastScan opens AJK with the results of an earlier run. An agent worked in
// demo, which is in no repository and has its packages in demo\web.
func lastScan(t *testing.T) (a *api, demo string, choice object) {
	t.Helper()
	home, err := filepath.EvalSymlinks(testenv.Home(t))
	must(t, err)
	demo = filepath.Join(home, "work", "demo")
	put(t, filepath.Join(demo, "web", "package.json"), "{}")
	put(t, filepath.Join(demo, "web", "package-lock.json"), "{}")
	put(t, filepath.Join(demo, "web", "node_modules", "a", "b", "c"), "content")
	put(t, filepath.Join(demo, "api", "main.py"), "")
	put(t, filepath.Join(home, "sessions", "old"), demo)
	old := time.Now().Add(-30 * 24 * time.Hour)
	for _, dir := range []string{demo, filepath.Join(home, "sessions")} {
		must(t, filepath.WalkDir(dir, func(path string, _ fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			return os.Chtimes(path, old, old)
		}))
	}
	paths, err := appdir.Resolve()
	must(t, err)
	cfg, err := paths.ReadConfig()
	must(t, err)
	r := scan.Run(home, cfg, nil)
	for _, i := range r.Items {
		if i.Kind == scan.Dependency {
			if !i.DefaultSelected || i.Project.Root != demo {
				t.Fatalf("%+v", i)
			}
			choice = object{"ids": []string{i.ID}}
		}
	}
	if choice == nil {
		t.Fatal(r)
	}
	(&api{result: &r, scannedAt: now()}).save(paths, cfg)
	_, a = newHandler(Options{})
	if !a.stale {
		t.Fatal("nothing kept from the last run")
	}
	choice["scanId"] = a.scanID
	return a, demo, choice
}

func TestWindowsCleanFromLastScan(t *testing.T) {
	for name, change := range map[string]func(t *testing.T, a *api, demo, modules string, choice object){
		"same": func(*testing.T, *api, string, string, object) {},
		"manual": func(t *testing.T, a *api, demo, _ string, _ object) {
			for n := range a.result.Items {
				a.result.Items[n].DefaultSelected = false
			}
			put(t, filepath.Join(demo, "web", "main.js"), "")
		},
		"source": func(t *testing.T, _ *api, demo, _ string, _ object) {
			put(t, filepath.Join(demo, "web", "main.js"), "")
		},
		// The rest of the project counts, not only the folder of the packages.
		"elsewhere": func(t *testing.T, _ *api, demo, _ string, _ object) {
			put(t, filepath.Join(demo, "api", "main.py"), "new")
		},
		"session": func(t *testing.T, _ *api, demo, _ string, _ object) {
			put(t, filepath.Join(filepath.Dir(filepath.Dir(demo)), "sessions", "new"), demo)
		},
		"deep": func(t *testing.T, _ *api, _, modules string, _ object) {
			put(t, filepath.Join(modules, "a", "b", "c"), "new")
		},
		"gone": func(t *testing.T, _ *api, _, modules string, _ object) { must(t, os.Rename(modules, modules+".old")) },
		"junction": func(t *testing.T, _ *api, _, modules string, _ object) {
			must(t, os.Rename(modules, modules+".old"))
			must(t, exec.Command("cmd", "/c", "mklink", "/J", modules, modules+".old").Run())
		},
		"no lock": func(t *testing.T, _ *api, demo, _ string, _ object) {
			must(t, os.Remove(filepath.Join(demo, "web", "package-lock.json")))
		},
		"protected": func(t *testing.T, _ *api, _, modules string, _ object) {
			p, err := appdir.Resolve()
			must(t, err)
			c, err := p.ReadConfig()
			must(t, err)
			c.Protect.Paths = []string{modules}
			must(t, p.SaveConfig(c))
		},
		// The kept results are only a file. A path in it opens nothing.
		"forged": func(t *testing.T, a *api, demo, _ string, _ object) {
			other := filepath.Join(filepath.Dir(filepath.Dir(demo)), "private", "node_modules")
			put(t, filepath.Join(other, "x"), "")
			put(t, filepath.Join(filepath.Dir(other), "package.json"), "{}")
			for n := range a.result.Items {
				a.result.Items[n].Path = other
			}
			a.result.Roots = []string{filepath.Dir(filepath.Dir(demo))}
		},
	} {
		t.Run(name, func(t *testing.T) {
			a, demo, choice := lastScan(t)
			modules := filepath.Join(demo, "web", "node_modules")
			change(t, a, demo, modules, choice)
			code, plan := post(t, a, "/api/plan", choice)
			want := float64(0)
			if name == "same" || name == "manual" {
				want = 1
			}
			if name == "forged" {
				if code != 409 {
					t.Fatal(code, plan)
				}
				return
			}
			if code != 200 || plan["planned"] != want {
				t.Fatal(code, plan)
			}
			if told := len(plan["changed"].([]any)) + len(plan["protected"].([]any)); want == 0 && told != 1 {
				t.Fatal("not explained", plan)
			}
		})
	}
}

// The page scans as soon as it opens. A clean-up asked for meanwhile goes first.
func TestWindowsCleanStopsScan(t *testing.T) {
	a, demo, choice := lastScan(t)
	home := filepath.Dir(filepath.Dir(demo))
	block := filepath.Join(home, "block")
	put(t, block, "")
	paths, err := appdir.Resolve()
	must(t, err)
	cfg, err := paths.ReadConfig()
	must(t, err)
	a.mu.Lock()
	a.begin(paths, cfg, home)
	job := a.scanning
	a.mu.Unlock()
	go func() {
		<-job.done
		os.Remove(block)
	}()
	code, plan := post(t, a, "/api/plan", choice)
	if code != 200 || plan["planned"] != float64(1) {
		t.Fatal(code, plan)
	}
	code, state := post(t, a, "/api/clean", object{"planId": plan["planId"]})
	if code != 200 {
		t.Fatal(code, state)
	}
	for end := time.Now().Add(10 * time.Second); a.cleaning.Load() && time.Now().Before(end); {
		time.Sleep(10 * time.Millisecond)
	}
	if _, err := os.Lstat(filepath.Join(demo, "web", "node_modules")); !os.IsNotExist(err) {
		t.Fatal(err, a.run)
	}
	_, next := newHandler(Options{})
	if next.result == nil || !next.stale {
		t.Fatal("what is left was not kept")
	}
	for _, i := range next.result.Items {
		if i.Kind == scan.Dependency {
			t.Fatal(i)
		}
	}
}
