package main

import (
	"fmt"
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/clean"
	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func checkToolDefaults(t *testing.T, home string, r scan.Result) {
	t.Helper()
	for _, i := range r.Items {
		if i.DefaultSelected {
			t.Fatalf("unattended default: %s", i.Tool)
		}
	}
	r.SelectInteractiveCaches()
	for _, i := range r.Items {
		if i.DefaultSelected != (i.Protected == "" && i.DeleteMode == scan.Permanent) {
			t.Fatal(i)
		}
	}
	paths, err := appdir.Resolve()
	if err != nil {
		t.Fatal(err)
	}
	var safe clean.Plan
	if err := safe.Prepare(t.Context(), paths, home, r, nil, true); err != nil || len(safe.Items) != 0 {
		t.Fatal(err, safe.Items)
	}
}

func TestDirectToolScope(t *testing.T) {
	h, _ := filepath.EvalSymlinks(testenv.Home(t))
	for _, dir := range []string{".cargo/bin", ".cargo/git/db", ".gradle/caches", "Library/Caches/ms-playwright"} {
		fixtureFile(t, filepath.Join(h, dir, "oauth", "token.rs"), "data")
	}
	for _, n := range []string{"config.toml", "credentials.toml"} {
		fixtureFile(t, filepath.Join(h, ".cargo", n), "keep")
	}

	pkg := filepath.Join(h, ".cargo/registry/src", registryName, "oauth-1.0.0")
	fixtureFile(t, filepath.Join(pkg, "Cargo.toml"), `[package]
name = "oauth"
version = "1.0.0"`)
	fixtureFile(t, filepath.Join(pkg, ".cargo-ok"), `{"v":1}`)
	fixtureFile(t, filepath.Join(pkg, "src/token.rs"), "data")
	archiveFixture(t, pkg)
	checkoutFixture(t, h, false)
	p := safety.Policy{Home: h}
	r := scan.Run(h, appdir.Config{}, nil)
	checkToolDefaults(t, h, r)
	if len(r.Items) != 5 {
		t.Fatal(len(r.Items))
	}
	// The source must be checked before the download archive is removed.
	for n, i := range r.Items {
		if i.Tool == "cargo-registry-src" {
			r.Items[0], r.Items[n] = i, r.Items[0]
		}
	}
	for _, i := range r.Items {
		if i.Kind != scan.ToolCache {
			t.Fatal(i)
		}
		if !strings.HasPrefix(i.Tool, "cargo-") {
			if i.DeleteMode != scan.ReportOnly || p.Delete(t.Context(), i).Error == "" {
				t.Fatal(i)
			}
			continue
		}
		if i.Protected != "" {
			t.Fatal(i)
		}
		bad := i
		bad.Path = filepath.Join(h, ".cargo/git/db")
		if p.Delete(t.Context(), bad).Error == "" {
			t.Fatal("git db")
		}
		if got := p.Delete(t.Context(), i); got.Error != "" || got.Bytes != i.Size.Estimate() {
			t.Fatal(i, got)
		}
	}
	for _, n := range []string{"config.toml", "credentials.toml", "git/db", "bin"} {
		if _, e := os.Stat(filepath.Join(h, ".cargo", n)); e != nil {
			t.Fatal(e)
		}
	}
}
func TestDerivedData(t *testing.T) {
	h, _ := filepath.EvalSymlinks(testenv.Home(t))
	root := filepath.Join(h, "Library/Developer/Xcode/DerivedData")
	old := time.Now().Add(-9 * 24 * time.Hour)
	for _, name := range []string{"Demo", "Gone", "Recent", "Wrong", "Bad"} {
		dir := filepath.Join(root, name+"-abcdefghijklmnopqrstuvwxyzaa")
		project := filepath.Join(h, name+".xcodeproj")
		if name == "Wrong" {
			project = filepath.Join(h, "Demo.xcodeproj")
		}
		if name == "Demo" || name == "Recent" {
			if e := os.MkdirAll(project, 0700); e != nil {
				t.Fatal(e)
			}
		}
		body := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict><key>WorkspacePath</key><string>%s</string></dict></plist>`, project)
		if name == "Bad" {
			body = "invalid"
		}
		fixtureFile(t, filepath.Join(dir, "info.plist"), body)
		fixtureFile(t, filepath.Join(dir, "Build/data"), "output")
		if name != "Recent" {
			if e := filepath.Walk(dir, func(n string, _ os.FileInfo, e error) error {
				if e != nil {
					return e
				}
				return os.Chtimes(n, old, old)
			}); e != nil {
				t.Fatal(e)
			}
		}
	}
	r := scan.Run(h, appdir.Config{}, nil)
	checkToolDefaults(t, h, r)
	if len(r.Items) != 5 {
		t.Fatal(len(r.Items))
	}
	for _, i := range r.Items {
		name := strings.Split(filepath.Base(i.Path), "-")[0]
		if i.Tool != "xcode-derived" {
			t.Fatal(i)
		}
		if name == "Demo" || name == "Gone" {
			if i.DeleteMode != scan.Permanent || i.Protected != "" || name == "Gone" && !strings.Contains(i.Notice, "项目已不在") {
				t.Fatal(i)
			}
			if name == "Demo" {
				fixtureFile(t, filepath.Join(i.Path, "Build/new"), "new")
				if (safety.Policy{Home: h}).Delete(t.Context(), i).Error == "" {
					t.Fatal("recent change")
				}
			} else if got := (safety.Policy{Home: h}).Delete(t.Context(), i); got.Error != "" || got.Bytes != i.Size.Estimate() {
				t.Fatal(got)
			}
		} else if i.DeleteMode != scan.ReportOnly || i.Protected == "" {
			t.Fatal(i)
		}
	}
}
