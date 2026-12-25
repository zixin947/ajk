package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
)

func TestPackageLayouts(t *testing.T) {
	for _, tc := range []struct {
		name  string
		item  scan.Item
		files []string
	}{
		{"Cache", scan.Item{Kind: scan.AgentCache, Agent: "claudecode"}, []string{"Cache_Data/index", "Cache_Data/index-dir/the-real-index", "Cache_Data/0123456789abcdef_0", "Cache_Data/0123456789abcdef_s"}},
		{"Code Cache", scan.Item{Kind: scan.AgentCache, Agent: "cursor"}, []string{"js/index", "js/index-dir/temp-index", "js/fedcba9876543210_1", "wasm/index", "webui_js/index"}},
		{"GPUCache", scan.Item{Kind: scan.AgentCache, Agent: "codex"}, []string{"index", "data_0", "data_1", "data_2", "data_3", "f_000abc"}},
		{"release", scan.Item{Kind: scan.AgentVersion, Agent: "codex"}, []string{"codex-package.json", "bin/codex", "codex-path/rg", "bin/codex-exec-server"}},
		{"Demo", scan.Item{Kind: scan.ToolCache, Tool: "xcode-derived"}, []string{"info.plist", "Build/my-notes.txt", "Index.noindex/data", "Logs/Build/log"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, _ := filepath.EvalSymlinks(testenv.Home(t))
			i := tc.item
			i.Path = filepath.Join(h, tc.name)
			for _, file := range tc.files {
				fixtureFile(t, filepath.Join(i.Path, file), "data")
			}
			if i.Kind == scan.AgentVersion {
				if err := os.Symlink("bin/codex", filepath.Join(i.Path, "codex")); err != nil {
					t.Fatal(err)
				}
			}
			if e := i.CheckPackages(t.Context()); e != nil {
				t.Fatal(e)
			}
			fixtureFile(t, filepath.Join(i.Path, ".DS_Store"), "finder")
			if e := i.CheckPackages(t.Context()); e != nil {
				t.Errorf("finder: %v", e)
			}
			if i.Tool == "xcode-derived" {
				for _, name := range []string{"OpenQuickly-ReferencedFrameworks.index-v1", "scm.plist", "Index/DataStore/test", "SymbolCache/data", "TextIndex/data", "XCBuildData/data"} {
					fixtureFile(t, filepath.Join(i.Path, name), "data")
				}
			}
			if e := i.CheckPackages(t.Context()); e != nil {
				t.Fatal(e)
			}
			for _, rel := range []string{"my-notes.txt", filepath.Join(filepath.Dir(tc.files[len(tc.files)-1]), "my-notes.txt")} {
				if i.Tool == "xcode-derived" && rel != "my-notes.txt" {
					continue
				}
				extra := filepath.Join(i.Path, rel)
				fixtureFile(t, extra, "mine")
				if i.CheckPackages(t.Context()) == nil {
					t.Errorf("accepted %s", rel)
				}
				if e := os.Remove(extra); e != nil {
					t.Fatal(e)
				}
			}
			if i.Kind == scan.AgentVersion {
				f := filepath.Join(i.Path, "bin/codex")
				old, e := os.Stat(f)
				if e != nil {
					t.Fatal(e)
				}
				time.Sleep(2 * time.Millisecond)
				fixtureFile(t, f, "edit")
				if e = os.Chtimes(f, old.ModTime(), old.ModTime()); e != nil {
					t.Fatal(e)
				}
				if i.CheckPackages(t.Context()) == nil {
					t.Error("edited executable accepted")
				}
			}
			link := filepath.Join(i.Path, "data_2")
			if tc.name == "GPUCache" {
				os.Remove(link)
			}
			if e := os.Symlink("index", link); e != nil {
				t.Fatal(e)
			}
			if i.CheckPackages(t.Context()) == nil {
				t.Error("link")
			}
		})
	}
}
