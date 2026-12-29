package safety

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
)

const downloadHash = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa--"

type brewFixture struct {
	t                     *testing.T
	home, root, downloads string
}

func brewTest(t *testing.T) brewFixture {
	t.Helper()
	h, e := filepath.EvalSymlinks(testenv.Home(t))
	must(t, e)
	root := appdir.ToolCaches(h)["brew"]
	f := brewFixture{t, h, root, filepath.Join(root, "downloads")}
	t.Setenv("PATH", h)
	t.Setenv("HOMEBREW_CACHE", root)
	must(t, os.WriteFile(filepath.Join(h, "brew"), []byte(`#!/bin/sh
echo "$*" >> "$HOME/queries"
test "$#" = 1 && test "$1" = --cache || exit 99
echo "${FAKE_BREW_CACHE:-$HOME/Library/Caches/Homebrew}"
`), 0700))
	f.file("downloads/"+downloadHash+"pkg.tar.gz", "abc")
	return f
}
func (f brewFixture) file(rel, content string) string {
	p := filepath.Join(f.root, rel)
	must(f.t, os.MkdirAll(filepath.Dir(p), 0700))
	must(f.t, os.WriteFile(p, []byte(content), 0600))
	return p
}
func (f brewFixture) link(rel, target string) string {
	p := filepath.Join(f.root, rel)
	must(f.t, os.MkdirAll(filepath.Dir(p), 0700))
	must(f.t, os.Symlink(target, p))
	return p
}
func (f brewFixture) row() scan.Item {
	r := scan.RunWithDiscovery(f.home, appdir.Config{}, nil, false)
	if len(r.Items) != 1 || r.Items[0].Tool != "brew" || r.Items[0].DefaultSelected || r.ReclaimableBytes != 0 {
		f.t.Fatal(r.Items)
	}
	r.InteractiveDefaults(nil)
	return r.Items[0]
}
func (f brewFixture) exists(p string, want bool) {
	f.t.Helper()
	_, err := os.Lstat(filepath.Join(f.root, p))
	if want && err != nil || !want && !os.IsNotExist(err) {
		f.t.Fatal(p, want, err)
	}
}
func (f brewFixture) clean(row scan.Item) Result {
	return (Policy{Home: f.home}).Delete(f.t.Context(), row)
}

func TestBrewOnlyDownloads(t *testing.T) {
	f := brewTest(t)
	for _, p := range []string{"api/index.json", "bootsnap/state", "portable-ruby/bin/ruby", "Cellar/app", "Caskroom/app", "Cask/own", "other"} {
		f.file(p, "keep")
	}
	f.file("downloads/"+downloadHash+"part.incomplete", "12345")
	f.link("app.tar.gz", "downloads/"+downloadHash+"pkg.tar.gz")
	f.link("Cask/app.dmg", "../downloads/"+downloadHash+"pkg.tar.gz")
	f.link("Cask/absolute", filepath.Join(f.downloads, downloadHash+"part.incomplete"))
	f.link("Cask/broken", "../downloads/missing")
	f.link("Cask/external", "../other")
	f.link("api/ref", "../downloads/"+downloadHash+"pkg.tar.gz")
	f.link("outside", "downloads-fake/pkg.tar.gz")
	f.link("alias", "app.tar.gz")
	row := f.row()
	if !row.DefaultSelected || row.Size.Estimate() != 8 || row.Path != f.downloads || row.BrewLinks != 3 || row.DeleteMode != scan.Permanent {
		t.Fatal(row)
	}
	result := f.clean(row)
	if result.Error != "" || result.Bytes != 8 {
		t.Fatal(result)
	}
	for _, p := range []string{"app.tar.gz", "Cask/app.dmg", "Cask/absolute", "downloads/" + downloadHash + "part.incomplete", "downloads/" + downloadHash + "pkg.tar.gz"} {
		f.exists(p, false)
	}
	for _, p := range []string{"downloads", "api/index.json", "api/ref", "bootsnap/state", "portable-ruby/bin/ruby", "Cellar/app", "Caskroom/app", "Cask/own", "other", "Cask/broken", "Cask/external", "outside", "alias"} {
		f.exists(p, true)
	}
	b, e := os.ReadFile(filepath.Join(f.home, "queries"))
	must(t, e)
	if string(b) != "--cache\n--cache\n" {
		t.Fatalf("only two location queries expected: %q", b)
	}
}

