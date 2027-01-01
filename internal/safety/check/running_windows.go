package check

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/zixin947/ajk/internal/crew"
)

// Running names a file below root that a program was started from or has loaded,
// or "" if there is none. Windows lets such a folder be renamed and then refuses
// to delete that one file, when all the others are gone.
func Running(ctx context.Context, root string) (string, error) {
	return first(ctx, root, func(path string, dir bool) (bool, error) {
		if dir {
			return false, nil
		}
		return loaded(path)
	})
}

// InUse also names what a program has open, or the folder it works in. Those keep
// a folder from being renamed, but not from being emptied file by file.
func InUse(ctx context.Context, root string) (string, error) {
	return first(ctx, root, func(path string, dir bool) (bool, error) {
		err := deleteProbe(path, windows.DELETE)
		if errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
			return true, nil
		}
		if dir {
			if err != nil && !errors.Is(err, windows.ERROR_FILE_NOT_FOUND) && !errors.Is(err, windows.ERROR_PATH_NOT_FOUND) {
				return false, err
			}
			return false, nil
		}
		return loaded(path)
	})
}

var deleteProbe = try

// first asks about the files and folders below root, and about root, until the
// answer is yes. Links are not followed.
func first(ctx context.Context, root string, ask func(path string, dir bool) (bool, error)) (string, error) {
	type entry struct {
		path string
		dir  bool
	}
	var all []entry
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err == nil && (d.IsDir() || d.Type().IsRegular()) {
			all = append(all, entry{path, d.IsDir()})
		}
		if err == nil {
			err = ctx.Err()
		}
		return err
	})
	if err != nil {
		return "", err
	}
	type answer struct {
		path string
		err  error
	}
	var found atomic.Pointer[answer]
	crew.Each(len(all), func(n int) {
		if found.Load() != nil || ctx.Err() != nil {
			return
		}
		if yes, err := ask(all[n].path, all[n].dir); yes || err != nil {
			found.CompareAndSwap(nil, &answer{all[n].path, err})
		}
	})
	if a := found.Load(); a != nil && a.err != nil {
		return "", fmt.Errorf("看不出有没有程序在用 %q: %w", a.path, a.err)
	} else if a != nil {
		return a.path, nil
	}
	return "", ctx.Err()
}

// loaded asks to write to a file, which Windows refuses while it runs. Nothing
// is written, and its time stays. A read-only file is refused to everybody, so
// there Windows has to say who uses it, which takes a hundred times as long.
// A second hard link does not guarantee that this one can be removed.
func loaded(path string) (bool, error) {
	err := loadProbe(path, windows.FILE_WRITE_DATA)
	if errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
		return true, nil
	}
	if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) || errors.Is(err, windows.ERROR_PATH_NOT_FOUND) {
		return false, nil
	}
	if !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		return false, err
	}
	h, err := open(path, windows.FILE_READ_ATTRIBUTES)
	if err != nil {
		return false, err
	}
	defer windows.CloseHandle(h)
	return used(h)
}

var loadProbe = try

// used says that a program has a file open or loaded. A handle that may only
// look at its attributes, as h, does not count.
func used(h windows.Handle) (bool, error) {
	const processesUsingFile = 47 // FileProcessIdsUsingFileInformation
	var list struct {
		n   uint32
		ids [64]uintptr
	}
	var status windows.IO_STATUS_BLOCK
	err := windows.NtQueryInformationFile(h, &status, (*byte)(unsafe.Pointer(&list)), uint32(unsafe.Sizeof(list)), processesUsingFile)
	if errors.Is(err, windows.STATUS_INFO_LENGTH_MISMATCH) || errors.Is(err, windows.STATUS_BUFFER_OVERFLOW) {
		return true, nil // more than there is room for
	}
	return err == nil && list.n > 0, err
}

func try(path string, access uint32) error {
	h, err := open(path, access)
	if err == nil {
		windows.CloseHandle(h)
	}
	return err
}

// open gets in nobody's way, and opens a link itself.
func open(path string, access uint32) (windows.Handle, error) {
	name, err := windows.UTF16PtrFromString(longPath(path))
	if err != nil {
		return 0, err
	}
	const all = windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE
	return windows.CreateFile(name, access, all, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
}

// longPath is taken as it stands, however long it is.
func longPath(path string) string {
	if len(path) < windows.MAX_PATH-12 || path[0] == '\\' {
		return path
	}
	return `\\?\` + path
}
