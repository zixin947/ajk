package main

import (
	"os"
	"path/filepath"
	"testing"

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
