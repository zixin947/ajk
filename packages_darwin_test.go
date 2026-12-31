package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/clean"
	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
)

var packageExamples = []string{"src/data/alg-rsa-encryption.der", "fixture.pem", "sample.log", "test.db", "events.jsonl", ".env", "signed.asc", "auth.json"}

const registryName = "index.crates.io-1949cf8c6b5b557f"

func checkPackageItem(t *testing.T, h string, allowed bool) scan.Item {
	t.Helper()
	r := scan.Run(h, appdir.Config{}, nil)
	if len(r.Items) != 1 {
		t.Fatalf("expected one row, got %d", len(r.Items))
	}
	i := r.Items[0]
	if i.DefaultSelected || i.Size.Status != "complete" || allowed && (i.Protected != "" || i.DeleteMode != scan.Permanent) || !allowed && (i.Protected == "" || i.DeleteMode != scan.ReportOnly) {
		t.Fatalf("allowed=%v: %s %s %s", allowed, i.DeleteMode, i.Protected, i.Path)
	}
	return i
}
func cleanPackageItem(t *testing.T, h string, i scan.Item) {
	t.Helper()
	result := (safety.Policy{Home: h}).Delete(t.Context(), i)
	if result.Error != "" || result.Bytes != i.Size.Estimate() || result.Bytes <= 0 {
		t.Fatal(result, i.Size)
	}
	if _, err := os.Lstat(i.Path); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
func TestRegistryPackages(t *testing.T) {
	h, _ := filepath.EvalSymlinks(testenv.Home(t))
	root := filepath.Join(h, ".cargo/registry/src")
	pkg := filepath.Join(root, registryName, "ring-0.17.8")
	fixtureFile(t, filepath.Join(pkg, "Cargo.toml"), `[package]
name = "ring"
version = "0.17.8"`)
	for _, n := range packageExamples {
		fixtureFile(t, filepath.Join(pkg, n), "published")
	}
	checkPackageItem(t, h, false)
	ok := filepath.Join(pkg, ".cargo-ok")
	for _, mark := range []string{"ok", "", "ok\n", "bad", `{"v":2}`} {
		fixtureFile(t, ok, mark)
		checkPackageItem(t, h, mark == "ok" || mark == "")
	}
	fixtureFile(t, ok, "ok")
	manifest := filepath.Join(pkg, "Cargo.toml")
	fixtureFile(t, manifest, `[package]
name="another"
version="0.17.8"`)
	checkPackageItem(t, h, false)
	fixtureFile(t, manifest, `[package]
name="ring"
version="0.17.8"`)
	fixtureFile(t, ok, `{"v":1}`)
	i := checkPackageItem(t, h, true)
	fixtureFile(t, ok, `{"v":2}`)
	if got := (safety.Policy{Home: h}).Delete(t.Context(), i); got.Error == "" {
		t.Fatal("changed marker")
	}
	fixtureFile(t, ok, `{"v":1}`)
	for _, f := range []string{filepath.Join(root, "notes.txt"), filepath.Join(root, registryName, "notes.txt"), filepath.Join(pkg, ".git", "HEAD")} {
		fixtureFile(t, f, "private")
		checkPackageItem(t, h, false)
		if err := os.Remove(f); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Remove(filepath.Join(pkg, ".git")); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(pkg, "alias")
	if err := os.Symlink(ok, link); err != nil {
		t.Fatal(err)
	}
	checkPackageItem(t, h, false)
	os.Remove(link)
	item := checkPackageItem(t, h, true)
	archiveFixture(t, pkg)
	cleanPackageItem(t, h, item)
}
func TestArchiveOnly(t *testing.T) {
	h, _ := filepath.EvalSymlinks(testenv.Home(t))
	root := filepath.Join(h, ".cargo/registry/cache", registryName)
	fixtureFile(t, filepath.Join(root, "ring-0.17.8.crate"), "archive")
	checkPackageItem(t, h, true)
	fixtureFile(t, filepath.Join(root, "mine.txt"), "private")
	checkPackageItem(t, h, false)
}
func checkoutFixture(t *testing.T, h string, swift bool) (string, string, func(...string) string) {
	t.Helper()
	repo := filepath.Join(h, "seed")
	if err := os.MkdirAll(repo, 0700); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) string {
		t.Helper()
		c := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=Test", "-c", "user.email=test@example.org", "-c", "core.fsmonitor=false", "-c", "core.hooksPath=/dev/null", "-c", "filter.untrusted.clean="}, args...)...)
		b, e := c.CombinedOutput()
		if e != nil {
			t.Fatal(e, string(b))
		}
		return strings.TrimSpace(string(b))
	}
	git("init", "-b", "main")
	for _, name := range packageExamples {
		fixtureFile(t, filepath.Join(repo, name), "test")
	}
	fixtureFile(t, filepath.Join(repo, ".gitattributes"), "*.log filter=untrusted\n")
	git("add", "-f", ".")
	git("commit", "-m", "base")
	head := git("rev-parse", "HEAD")
	root := filepath.Join(h, ".cargo/git/checkouts")
	target := filepath.Join(root, "pkg-0123456789abcdef", head[:7])
	if swift {
		root = filepath.Join(h, "Library/Developer/Xcode/DerivedData/Demo-abcdefghijklmnopqrstuvwxyzaa")
		fixtureFile(t, filepath.Join(root, "info.plist"), `<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict><key>WorkspacePath</key><string>`+h+`/Demo.xcworkspace</string></dict></plist>`)
		target = filepath.Join(root, "SourcePackages/checkouts/Example")
	}
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(repo, target); err != nil {
		t.Fatal(err)
	}
	repo = target
	if !swift {
		fixtureFile(t, filepath.Join(repo, ".cargo-ok"), "")
	}
	git("update-ref", "refs/remotes/origin/main", head)
	git("config", "filter.untrusted.clean", "touch "+filepath.Join(h, "unsafe")+"; cat")
	git("config", "core.fsmonitor", filepath.Join(h, "probe"))
	fixtureFile(t, filepath.Join(h, "probe"), "#!/bin/sh\ntouch "+filepath.Join(h, "unsafe"))
	t.Cleanup(func() {
		if _, e := os.Stat(filepath.Join(h, "unsafe")); !os.IsNotExist(e) {
			t.Error("Git executed a configured program")
		}
	})
	return root, repo, git
}
func TestPackageCheckouts(t *testing.T) {
	for _, kind := range []string{"cargo", "swift", "swift-shared"} {
		t.Run(kind, func(t *testing.T) {
			h, _ := filepath.EvalSymlinks(testenv.Home(t))
			root, repo, g := checkoutFixture(t, h, kind != "cargo")
			if kind == "swift-shared" {
				mirror := filepath.Join(root, "SourcePackages/repositories/Example-12345")
				g("clone", "--bare", ".", mirror)
				gitdir := filepath.Join(repo, ".git")
				if e := os.Rename(gitdir, filepath.Join(h, "original-git")); e != nil {
					t.Fatal(e)
				}
				clone := filepath.Join(h, "shared")
				if b, e := exec.Command("git", "clone", "--shared", mirror, clone).CombinedOutput(); e != nil {
					t.Fatal(e, string(b))
				}
				if e := os.Rename(filepath.Join(clone, ".git"), gitdir); e != nil {
					t.Fatal(e)
				}
			}
			age := func() {
				old := time.Now().Add(-10 * 24 * time.Hour)
				if e := filepath.Walk(root, func(p string, _ os.FileInfo, e error) error {
					if e != nil {
						return e
					}
					return os.Chtimes(p, old, old)
				}); e != nil {
					t.Fatal(e)
				}
			}
			if kind == "cargo" {
				ok := filepath.Join(repo, ".cargo-ok")
				os.Remove(ok)
				checkPackageItem(t, h, false)
				fixtureFile(t, ok, "")
			}
			age()
			i := checkPackageItem(t, h, true)
			blockedAtPlan := func(reason string) {
				t.Helper()
				row := checkPackageItem(t, h, true)
				var plan clean.Plan
				if err := plan.Prepare(t.Context(), appdir.Paths{}, h, scan.Result{Items: []scan.Item{row}}, map[string]bool{row.ID: true}, false); err != nil || plan.Planned != 0 || len(plan.Protected) != 1 || !strings.Contains(plan.Protected[0].Protected, reason) {
					t.Fatalf("expected %s, got %+v, %v", reason, plan.Protected, err)
				}
			}
			file := filepath.Join(repo, "auth.json")
			fixtureFile(t, file, "edit")
			age()
			blockedAtPlan("未提交")
			if got := (safety.Policy{Home: h}).Delete(t.Context(), i); got.Error == "" {
				t.Fatal("late edit")
			}
			g("add", "auth.json")
			age()
			blockedAtPlan("未提交")
			g("reset", "--quiet", "HEAD", "--", "auth.json")
			fixtureFile(t, file, "test")
			extra := filepath.Join(repo, "private.txt")
			fixtureFile(t, extra, "mine")
			age()
			blockedAtPlan("未提交")
			os.Remove(extra)
			misplaced := filepath.Join(root, "other", ".git")
			fixtureFile(t, misplaced, "outside")
			age()
			checkPackageItem(t, h, false)
			os.Remove(misplaced)
			os.Remove(filepath.Dir(misplaced))
			if kind != "cargo" {
				g("commit", "--allow-empty", "-m", "local")
				age()
				blockedAtPlan("本地提交")
				g("update-ref", "refs/remotes/origin/main", "HEAD")
			}
			age()
			cleanPackageItem(t, h, checkPackageItem(t, h, true))
		})
	}
}

func TestFinderInCheckouts(t *testing.T) {
	for _, swift := range []bool{false, true} {
		h, _ := filepath.EvalSymlinks(testenv.Home(t))
		root, repo, _ := checkoutFixture(t, h, swift)
		i := scan.Item{Kind: scan.ToolCache, Tool: "cargo-checkouts", Path: root}
		if swift {
			i.Tool = "xcode-derived"
		}
		for _, p := range []string{repo, filepath.Dir(repo), root} {
			for _, name := range []string{".DS_Store", ".localized"} {
				fixtureFile(t, filepath.Join(p, name), "finder")
			}
		}
		if e := i.CheckPackages(t.Context()); e != nil {
			t.Error(e)
		}
	}
}
