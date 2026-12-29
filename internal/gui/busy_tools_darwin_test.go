package gui

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
)

func TestToolBusyBetweenPickerAndPlan(t *testing.T) {
	home, err := filepath.EvalSymlinks(testenv.Home(t))
	mustV(t, err)
	paths, err := appdir.Resolve()
	mustV(t, err)
	cfg, err := paths.ReadConfig()
	mustV(t, err)
	root := appdir.ToolCaches(home)["yarn"]
	mustV(t, os.MkdirAll(root, 0700))
	mustV(t, os.WriteFile(filepath.Join(root, "package"), []byte("demo"), 0600))
	mustV(t, os.WriteFile(filepath.Join(home, "yarn"), []byte("#!/bin/sh\nexit 1\n"), 0700))
	t.Setenv("PATH", home+":"+os.Getenv("PATH"))
	// Only the process title resembles an install. The shell waits on our pipe.
	mustV(t, os.WriteFile(filepath.Join(home, "install"), []byte("echo ready; read -r done\n"), 0600))
	cmd := exec.CommandContext(t.Context(), "/bin/sh", "install")
	cmd.Dir = home
	cmd.Args[0] = "yarn"
	out, err := cmd.StdoutPipe()
	mustV(t, err)
	in, err := cmd.StdinPipe()
	mustV(t, err)
	mustV(t, cmd.Start())
	defer in.Close()
	if !bufio.NewScanner(out).Scan() {
		t.Fatal("no ready signal")
	}
	_, a := newHandler(Options{})
	a.mu.Lock()
	a.beginScan(paths, cfg, home, false)
	job := a.scanning
	a.mu.Unlock()
	<-job.done
	row := a.result.Items[0]
	if !row.ToolBusy || !row.DefaultSelected || row.Protected != "" || a.result.ReclaimableBytes != 4 || safeEstimate(*a.result) != 0 {
		t.Fatal(row)
	}
	check := func(r scan.Result) *reviewed {
		x, code := review(t.Context(), paths, cfg, home, r, request{IDs: []string{row.ID}}, false, time.Now(), func(int, int) {})
		if code != "" {
			t.Fatal(code)
		}
		return x
	}
	held := check(*a.result)
	if held.plan.PlannedBytes != 0 || held.plan.Planned != 0 || len(held.plan.Protected) != 1 || !held.plan.Protected[0].ToolBusy || !held.result.Items[0].DefaultSelected || held.result.Items[0].Protected != "" {
		t.Fatal(held.plan, held.result.Items)
	}
	mustV(t, in.Close())
	_ = cmd.Wait()
	free := check(held.result)
	if free.plan.PlannedBytes != 4 || free.plan.Planned != 1 || free.result.Items[0].ToolBusy {
		t.Fatal(free.plan, free.result.Items)
	}
}

func TestBunLinkAppearsBeforeConfirmation(t *testing.T) {
	home, err := filepath.EvalSymlinks(testenv.Home(t))
	mustV(t, err)
	p, err := appdir.Resolve()
	mustV(t, err)
	cfg, err := p.ReadConfig()
	mustV(t, err)
	cache := appdir.ToolCaches(home)["bun"]
	mustV(t, os.MkdirAll(cache, 0700))
	mustV(t, os.WriteFile(filepath.Join(cache, "demo"), []byte("data"), 0600))
	mustV(t, os.WriteFile(filepath.Join(home, "bun"), []byte("#!/bin/sh\nexit 1\n"), 0700))
	t.Setenv("PATH", home+":"+os.Getenv("PATH"))
	project := filepath.Join(home, "code/demo")
	mustV(t, os.MkdirAll(project, 0700))
	mustV(t, os.WriteFile(filepath.Join(project, "package.json"), []byte("{}"), 0600))
	r := scan.Run(home, cfg, nil)
	r.SelectInteractiveCaches()
	if len(r.Items) != 1 || !r.Items[0].DefaultSelected {
		t.Fatal(r.Items)
	}
	check := func(r scan.Result) *reviewed {
		v, code := review(t.Context(), p, cfg, home, r, request{IDs: []string{r.Items[0].ID}}, false, time.Now(), func(int, int) {})
		if code != "" {
			t.Fatal(code)
		}
		return v
	}
	mustV(t, os.Symlink(cache, filepath.Join(project, "node_modules")))
	v := check(r)
	if len(v.changed) != 1 || v.plan.Planned != 0 || !v.result.Items[0].BunLinked || v.result.Items[0].DefaultSelected {
		t.Fatal(v.plan, v.changed, v.result.Items)
	}
	// After seeing the warning the user can still choose the linked cache explicitly.
	v = check(v.result)
	if v.plan.Planned != 1 || !v.plan.Items[0].BunLinked {
		t.Fatal(v.plan)
	}
}
