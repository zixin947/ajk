package safety

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSelfDoesNotHideOtherProcessInTheSameProject(t *testing.T) {
	root := filepath.Join(t.TempDir(), "project")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	for _, selfFirst := range []bool{false, true} {
		paths, own, seen := map[string]bool{}, map[string]bool{}, map[string]bool{}
		add := func(self bool) { addProcessPath(paths, own, seen, root, self) }
		if selfFirst {
			add(true)
			add(false)
		} else {
			add(false)
			add(true)
		}
		includeSelf(paths, own)
		if !paths[root] || paths["\x00"+root] {
			t.Errorf("selfFirst=%v: paths=%v own=%v", selfFirst, paths, own)
		}
	}
}

func TestWorkingDirOfThisProcess(t *testing.T) {
	want, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	got, err := workingDir(uint32(os.Getpid()))
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Clean(got) != filepath.Clean(want) {
		t.Fatalf("working directory %q, want %q", got, want)
	}
}

func TestWorkingDirOfWoW64Process(t *testing.T) {
	if runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
		t.Skip("requires a 64-bit test process")
	}
	helper := filepath.Join(os.Getenv("WINDIR"), "SysWOW64", "cmd.exe")
	if _, err := os.Stat(helper); err != nil {
		t.Skipf("32-bit Windows command processor is unavailable: %v", err)
	}
	root := filepath.Join(t.TempDir(), "project")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(helper, "/c", "ping -n 30 127.0.0.1 >nul")
	cmd.Dir = root
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	got, err := workingDir(uint32(cmd.Process.Pid))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.EqualFold(filepath.Clean(got), filepath.Clean(root)) {
		t.Fatalf("32-bit working directory %q, want %q", got, root)
	}
}
