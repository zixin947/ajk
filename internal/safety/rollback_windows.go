package safety

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

func restoreStage(root *os.Root, stage, name string) error {
	src, e := windows.UTF16PtrFromString(filepath.Join(root.Name(), stage))
	if e != nil {
		return e
	}
	dst, e := windows.UTF16PtrFromString(filepath.Join(root.Name(), name))
	if e != nil {
		return e
	}
	// MoveFile refuses an existing destination.
	return windows.MoveFile(src, dst)
}
