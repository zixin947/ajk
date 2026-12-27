package check

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"sync/atomic"

	"golang.org/x/sys/windows"

	"github.com/zixin947/ajk/internal/crew"
)

// Running names a file below root that a program was started from or has loaded,
// or "" if there is none. Windows lets such a folder be renamed and then refuses
// to delete that one file, when all the others are gone.
func Running(ctx context.Context, root string) (string, error) {
	var files []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			files = append(files, path)
		}
		if err == nil {
			err = ctx.Err()
		}
		return err
	})
	if err != nil {
		return "", err
	}
	var found atomic.Pointer[string]
	crew.Each(len(files), func(n int) {
		if found.Load() == nil && ctx.Err() == nil && loaded(files[n]) {
			found.CompareAndSwap(nil, &files[n])
		}
	})
	if path := found.Load(); path != nil {
		return *path, nil
	}
	return "", ctx.Err()
}

// loaded asks to write to a file, which Windows refuses while it runs. Nothing
// is written, and its time stays. A file with a second name can always be
// deleted, wherever it runs: pnpm gives every project a name for the same one.
func loaded(path string) bool {
	const all = windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE
	name, err := windows.UTF16PtrFromString(longPath(path))
	if err != nil {
		return false
	}
	h, err := windows.CreateFile(name, windows.FILE_WRITE_DATA, all, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err == nil {
		windows.CloseHandle(h)
	}
	if !errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
		return false
	}
	h, err = windows.CreateFile(name, windows.FILE_READ_ATTRIBUTES, all, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return true
	}
	defer windows.CloseHandle(h)
	var info windows.ByHandleFileInformation
	return windows.GetFileInformationByHandle(h, &info) != nil || info.NumberOfLinks < 2
}

// longPath is taken as it stands, however long it is.
func longPath(path string) string {
	if len(path) < windows.MAX_PATH-12 || path[0] == '\\' {
		return path
	}
	return `\\?\` + path
}