func TestBrewRefusesUnknownScope(t *testing.T) {
	for _, mode := range []string{"env", "path", "hardlink", "redirect", "fake", "changed", "late-env", "late-path", "late-link", "late-file", "late-protection", "link-protection", "cache-copy", "cask-symlink"} {
		t.Run(mode, func(t *testing.T) {
			f := brewTest(t)
			f.link("app.tar.gz", "downloads/"+downloadHash+"pkg.tar.gz")
			root := f.root
			switch mode {
			case "env":
				t.Setenv("HOMEBREW_CACHE", f.home)
			case "path":
				t.Setenv("FAKE_BREW_CACHE", f.home)
			case "hardlink":
				must(t, os.Link(filepath.Join(f.downloads, downloadHash+"pkg.tar.gz"), filepath.Join(root, "mine")))
			case "redirect":
				must(t, os.Rename(f.downloads, filepath.Join(root, "mine")))
				f.link("downloads", "mine")
			case "cask-symlink":
				f.link("api/alias", "../downloads/"+downloadHash+"pkg.tar.gz")
				f.link("Cask", "api")
				i := f.row()
				if !i.DefaultSelected || i.BrewLinks != 1 || f.clean(i).Error != "" {
					t.Fatal(i)
				}
				f.exists("api/alias", true)
				return
			}
			i := f.row()
			switch mode {
			case "fake":
				i.Path = root
			case "changed":
				f.file("downloads/"+downloadHash+"pkg.tar.gz", "extra")
			case "late-env":
				t.Setenv("HOMEBREW_CACHE", f.home)
			case "late-path":
				t.Setenv("FAKE_BREW_CACHE", f.home)
			case "late-link":
				must(t, os.Remove(filepath.Join(root, "app.tar.gz")))
				f.link("app.tar.gz", "other")
			case "late-file":
				f.file("downloads/"+downloadHash+"new.tar", "mine")
			case "late-protection", "link-protection":
				paths, e := appdir.Resolve()
				must(t, e)
				cfg, e := paths.ReadConfig()
				must(t, e)
				p := filepath.Join(f.downloads, downloadHash+"pkg.tar.gz")
				if mode == "link-protection" {
					f.link("Cask/alias", "../downloads/"+downloadHash+"pkg.tar.gz")
					i = f.row()
					p = filepath.Join(root, "Cask")
				}
				cfg.Protect.Paths = []string{p}
				must(t, paths.SaveConfig(cfg))
			case "cache-copy":
				b, e := json.Marshal(i)
				must(t, e)
				i = scan.Item{}
				must(t, json.Unmarshal(b, &i))
			default:
				if i.DefaultSelected || i.Protected == "" || i.DeleteMode != scan.ReportOnly {
					t.Fatal(i)
				}
			}
			if got := f.clean(i); got.Error == "" || got.Bytes != 0 {
				t.Fatal(got)
			}
			f.exists("downloads/"+downloadHash+"pkg.tar.gz", true)
			f.exists("app.tar.gz", true)
		})
	}
}

func TestBrewActivity(t *testing.T) {
	for _, tc := range []struct {
		cmd  string
		busy bool
	}{
		{"brew install hello", true}, {"brew upgrade --cask", true}, {"/bin/bash /opt/homebrew/bin/brew fetch abc", true}, {"/ruby -W0 /opt/Homebrew/Library/Homebrew/brew.rb install x", true}, {"brew download foo", true}, {"brew --cache", false}, {"brew list", false}, {"node server.js brew install", false}, {"sh -c brew install", false},
	} {
		if building("brew", tc.cmd) != tc.busy {
			t.Error(tc.cmd)
		}
	}
	for _, mode := range []string{"incomplete", "installer"} {
		t.Run(mode, func(t *testing.T) {
			f := brewTest(t)
			part := f.file("downloads/"+downloadHash+"test.incomplete", "saving")
			i := f.row()
			if !i.DefaultSelected {
				t.Fatal(i)
			}
			if mode == "incomplete" {
				writer := exec.CommandContext(t.Context(), "/bin/sh", "-c", `exec 3>>"$1"; echo ready; read -r end`, "fixture", part)
				waitForBrew(t, writer)
			} else {
				// A fake process called brew install would also block real ps
				// checks in the CLI test running in another package.
				old := toolProcesses
				t.Cleanup(func() { toolProcesses = old })
				toolProcesses = func(context.Context) ([]byte, error) { return []byte("brew install example\n"), nil }
			}
			ins := NewInspector(t.Context(), Policy{Home: f.home})
			if why := ins.Inspect(t.Context(), i); !BusyTool(i, why) {
				t.Fatal(why)
			}
			if got := f.clean(i); !got.Skipped || got.Bytes != 0 || !strings.Contains(got.Error, "正在") {
				t.Fatal(got)
			}
			f.exists("downloads/"+downloadHash+"pkg.tar.gz", true)
			f.exists("downloads/"+downloadHash+"test.incomplete", true)
		})
	}
}

