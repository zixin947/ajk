package gui

import (
	"bufio"
	"os"
	"os/exec"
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

func TestDefaultAfterReview(t *testing.T) {
	for _, mode := range []string{"source", "removed", "output", "argv", "quiet", "finder", "finderAndSource", "finderAndOutput"} {
		t.Run(mode, func(t *testing.T) {
			a, d, q := cachedV(t)
			finder := strings.HasPrefix(mode, "finder")
			if finder {
				// Refresh the project before showing the plan.
				// Chtimes leaves ctime fresh. Use empty folders so the
				// pre-plan refresh sees no newly imported sibling files.
				for _, parent := range []string{d, filepath.Join(d, "node_modules/a")} {
					quiet := filepath.Join(parent, "quiet")
					mustV(t, os.Mkdir(quiet, 0700))
					old := time.Now().Add(-30 * 24 * time.Hour)
					mustV(t, os.Chtimes(parent, old, old))
					mustV(t, os.WriteFile(filepath.Join(quiet, ".DS_Store"), nil, 0600))
				}
			}
			script := filepath.Join(d, "server.js")
			if mode == "source" || mode == "removed" {
				mustV(t, os.WriteFile(script, []byte("old"), 0600))
				at := time.Now().Add(-40 * 24 * time.Hour)
				mustV(t, os.Chtimes(script, at, at))
			}
			code, res := post(t, a, "/api/plan", q)
			if code != 200 || a.plan.Planned != 1 {
				t.Fatal(code, res)
			}
			output := filepath.Join(d, "node_modules/a/b/c")
			if finder {
				if safeEstimate(*a.result) != 0 {
					t.Fatal("low-disk estimate grew")
				}
				// Finder changes the project root, output root and a nested folder.
				for _, name := range []string{".localized", "node_modules/.DS_Store", "node_modules/a/b/.DS_Store"} {
					mustV(t, os.WriteFile(filepath.Join(d, name), []byte("view"), 0600))
				}
			}
			switch mode {
			case "source", "finderAndSource":
				mustV(t, os.WriteFile(script, []byte("start"), 0600))
			case "removed":
				mustV(t, os.Remove(script))
			case "output", "finderAndOutput":
				mustV(t, os.WriteFile(output, []byte("changed"), 0600))
			case "argv":
				cmd := exec.CommandContext(t.Context(), "/bin/sh", "-c", "echo ready; read -r line", filepath.Join(d, "server.js"))
				cmd.Dir = "/"
				in, e := cmd.StdinPipe()
				mustV(t, e)
				out, e := cmd.StdoutPipe()
				mustV(t, e)
				mustV(t, cmd.Start())
				defer func() { in.Close(); cmd.Wait() }()
				if !bufio.NewScanner(out).Scan() {
					t.Fatal("service failed")
				}
			}
			code, res = post(t, a, "/api/clean", object{"planId": res["planId"]})
			if code != 200 {
				t.Fatal(code, res)
			}
			deadline := time.Now().Add(30 * time.Second)
			for a.cleaning.Load() && time.Now().Before(deadline) {
				time.Sleep(10 * time.Millisecond)
			}
			_, state := post(t, a, "/api/state", nil)
			run := state["run"].(map[string]any)
			_, e := os.Stat(output)
			if mode == "quiet" {
				if !os.IsNotExist(e) || run["success"] != float64(1) {
					t.Fatal(run)
				}
				return
			}
			mustV(t, e)
			item := run["items"].([]any)[0].(map[string]any)
			want := "确认后项目有改动或无法复查"
			if finder {
				want = "扫描后有改动，请重新扫描"
			}
			if mode == "argv" {
				want = "项目正在使用"
			}
			if item["skipped"] != true || item["error"] != want {
				t.Fatal(item)
			}
		})
	}
}
