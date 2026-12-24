package gui

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestChangedLockAfterPlan(t *testing.T) {
	a, d, q := cachedV(t)
	code, res := post(t, a, "/api/plan", q)
	if code != 200 || a.plan.Planned != 1 {
		t.Fatal(code, res)
	}
	mustV(t, os.WriteFile(filepath.Join(d, "package-lock.json"), []byte(`{"lockfileVersion":3}`), 0600))
	code, res = post(t, a, "/api/clean", object{"planId": res["planId"]})
	if code != 200 {
		t.Fatal(code, res)
	}
	deadline := time.Now().Add(10 * time.Second)
	for a.cleaning.Load() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	_, state := post(t, a, "/api/state", nil)
	run := state["run"].(map[string]any)
	if run["status"] != "done" || run["done"] != float64(1) || run["skipped"] != float64(1) || run["failed"] != float64(0) || run["success"] != float64(0) {
		t.Fatal(run)
	}
	item := run["items"].([]any)[0].(map[string]any)
	if item["skipped"] != true || item["error"] == "" {
		t.Fatal(item)
	}
	_, e := os.Stat(filepath.Join(d, "node_modules/a/b/c"))
	mustV(t, e)
}
