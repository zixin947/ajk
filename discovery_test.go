package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
)

func TestSessionDiscovery(t *testing.T) {
	home := testenv.Home(t)
	put := func(path, body string) {
		path = filepath.Join(home, path)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	put("nested/deep/app/.git/HEAD", "")
	put("nested/deep/app/package.json", "{}")
	put("nested/deep/app/node_modules/a", "a")
	put("nested/deep/app/sub/file", "")
	put("Dropbox/app/package.json", "{}")
	put("outside/deep/app/package.json", "{}")
	put("outside/deep/app/dist/file", "")
	claude := func(name, path string) {
		data, _ := json.Marshal(map[string]string{"cwd": path})
		put(".claude/projects/"+name+"/"+name+".jsonl", "{}\n"+string(data))
	}
	root := filepath.Join(home, "nested", "deep", "app")
	claude("good", root)
	claude("home", home)
	claude("parent", filepath.Dir(home))
	claude("missing", filepath.Join(home, "missing"))
	claude("sync", filepath.Join(home, "Dropbox", "app"))
	put(".claude/projects/x/bad.jsonl", "private-text{")
	codex := ".codex/sessions/2026/01/01/"
	data, _ := json.Marshal(map[string]any{"type": "session_meta", "payload": map[string]string{"cwd": filepath.Join(root, "sub")}})
	put(codex+"rollout-good.jsonl", string(data))
	put(codex+"rollout-large.jsonl", strings.Repeat("x", 600<<10))
	cfg := appdir.Config{}
	roots, warnings := scan.ListRoots(home, cfg)
	if len(roots) != 1 || filepath.Base(roots[0].Path) != "app" || len(warnings) != 2 || strings.Contains(strings.Join(warnings, " "), "private-text") {
		t.Fatal(roots, warnings)
	}
	result := scan.Run(home, cfg, nil)
	projects := slices.DeleteFunc(slices.Clone(result.Items), func(i scan.Item) bool { return i.Kind == scan.AgentStorage })
	if len(projects) != 1 || !slices.Equal(projects[0].Project.Agents, []string{"claudecode", "codex"}) || projects[0].Agent != "" {
		t.Fatal(result)
	}
	off := scan.RunWithDiscovery(home, cfg, nil, false)
	if len(off.Items) != 0 || len(off.Warnings) != 0 {
		t.Fatal(off)
	}
	cfg.Roots = []string{root, filepath.Join(root, "sub")}
	roots, _ = scan.ListRoots(home, cfg)
	if len(roots) != 1 || !slices.Contains(roots[0].Sources, "用户添加") {
		t.Fatal(roots)
	}
}
