package gui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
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

func TestEvidenceChoice(t *testing.T) {
	for _, mode := range []string{"none", "large", "symlink"} {
		t.Run(mode, func(t *testing.T) {
			a, d, q := cachedV(t)
			lock := filepath.Join(d, "package-lock.json")
			switch mode {
			case "none":
				mustV(t, os.WriteFile(filepath.Join(d, "package.json"), []byte("invalid"), 0600))
			case "large":
				mustV(t, os.Truncate(lock, 65<<20))
			case "symlink":
				mustV(t, os.Symlink(lock, filepath.Join(d, "yarn.lock")))
			}
			home, e := os.UserHomeDir()
			mustV(t, e)
			r := scan.RunWithDiscovery(home, appdir.Config{}, []string{d}, false)
			if len(r.Items) != 1 || mode == "none" && (r.Items[0].DefaultSelected || r.Items[0].Restore != "none") {
				t.Fatal(r)
			}
			a.result = &r
			a.stale = false
			a.scannedAt = now()
			code, res := post(t, a, "/api/plan", q)
			if code != 200 {
				t.Fatal(code, res)
			}
			if mode == "large" {
				if res["planned"] != float64(0) || len(a.plan.Protected) != 1 || !strings.Contains(a.plan.Protected[0].Protected, "无法核对") {
					t.Fatal("计划未提前保护", a.plan.Protected)
				}
				return
			}
			if a.plan.Planned != 1 {
				t.Fatal(res)
			}
			code, res = post(t, a, "/api/clean", object{"planId": res["planId"]})
			if code != 200 {
				t.Fatal(code, res)
			}
			deadline := time.Now().Add(10 * time.Second)
			for a.cleaning.Load() && time.Now().Before(deadline) {
				time.Sleep(10 * time.Millisecond)
			}
			_, state := post(t, a, "/api/state", nil)
			if _, e := os.Stat(filepath.Join(d, "node_modules")); !os.IsNotExist(e) {
				t.Fatalf("未清理 %+v", state["run"])
			}
		})
	}
}
