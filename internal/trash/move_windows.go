package trash

import (
	"fmt"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

type fileOp struct {
	window   uintptr
	function uint32
	from, to *uint16
	flags    uint16
	aborted  int32
	mappings uintptr
	title    *uint16
}

var shellOperation = syscall.NewLazyDLL("shell32.dll").NewProc("SHFileOperationW")

// reaches refuses places that have no recycle bin the shell would use.
func reaches(path string) error {
	name, err := syscall.UTF16FromString(path)
	if err != nil {
		return err
	}
	if len(name) > 260 || len(filepath.VolumeName(path)) != 2 {
		return never("unsupported recycle path")
	}
	drive, err := syscall.UTF16PtrFromString(mount(path))
	if err != nil {
		return err
	}
	driveType, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetDriveTypeW").Call(uintptr(unsafe.Pointer(drive)))
	runtime.KeepAlive(drive)
	if driveType != 3 {
		return never("recycle requires a local fixed drive")
	}
	return nil
}

func move(path string, before func(string) error) (string, error) {
	const (
		foDelete       = 3
		silent         = 0x4
		noConfirmation = 0x10
		allowUndo      = 0x40
		noErrorUI      = 0x400
	)
	from, err := syscall.UTF16FromString(path)
	if err != nil {
		return "", err
	}
	if err := reaches(path); err != nil {
		return "", err
	}
	if err := fits(path); err != nil {
		return "", err
	}
	_, was := noted(path)
	since := time.Now()
	from = append(from, 0)
	op := fileOp{function: foDelete, from: &from[0], flags: allowUndo | noConfirmation | noErrorUI | silent}
	if err := before("recycle-bin"); err != nil {
		return "", err
	}
	code, _, _ := shellOperation.Call(uintptr(unsafe.Pointer(&op)))
	runtime.KeepAlive(from)
	if code != 0 || op.aborted != 0 {
		return "", fmt.Errorf("SHFileOperationW code=%d aborted=%d", code, op.aborted)
	}
	if destroyed(path, was, since) {
		return "", ErrDestroyed
	}
	return "recycle-bin", nil
}
