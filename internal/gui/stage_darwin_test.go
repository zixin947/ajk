package gui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/safety"
)

func TestStageOutput(t *testing.T) {
	a, d, q := cachedV(t)
	target := filepath.Join(d, "node_modules")
	mustV(t, os.Chmod(target, 0500))
	defer func() {
		if _, err := os.Stat(target); err == nil {
			mustV(t, os.Chmod(target, 0700))
		}
		matches, e := filepath.Glob(filepath.Join(d, ".node_modules.ajk-deleting-*"))
		mustV(t, e)
		for _, path := range matches {
			mustV(t, os.Chmod(path, 0700))
		}
	}()
	code, res := post(t, a, "/api/plan", q)
	if code != 200 || a.plan.Planned != 1 {
		t.Fatal(code, res)
	}
	paths, e := appdir.Resolve()
	mustV(t, e)
	h, e := os.UserHomeDir()
	mustV(t, e)
	a.run = object{"items": []object{}}
	a.execute(paths, safety.Policy{Home: h, Roots: a.result.Roots}, a.plan)
	r := a.plan.Items[0].Result
	if r.Error == "" || r.StagingPath == "" {
		t.Fatal("没有触发暂存失败", r)
	}
	if len(a.result.Items) != 0 || a.result.TotalBytes != 0 || a.result.ReclaimableBytes != 0 {
		t.Error("暂存后原条目仍在列表", len(a.result.Items), a.result.TotalBytes, a.result.ReclaimableBytes)
	}
	_, state := post(t, a, "/api/state", nil)
	item := state["run"].(map[string]any)["items"].([]any)[0].(map[string]any)
	if item["stagingPath"] != r.StagingPath {
		t.Fatal("缺少 stagingPath", item)
	}
}
