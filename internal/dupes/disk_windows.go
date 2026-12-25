package dupes

import (
	"errors"
	"os"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// extended lets a system call take a path of any length.
func extended(path string) string {
	if strings.HasPrefix(path, `\\`) {
		return path
	}
	return `\\?\` + path
}

type state struct {
	volume  uint32
	id      uint64
	links   uint32
	size    int64
	changed int64
}

// look asks the open file, since a listing may be behind one being written.
func look(path string) (state, error) {
	f, err := os.Open(path)
	if err != nil {
		return state{}, err
	}
	defer f.Close()
	return stateOf(f)
}

func stateOf(f *os.File) (state, error) {
	h := windows.Handle(f.Fd())
	var i windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &i); err != nil {
		return state{}, err
	}
	var basic struct {
		created, accessed, written, changed int64
		attributes, _                       uint32
	}
	if err := windows.GetFileInformationByHandleEx(h, windows.FileBasicInfo, (*byte)(unsafe.Pointer(&basic)), uint32(unsafe.Sizeof(basic))); err != nil {
		return state{}, err
	}
	if i.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return state{}, errors.New("reparse point")
	}
	return state{i.VolumeSerialNumber, uint64(i.FileIndexHigh)<<32 | uint64(i.FileIndexLow), i.NumberOfLinks, int64(i.FileSizeHigh)<<32 | int64(i.FileSizeLow), basic.changed}, nil
}

// hold opens a file so that nobody can change, move or remove it meanwhile.
func hold(path string) (*os.File, error) {
	name, err := windows.UTF16PtrFromString(extended(path))
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_SEQUENTIAL_SCAN, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	return os.NewFile(uintptr(h), path), nil
}

// finalPath says where a path ends up once every link is followed.
func finalPath(path string) (string, error) {
	name, err := windows.UTF16PtrFromString(extended(path))
	if err != nil {
		return "", err
	}
	h, err := windows.CreateFile(name, windows.FILE_READ_ATTRIBUTES, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(h)
	return finalOf(h)
}

func finalOf(h windows.Handle) (string, error) {
	buf := make([]uint16, windows.MAX_LONG_PATH)
	n, err := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), 0)
	if err != nil {
		return "", err
	}
	if n == 0 || int(n) >= len(buf) {
		return "", errors.New("unknown final path")
	}
	return windows.UTF16ToString(buf[:n]), nil
}

// long undoes the short names of old programs.
func long(path string) string {
	in, err := windows.UTF16PtrFromString(extended(path))
	if err != nil {
		return path
	}
	buf := make([]uint16, windows.MAX_LONG_PATH)
	if n, err := windows.GetLongPathName(in, &buf[0], uint32(len(buf))); err == nil && n > 0 && int(n) < len(buf) {
		if out := windows.UTF16ToString(buf[:n]); !strings.HasPrefix(path, `\\`) {
			return strings.TrimPrefix(out, `\\?\`)
		} else {
			return out
		}
	}
	return path
}

var (
	firstStream = windows.NewLazySystemDLL("kernel32.dll").NewProc("FindFirstStreamW")
	nextStream  = windows.NewLazySystemDLL("kernel32.dll").NewProc("FindNextStreamW")
)

// hidden says that a file or folder carries more than its content and where it
// was downloaded from, or that this cannot be told.
func hidden(path string) bool {
	name, err := windows.UTF16PtrFromString(extended(path))
	if err != nil {
		return true
	}
	var d struct {
		size int64
		name [296]uint16
	}
	h, _, err := firstStream.Call(uintptr(unsafe.Pointer(name)), 0, uintptr(unsafe.Pointer(&d)), 0)
	if windows.Handle(h) == windows.InvalidHandle {
		// A folder has none, and some file systems have none at all.
		return !errors.Is(err, windows.ERROR_HANDLE_EOF) && !errors.Is(err, windows.ERROR_INVALID_PARAMETER) && !errors.Is(err, windows.ERROR_INVALID_FUNCTION) && !errors.Is(err, windows.ERROR_NOT_SUPPORTED)
	}
	defer windows.FindClose(windows.Handle(h))
	for {
		n := windows.UTF16ToString(d.name[:])
		if n != "::$DATA" && !strings.HasPrefix(n, ":Zone.Identifier:") && d.size > 0 {
			return true
		}
		if r, _, err := nextStream.Call(h, uintptr(unsafe.Pointer(&d))); r == 0 {
			return !errors.Is(err, windows.ERROR_HANDLE_EOF)
		}
	}
}
