package main

import (
	"encoding/json"
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLateRoot(t *testing.T) {
	h, _ := filepath.EvalSymlinks(testenv.Home(t))
	put := func(p, v string) {
		if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(p, []byte(v), 0600); e != nil {
			t.Fatal(e)
		}
	}
	root := filepath.Join(h, "deep/a/project")
	put(filepath.Join(root, "package.json"), "{}")
	os.MkdirAll(filepath.Join(root, "node_modules"), 0700)
	b, _ := json.Marshal(map[string]string{"cwd": root})
	put(filepath.Join(h, ".claude/projects/demo/11111111-1111-1111-1111-111111111111.jsonl"), strings.Repeat("{}\n", 63)+string(b))
	r := scan.Run(h, appdir.Config{}, nil)
	seen := map[scan.Kind]bool{}
	for _, i := range r.Items {
		if i.Project.Root == root {
			seen[i.Kind] = true
		}
	}
	if !seen[scan.Dependency] || !seen[scan.AgentSession] {
		t.Fatal(seen)
	}
}
