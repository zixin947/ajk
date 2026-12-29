package safety

import (
	"bufio"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
)

func TestOwnerRechecksJob(t *testing.T) {
	h, err := filepath.EvalSymlinks(testenv.Home(t))
	must(t, err)
	root := appdir.ToolCaches(h)["npm"]
	must(t, os.MkdirAll(root, 0700))
	must(t, os.WriteFile(filepath.Join(h, "npm"), []byte("#!/bin/sh\nif [ \"$1\" = config ]; then echo \"$HOME/.npm\"; else touch called; fi\n"), 0700))
	t.Setenv("PATH", h+":"+os.Getenv("PATH"))
	r := scan.RunWithDiscovery(h, appdir.Config{}, nil, false)
	if len(r.Items) != 1 || r.Items[0].Tool != "npm" {
		t.Fatal(r.Items)
	}
	// A process starts after scanning. Only its argv looks like an installer.
	must(t, os.WriteFile(filepath.Join(h, "ci"), []byte("echo ready; read -r done\n"), 0600))
	cmd := exec.CommandContext(t.Context(), "/bin/sh", "ci")
	cmd.Dir = h
	cmd.Args[0] = "npm"
	out, err := cmd.StdoutPipe()
	must(t, err)
	in, err := cmd.StdinPipe()
	must(t, err)
	must(t, cmd.Start())
	defer func() { in.Close(); cmd.Wait() }()
	if !bufio.NewScanner(out).Scan() {
		t.Fatal("job not ready")
	}
	if _, err = owner(t.Context(), h, r.Items[0]); !errors.Is(err, errToolBusy) {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(h, "called")); !os.IsNotExist(err) {
		t.Fatal("attempted to clean during install")
	}
}

func TestModulePreviewAndOwner(t *testing.T) {
	h, err := filepath.EvalSymlinks(testenv.Home(t))
	must(t, err)
	bin := t.TempDir()
	root := appdir.ToolCaches(h)["go-mod"]
	dir := filepath.Join(root, "example.test/one@v1.0.0")
	must(t, os.MkdirAll(dir, 0700))
	must(t, os.WriteFile(filepath.Join(dir, "main.go"), []byte("package demo"), 0444))
	// Simulate a file appearing while Go reports the module cache location.
	must(t, os.WriteFile(filepath.Join(bin, "go"), []byte("#!/bin/sh\nif [ \"$1\" = env ]; then touch \"$HOME/go/pkg/mod/example.test/one@v1.0.0/notes.pdf\"; echo \"$HOME/go/pkg/mod\"; else touch called; fi\n"), 0700))
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	r := scan.RunWithDiscovery(h, appdir.Config{}, nil, false)
	r.SelectInteractiveCaches()
	if len(r.Items) != 1 || !r.Items[0].DefaultSelected || r.Items[0].Tool != "go-mod" {
		t.Fatal(r.Items)
	}
	const why = "Go 模块内含可写文件，可能是后来添加或改过的"
	if _, err = owner(t.Context(), h, r.Items[0]); err == nil || err.Error() != why {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(h, "called")); !os.IsNotExist(err) {
		t.Fatal("clean called")
	}
	after := scan.RunDisplay(t.Context(), h, appdir.Config{}, nil, map[string]scan.Item{root: r.Items[0]})
	after.SelectInteractiveCaches()
	if len(after.Items) != 1 || after.Items[0].DefaultSelected || after.Items[0].Protected != why {
		t.Fatal(after.Items)
	}
}

func TestBusyCannotOverrideProtection(t *testing.T) {
	item := scan.Item{Kind: scan.ToolCache, Tool: "go", DeleteMode: scan.OwnerCommand}
	if !BusyTool(item, errToolBusy.Error()) || BusyTool(item, errJobUnknown.Error()) || BusyTool(item, "白名单") {
		t.Fatal("ambiguous activity")
	}
	item.Protected = "白名单"
	if BusyTool(item, errToolBusy.Error()) {
		t.Fatal("masked protection")
	}
	item.Protected = ""
	item.DeleteMode = scan.ReportOnly
	if BusyTool(item, errToolBusy.Error()) {
		t.Fatal("masked report-only")
	}
}
