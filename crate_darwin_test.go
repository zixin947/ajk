package main

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/clean"
	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Build the independent archive before simulating edits.
func archiveFixture(t *testing.T, pkg string) string {
	t.Helper()
	dir := filepath.Dir(pkg)
	archive := filepath.Join(filepath.Dir(filepath.Dir(dir)), "cache", filepath.Base(dir), filepath.Base(pkg)+".crate")
	if e := os.MkdirAll(filepath.Dir(archive), 0700); e != nil {
		t.Fatal(e)
	}
	f, e := os.Create(archive)
	if e != nil {
		t.Fatal(e)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	e = filepath.Walk(pkg, func(path string, st os.FileInfo, e error) error {
		if e != nil {
			return e
		}
		if st.IsDir() || st.Name() == ".cargo-ok" {
			return nil
		}
		b, e := os.ReadFile(path)
		if e != nil {
			return e
		}
		rel, e := filepath.Rel(dir, path)
		if e != nil {
			return e
		}
		if e = tw.WriteHeader(&tar.Header{Name: rel, Size: int64(len(b)), Mode: 0644}); e != nil {
			return e
		}
		_, e = tw.Write(b)
		return e
	})
	if e != nil {
		t.Fatal(e)
	}
	for _, e := range []error{tw.Close(), gz.Close(), f.Close()} {
		if e != nil {
			t.Fatal(e)
		}
	}
	return archive
}
func TestCrateIntegrity(t *testing.T) {
	for _, what := range []string{"added", "edit", "backdate", "removed", "finder", "absent", "broken", "damaged-footer", "clean"} {
		t.Run(what, func(t *testing.T) {
			h, _ := filepath.EvalSymlinks(testenv.Home(t))
			pkg := filepath.Join(h, ".cargo/registry/src", registryName, "demo-1.2.3")
			fixtureFile(t, filepath.Join(pkg, "Cargo.toml"), "[package]\nname=\"demo\"\nversion=\"1.2.3\"\n")
			src := filepath.Join(pkg, "src/lib.rs")
			fixtureFile(t, src, "code")
			fixtureFile(t, filepath.Join(pkg, ".cargo-ok"), "ok")
			a := archiveFixture(t, pkg)
			var i scan.Item
			for _, v := range scan.Run(h, appdir.Config{}, nil).Items {
				if v.Tool == "cargo-registry-src" {
					i = v
				}
			}
			if i.ID == "" || i.Protected != "" {
				t.Fatal(i)
			}
			switch what {
			case "added":
				fixtureFile(t, filepath.Join(pkg, "my-notes.txt"), "mine")
			case "edit", "backdate":
				st, e := os.Stat(src)
				if e != nil {
					t.Fatal(e)
				}
				fixtureFile(t, src, "mine")
				if what == "backdate" {
					if e = os.Chtimes(src, st.ModTime(), st.ModTime()); e != nil {
						t.Fatal(e)
					}
				}
			case "removed":
				if e := os.Remove(src); e != nil {
					t.Fatal(e)
				}
			case "finder":
				fixtureFile(t, filepath.Join(pkg, ".DS_Store"), "meta")
				fixtureFile(t, filepath.Join(pkg, ".localized"), "meta")
			case "absent":
				if e := os.Remove(a); e != nil {
					t.Fatal(e)
				}
			case "broken":
				fixtureFile(t, a, "broken")
			case "damaged-footer":
				st, e := os.Stat(a)
				if e != nil {
					t.Fatal(e)
				}
				if e = os.Truncate(a, st.Size()-1); e != nil {
					t.Fatal(e)
				}
			}
			err := i.CheckPackages(t.Context())
			if what == "clean" || what == "finder" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), "demo-1.2.3") {
				t.Fatalf("unsafe %s: %v", what, err)
			}
			if what == "added" {
				var plan clean.Plan
				if e := plan.Prepare(t.Context(), appdir.Paths{}, h, scan.Result{Items: []scan.Item{i}}, map[string]bool{i.ID: true}, false); e != nil || len(plan.Protected) != 1 || plan.Planned != 0 || !strings.Contains(plan.Protected[0].Protected, "demo-1.2.3") {
					t.Fatal(e, plan)
				}
				if got := (safety.Policy{Home: h}).Delete(t.Context(), i); !strings.Contains(got.Error, "demo-1.2.3") {
					t.Fatal(got)
				}
			}
		})
	}
}

func TestCleanCrateAndSource(t *testing.T) {
	h, _ := filepath.EvalSymlinks(testenv.Home(t))
	pkg := filepath.Join(h, ".cargo/registry/src", registryName, "demo-1.2.3")
	fixtureFile(t, filepath.Join(pkg, "Cargo.toml"), "[package]\nname=\"demo\"\nversion=\"1.2.3\"\n")
	fixtureFile(t, filepath.Join(pkg, ".cargo-ok"), "")
	archiveFixture(t, pkg)
	r := scan.Run(h, appdir.Config{}, nil)
	paths, e := appdir.Resolve()
	if e != nil {
		t.Fatal(e)
	}
	if len(r.Items) != 2 {
		t.Fatal(r.Items)
	}
	var p clean.Plan
	p.RunID = "testboth"
	if e = p.Prepare(t.Context(), paths, h, r, map[string]bool{r.Items[0].ID: true, r.Items[1].ID: true}, false); e != nil || p.Planned != 2 {
		t.Fatal(e, p.Protected)
	}
	if p.Items[0].Tool == "cargo-registry-src" {
		p.Items[0], p.Items[1] = p.Items[1], p.Items[0]
	}
	if e = p.Execute(t.Context(), paths, safety.Policy{Home: h}, io.Discard, nil); e != nil || p.Success != 2 || p.Bytes != p.PlannedBytes {
		t.Fatal(e, p)
	}
}

func TestCrateProgressCancel(t *testing.T) {
	h, _ := filepath.EvalSymlinks(testenv.Home(t))
	root := filepath.Join(h, ".cargo/registry/src")
	for _, name := range []string{"demo", "other"} {
		pkg := filepath.Join(root, registryName, name+"-1.2.3")
		fixtureFile(t, filepath.Join(pkg, "Cargo.toml"), "[package]\nname=\""+name+"\"\nversion=\"1.2.3\"\n")
		fixtureFile(t, filepath.Join(pkg, ".cargo-ok"), "ok")
		archiveFixture(t, pkg)
	}
	i := scan.Item{Kind: scan.ToolCache, Tool: "cargo-registry-src", Path: root}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	last := -1
	err := i.CheckPackagesWithProgress(ctx, func(done, total int) {
		if done != last+1 || total != 2 {
			t.Fatal(done, total)
		}
		last = done
		if done == 1 {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) || last != 1 {
		t.Fatal(err, last)
	}
}
