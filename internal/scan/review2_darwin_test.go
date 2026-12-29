package scan

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPackageRootEvidence(t *testing.T) {
	for _, tc := range []struct {
		name  string
		block bool
	}{
		{".pnpm-workspace-state.json", false}, {".package_versions.json", false}, {".package-map.json", false}, {"__ngcc_entry_points__.json", false},
		{".DS_Store", false}, {".localized", false}, {"bottleneck/.env", false}, {"@scope/sdk/.env", false},
		{"bottleneck/examples/.env", true}, {"bottleneck/deep/.env", true}, {"no-manifest/.env", true}, {"wrong-name/.env", true}, {"missing-version/.env", true},
		{"bottleneck/.ENV", true}, {".env", true}, {"deploy.js", true}, {"credentials.mjs", true}, {"credentials.go", true}, {"credentials.css", true}, {"credentials.h", true}, {"bottleneck/credentials.h", false}, {".localized.bak", false}, {"__ngcc_entry_points__.json.old", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := filepath.Join(sandbox(t), "node_modules")
			for _, dir := range []string{"bottleneck", "@scope/sdk"} {
				write(t, filepath.Join(root, dir, "package.json"), `{"name":"`+dir+`","version":"1"}`)
			}
			if tc.name == "wrong-name/.env" {
				write(t, filepath.Join(root, "wrong-name/package.json"), `{"name":"other","version":"1"}`)
			}
			if tc.name == "missing-version/.env" {
				write(t, filepath.Join(root, "missing-version/package.json"), `{"name":"missing-version"}`)
			}
			write(t, filepath.Join(root, tc.name), "fixture")
			if got := protectionFor(t, root, Dependency); (got != "") != tc.block {
				t.Errorf("want blocked=%v got %q", tc.block, got)
			}
		})
	}
	t.Run("linked-env", func(t *testing.T) {
		root := filepath.Join(sandbox(t), "node_modules")
		write(t, filepath.Join(root, "bottleneck/package.json"), `{"name":"bottleneck","version":"1"}`)
		if e := os.Symlink("../data", filepath.Join(root, "bottleneck/.env")); e != nil {
			t.Fatal(e)
		}
		if protectionFor(t, root, Dependency) == "" {
			t.Error("link accepted")
		}
	})
}
func TestFinderFiles(t *testing.T) {
	for _, name := range []string{".DS_Store", ".localized"} {
		t.Run(name, func(t *testing.T) {
			root := sandbox(t)
			env := filepath.Join(root, ".venv")
			for _, path := range []string{"bin/python", "bin/activate", "pyvenv.cfg", name, "bin/" + name} {
				write(t, filepath.Join(env, path), "x")
			}
			i := Item{Path: env, Kind: Dependency}
			if _, b := i.Ownership(t.Context()); b != "" {
				t.Error(b)
			}
			if b := protectionFor(t, env, Dependency); b != "" {
				t.Error(b)
			}
			for _, i := range []Item{{Path: filepath.Join(root, "Cache"), Kind: AgentCache, Agent: "cursor"}, {Path: filepath.Join(root, "Derived"), Kind: ToolCache, Tool: "xcode-derived"}} {
				write(t, filepath.Join(i.Path, name), "x")
				if e := i.checkLayout(t.Context()); e != nil {
					t.Error(e)
				}
			}
		})
	}
}