func waitForBrew(t *testing.T, cmd *exec.Cmd) {
	in, e := cmd.StdinPipe()
	must(t, e)
	out, e := cmd.StdoutPipe()
	must(t, e)
	must(t, cmd.Start())
	t.Cleanup(func() { in.Close(); cmd.Wait() })
	if !bufio.NewScanner(out).Scan() {
		t.Fatal("not ready")
	}
}

func TestBrewAfterIntent(t *testing.T) {
	for _, mode := range []string{"same-time", "moved", "new-link", "writing"} {
		t.Run(mode, func(t *testing.T) {
			f := brewTest(t)
			file := f.file("downloads/"+downloadHash+"demo.incomplete", "abc")
			row := f.row()
			got := (Policy{Home: f.home}).applyBatch(t.Context(), row, nil, nil, func(Result) error {
				switch mode {
				case "same-time":
					st, err := os.Stat(file)
					must(t, err)
					must(t, os.WriteFile(file, []byte("xyz"), 0600))
					must(t, os.Chtimes(file, st.ModTime(), st.ModTime()))
				case "moved":
					must(t, os.Rename(f.downloads, filepath.Join(f.root, "saved")))
					must(t, os.Symlink("saved", f.downloads))
				case "new-link":
					f.link("Cask/new", "../downloads/"+downloadHash+"demo.incomplete")
				case "writing":
					waitForBrew(t, exec.CommandContext(t.Context(), "/bin/sh", "-c", `exec 3>>"$1"; echo ready; read -r end`, "fixture", file))
				}
				return nil
			})
			if !got.Skipped || got.Error == "" || got.Bytes != 0 {
				t.Fatal(got)
			}
			f.exists("downloads/"+downloadHash+"pkg.tar.gz", true)
			f.exists("downloads/"+downloadHash+"demo.incomplete", true)
		})
	}
}

func TestBrewMixedDownloads(t *testing.T) {
	f := brewTest(t)
	other := []string{"合同.docx", "年会.mov", ".DS_Store", ".git/HEAD", "account.key", "local.sqlite", "auth.json", "nested/data", "abc--invalid", downloadHash + "nested/mine"}
	for _, name := range other {
		f.file("downloads/"+name, "keep")
	}
	f.file("downloads/"+downloadHash+"cert.pem", "1234")
	f.link("downloads/"+downloadHash+"linked", "../other")
	f.link("Cask/contract", "../downloads/合同.docx")
	must(t, os.Link(filepath.Join(f.downloads, "合同.docx"), filepath.Join(f.downloads, downloadHash+"duplicate")))
	i := f.row()
	if !i.DefaultSelected || i.Size.Bytes != 7 || i.Size.Estimate() != 7 || i.BrewLinks != 0 {
		t.Fatal(i)
	}
	if r := f.clean(i); r.Error != "" || r.Bytes != 7 {
		t.Fatal(r)
	}
	for _, name := range append(other, downloadHash+"duplicate", downloadHash+"linked") {
		f.exists("downloads/"+name, true)
	}
	f.exists("Cask/contract", true)
	f.exists("downloads/"+downloadHash+"cert.pem", false)
	if i = f.row(); i.DefaultSelected || i.Size.Bytes != 0 {
		t.Fatal(i)
	}
}
