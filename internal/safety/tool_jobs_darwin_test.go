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
