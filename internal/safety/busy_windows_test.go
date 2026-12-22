package safety

import (
	"syscall"
	"testing"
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
