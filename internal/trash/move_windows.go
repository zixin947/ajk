package trash

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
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

// shell asks Windows to move something to the recycle bin.
var shell = func(path string) error {
	const (
		foDelete       = 3
		silent         = 0x4
		noConfirmation = 0x10
		allowUndo      = 0x40
		noErrorUI      = 0x400
	)
	from, err := syscall.UTF16FromString(path)
	if err != nil {
		return err
	}
	from = append(from, 0)
	op := fileOp{function: foDelete, from: &from[0], flags: allowUndo | noConfirmation | noErrorUI | silent}
	code, _, _ := shellOperation.Call(uintptr(unsafe.Pointer(&op)))
	runtime.KeepAlive(from)
	if code != 0 || op.aborted != 0 {
		return fmt.Errorf("SHFileOperationW code=%d aborted=%d", code, op.aborted)
	}
	return nil
}

func move(path string, before func(string) error) (string, error) {
	if err := reaches(path); err != nil {
		return "", err
	}
	if err := fits(path); err != nil {
		return "", err
	}
	dir, err := binOf(path)
	if err != nil {
		return "", err
	}
	names, err := listed(dir)
	if err != nil {
		return "", err
	}
	was, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	// Windows may only fill the file ID in a FileInfo on the first comparison.
	// Cache it before the shell moves the source path away.
	if !os.SameFile(was, was) {
		return "", errors.New("trash source identity is unknown")
	}
	since := time.Now()
	if err := before("recycle-bin"); err != nil {
		return "", err
	}
	// What the shell reports is not enough. It deletes for good without a word,
	// and may complain about something that is gone.
	failed := shell(path)
	now, err := os.Lstat(path)
	if err == nil && os.SameFile(was, now) {
		return "", cmp.Or(failed, ErrStill)
	}
	became := fate(dir, path, names, since, was)
	if became == ErrDestroyed {
		// Where nobody can look, as on a drive that was pulled out, that is not known.
		if _, e := os.Lstat(filepath.Dir(path)); e != nil || err != nil && !errors.Is(err, fs.ErrNotExist) {
			became = ErrUnsure
		}
	}
	if became != nil {
		return "", became
	}
	return "recycle-bin", nil
}
