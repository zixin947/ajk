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
