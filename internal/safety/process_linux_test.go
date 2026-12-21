package safety

import (
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// CI hosts may have unrelated same-UID processes with unreadable /proc data.
// Keep real kernel links for the test process and any specified child.
func isolateProcesses(t *testing.T, children ...int) {
	t.Helper()
	old := procEntries
	t.Cleanup(func() { procEntries = old })
	var entries []os.DirEntry
	for _, pid := range append(children, os.Getpid()) {
		info, err := os.Stat(filepath.Join("/proc", strconv.Itoa(pid)))
		must(t, err)
		entries = append(entries, fs.FileInfoToDirEntry(info))
	}
	procEntries = func() ([]os.DirEntry, error) { return entries, nil }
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
	isolateProcesses(t)
	f, err := os.Open(filepath.Join(item.Path, "file"))
	must(t, err)
	defer f.Close()
	reject(t, p, item, "正被占用")
}
