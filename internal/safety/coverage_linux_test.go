package safety

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
)

func TestProcCoverage(t *testing.T) {
	for _, tc := range []struct {
		name     string
		failures []error
		blocked  bool
		warning  string
	}{
		{"one", []error{syscall.EACCES, nil, nil}, false, "有 1 个进程无法检查占用"},
		{"half", []error{nil, syscall.EPERM}, false, "有 1 个进程无法检查占用"},
		{"majority", []error{nil, syscall.EACCES, syscall.EPERM}, true, "有 2 个进程无法检查占用"},
		{"all", []error{syscall.EACCES, syscall.EPERM}, true, "有 2 个进程无法检查占用"},
		{"gone", []error{nil, nil, syscall.ESRCH, syscall.ENOENT}, false, ""},
		{"unexpected", []error{nil, syscall.EIO}, true, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, item := fixture(t)
			old := readProcess
			t.Cleanup(func() { readProcess = old })
			// Inject per-process outcomes while exercising the real decision and warning paths.
			oldEntries := procEntries
			t.Cleanup(func() { procEntries = oldEntries })
			dir := t.TempDir()
			for j := range tc.failures {
				must(t, os.Mkdir(filepath.Join(dir, strconv.Itoa(10000+j)), 0700))
			}
			procEntries = func() ([]os.DirEntry, error) { return os.ReadDir(dir) }
			n := 0
			readProcess = func(context.Context, string, map[string]bool) error { e := tc.failures[n]; n++; return e }
			inspector := NewInspector(t.Context(), p)
			if reason := inspector.Inspect(t.Context(), item); (reason != "") != tc.blocked || inspector.Warning != tc.warning {
				t.Fatal(reason, inspector.Warning)
			}
			if tc.warning != "" {
				trash := item
				trash.DeleteMode = scan.Trash
				if inspector.Inspect(t.Context(), trash) == "" {
					t.Fatal("incomplete trash check passed")
				}
			}
			n = 0
			result := p.Delete(t.Context(), item)
			if (result.Error != "") != tc.blocked || result.Warning != tc.warning {
				t.Fatal(result)
			}
		})
	}
}

func TestHidePID(t *testing.T) {
	testenv.Home(t)
	for _, s := range []string{"hidepid=2", "hidepid=invisible", "hidepid=1"} {
		if !restrictedProc(strings.NewReader("proc /proc proc rw," + s + " 0 0\n")) {
			t.Fatal(s)
		}
	}
	if restrictedProc(strings.NewReader("proc /proc proc rw,hidepid=0 0 0\n")) {
		t.Fatal("unrestricted proc")
	}
	if !restrictedProc(strings.NewReader("")) {
		t.Fatal("missing mount")
	}
}

func TestOnlySelfVisible(t *testing.T) {
	p, item := fixture(t)
	dir := t.TempDir()
	must(t, os.Mkdir(filepath.Join(dir, strconv.Itoa(os.Getpid())), 0700))
	old := procEntries
	t.Cleanup(func() { procEntries = old })
	procEntries = func() ([]os.DirEntry, error) { return os.ReadDir(dir) }
	reject(t, p, item, "占用状态未知")
}
