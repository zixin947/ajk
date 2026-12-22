package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
)

func TestSelectionMatchesScan(t *testing.T) {
	h, err := filepath.EvalSymlinks(testenv.Home(t))
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(h, "code/demo")
	if e := exec.Command("git", "init", root).Run(); e != nil {
		t.Fatal(e)
	}
	write := func(p string, data []byte) {
		t.Helper()
		if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(p, data, 0600); e != nil {
			t.Fatal(e)
		}
	}
	for _, n := range []string{"dist/file", "package.json", "package-lock.json", "node_modules/a/b", "build/other"} {
		write(filepath.Join(root, n), []byte("{}"))
	}
	c := appdir.Config{}
	sel := scan.Selection{IDs: map[string]bool{}, Since: time.Now().Add(-time.Second)}
	for _, v := range scan.Run(h, c, nil).Items {
		if v.Kind == scan.Dependency || filepath.Base(v.Path) == "dist" {
			sel.IDs[v.ID] = true
			sel.Paths = append(sel.Paths, v.Path)
		}
	}
	data, e := json.Marshal(map[string]any{"cwd": root, "timestamp": time.Now(), "message": map[string]any{"content": []any{map[string]any{"type": "tool_use", "name": "Write", "input": map[string]string{"file_path": filepath.Join(root, "dist/file")}}}}})
	if e != nil {
		t.Fatal(e)
	}
	write(filepath.Join(h, ".claude/projects/demo/00000000-0000-0000-0000-000000000001.jsonl"), data)
	full := scan.Run(h, c, nil)
	part := scan.RunContext(t.Context(), h, c, nil, &sel)
	if len(part.Items) != 2 {
		t.Fatal(part)
	}
	for _, v := range part.Items {
		if v.Kind == scan.Build && v.Protected != "包含仅报告文件" {
			t.Fatal(v)
		}
		found := false
		for _, w := range full.Items {
			if v.ID == w.ID {
				found = true
				if v.Protected != w.Protected || v.DefaultSelected != w.DefaultSelected || v.Size.Estimate() != w.Size.Estimate() || v.ProjectActivity != w.ProjectActivity || v.Restore != w.Restore || v.Merged != w.Merged {
					t.Fatal(v, w)
				}
			}
		}
		if !found {
			t.Fatal(v)
		}
	}
}
