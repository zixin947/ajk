package safety

import (
	"errors"
	"github.com/zixin947/ajk/internal/testenv"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// Report only operation categories and errno, never process data.
func TestProcSnapshot(t *testing.T) {
	testenv.Home(t)
	_, _, err := openPaths(t.Context())
	if err == nil {
		return
	}
	var pe *os.PathError
	var errno syscall.Errno
	if !errors.As(err, &pe) || !errors.As(err, &errno) {
		t.Fatal("proc snapshot unavailable")
	}
	kind := "process metadata"
	switch filepath.Base(pe.Path) {
	case "cwd":
		kind = "cwd"
	case "fd":
		kind = "fd directory"
	case "proc":
		kind = "proc directory"
	default:
		if filepath.Base(filepath.Dir(pe.Path)) == "fd" {
			kind = "individual fd"
		}
	}
	code := map[syscall.Errno]string{syscall.EACCES: "EACCES", syscall.EPERM: "EPERM", syscall.ESRCH: "ESRCH", syscall.ENOENT: "ENOENT"}
	t.Fatalf("proc category=%s errno=%s (%d)", kind, code[errno], errno)
}

func TestProcUnavailable(t *testing.T) {
	p, item := fixture(t)
	old := procEntries
	t.Cleanup(func() { procEntries = old })
	procEntries = func() ([]os.DirEntry, error) { return nil, os.ErrPermission }
	reject(t, p, item, "占用状态未知")
}

func TestOpenDescriptor(t *testing.T) {
	p, item := fixture(t)
	f, err := os.Open(filepath.Join(item.Path, "file"))
	must(t, err)
	defer f.Close()
	reject(t, p, item, "正被占用")
}
