package main

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/zixin947/ajk/internal/agent"
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
)

func TestPluginBoundary(t *testing.T) {
	testenv.Home(t)
	const prefix = "github.com/zixin947/ajk/plugins/"
	for _, root := range []string{"internal", "plugins", "main.go", "main_test.go"} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !strings.HasSuffix(path, ".go") {
				return nil
			}
			f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
			if err != nil {
				return err
			}
			for _, imp := range f.Imports {
				name, err := strconv.Unquote(imp.Path.Value)
				if err != nil {
					return err
				}
				if !strings.HasPrefix(name, prefix) {
					continue
				}
				if name == prefix+"all" && path == "main.go" {
					continue
				}
				if name != prefix+"all" && filepath.ToSlash(filepath.Dir(path)) == "plugins/all" {
					continue
				}
				t.Errorf("%s imports %s", path, name)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestRegisteredRoots(t *testing.T) {
	home := testenv.Home(t)
	wantItems := 3
	count := 4
	if runtime.GOOS == "darwin" {
		wantItems = 4
		count = 26
	}
	if len(agent.All()) != count {
		t.Fatal(agent.All())
	}
	for _, p := range agent.All() {
		if p.HomeRelative == "" && p.RepoRelative == "" {
			continue
		}
		base := filepath.Join(home, p.HomeRelative)
		if p.RepoRelative != "" {
			base = filepath.Join(home, "code", "repo", p.RepoRelative)
		}
		dir := filepath.Join(base, "example")
		if err := os.MkdirAll(filepath.Join(dir, "dist"), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "package.json"), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	got := scan.Run(home, appdir.Config{}, nil)
	seen := map[string]bool{}
	for _, item := range got.Items {
		seen[item.Agent] = true
	}
	if runtime.GOOS == "darwin" && !seen["orca"] {
		t.Fatal(got)
	}
	if len(got.Items) != wantItems || !seen["codex"] || !seen["claudecode"] || !seen["t3"] {
		t.Fatal(got)
	}
}
