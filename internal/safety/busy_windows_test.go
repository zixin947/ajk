package safety

import (
	"path/filepath"
	"syscall"
	"testing"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
)

func TestWindowsSharing(t *testing.T) {
	p, item := fixture(t)
	name, err := syscall.UTF16PtrFromString(item.Path)
	must(t, err)
	h, err := syscall.CreateFile(name, syscall.GENERIC_READ, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, nil, syscall.OPEN_EXISTING, syscall.FILE_FLAG_BACKUP_SEMANTICS, 0)
	must(t, err)
	defer syscall.CloseHandle(h)
	reject(t, p, item, "暂存失败")
}

// A scan does not open files, so one held exclusively is only noticed here.
func TestWindowsExclusiveFile(t *testing.T) {
	p, item := fixture(t)
	name, err := syscall.UTF16PtrFromString(filepath.Join(item.Path, "file"))
	must(t, err)
	h, err := syscall.CreateFile(name, syscall.GENERIC_READ, 0, nil, syscall.OPEN_EXISTING, 0, 0)
	must(t, err)
	defer syscall.CloseHandle(h)
	item = scan.Run(p.Home, appdir.Config{}, p.Roots).Items[0]
	reject(t, p, item, "暂存失败")
}
