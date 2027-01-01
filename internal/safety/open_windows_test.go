package safety

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/zixin947/ajk/internal/scan"
)

func TestWindowsIncompleteProjectSnapshot(t *testing.T) {
	item := scan.Item{Kind: scan.Dependency, ActivityRoot: t.TempDir()}
	unknown := Inspector{unknown: true, paths: map[string]bool{}}
	if !unknown.ProjectBusy(item) {
		t.Fatal("an incomplete process snapshot must protect project candidates")
	}
	partial := Inspector{Warning: "some processes could not be inspected", paths: map[string]bool{}}
	if partial.ProjectBusy(item) {
		t.Fatal("an unrelated process warning must not make every project busy")
	}
	item.Kind = scan.AgentSession
	if unknown.ProjectBusy(item) {
		t.Fatal("an incomplete process snapshot must not protect unrelated temporary items")
	}
}

func TestSelfDoesNotHideOtherProcessInTheSameProject(t *testing.T) {
	root := filepath.Join(t.TempDir(), "project")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	root, err := scan.ResolvePath(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, selfFirst := range []bool{false, true} {
		paths, own, seen := map[string]bool{}, map[string]bool{}, map[string]bool{}
		add := func(self bool) {
			if err := addProcessPath(paths, own, seen, root, self, true); err != nil {
				t.Fatal(err)
			}
		}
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

func TestProcessPathBehindJunctionMatchesScannedProject(t *testing.T) {
	real := filepath.Join(t.TempDir(), "elsewhere", "project")
	if err := os.MkdirAll(real, 0700); err != nil {
		t.Fatal(err)
	}
	real, err := scan.ResolvePath(real)
	if err != nil {
		t.Fatal(err)
	}
	linked := filepath.Join(t.TempDir(), "project")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", linked, real).CombinedOutput(); err != nil {
		t.Fatalf("create junction: %v: %s", err, out)
	}
	t.Cleanup(func() { _ = os.Remove(linked) })

	paths, own, seen := map[string]bool{}, map[string]bool{}, map[string]bool{}
	if err := addProcessPath(paths, own, seen, linked, false, true); err != nil {
		t.Fatal(err)
	}
	item := scan.Item{Kind: scan.Dependency, Path: filepath.Join(real, "node_modules"), Project: scan.Project{Root: real}}
	ins := &Inspector{paths: paths}
	if !ins.ProjectBusy(item) {
		t.Fatalf("process path %q did not protect scanned project %q; paths=%v", linked, real, paths)
	}
}

func TestWorkingDirOfThisProcess(t *testing.T) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(os.Getpid()))
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	sameUser, err := processBelongsToCurrentUser(h)
	if err != nil {
		t.Fatal(err)
	}
	if !sameUser {
		t.Fatal("current process was not recognized as belonging to the current user")
	}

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
