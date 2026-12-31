package safety

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
)

func TestTempOccupancyReasons(t *testing.T) {
	home := testenv.Home(t)
	root, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	item := scan.Item{Kind: scan.Build, ActivityRoot: root, Path: filepath.Join(root, "cache"), StorageKind: "agent-temp"}
	for _, tc := range []struct {
		i    *Inspector
		want string
	}{
		{&Inspector{unknown: true}, "未能完成"},
		{&Inspector{commands: map[string]bool{"": true, root: true}}, "未能读取"},
		{&Inspector{paths: map[string]bool{root: true}}, "打开的文件"},
		{&Inspector{commands: map[string]bool{root: true}}, "命令行引用"},
	} {
		if !strings.Contains(tc.i.TempBusy(item), tc.want) {
			t.Fatal(tc.want)
		}
	}
	// The shell holds no handle under root, but its quoted argument refers to it.
	cmd := exec.Command("/bin/sh", "-c", "read value", root)
	cmd.Dir = home
	pipe, e := cmd.StdinPipe()
	if e != nil {
		t.Fatal(e)
	}
	if e = cmd.Start(); e != nil {
		t.Fatal(e)
	}
	defer func() { pipe.Close(); cmd.Wait() }()
	i := NewProjectInspector(t.Context(), Policy{Home: home}, []scan.Item{item})
	if i.paths[root] || !strings.Contains(i.TempBusy(item), "命令行引用") {
		t.Fatal(i.TempBusy(item))
	}
}
