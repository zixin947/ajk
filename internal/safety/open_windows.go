package safety

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/zixin947/ajk/internal/safety/check"
)

// openPaths lists where programs run from and the folders they work in, as a
// server does that lies elsewhere. Those of the system and of other users cannot
// be asked, and are no reason to stop: files that are open elsewhere make the
// rename fail, and inUse looks at the rest right before it.
func openPaths(ctx context.Context) (map[string]bool, int, error) {
	ids := make([]uint32, 1024)
	for {
		var size uint32
		if err := windows.EnumProcesses(ids, &size); err != nil {
			return nil, 0, err
		}
		if n := int(size) / 4; n < len(ids) {
			ids = ids[:n]
			break
		}
		ids = make([]uint32, 2*len(ids))
	}
	paths, own, seen := map[string]bool{}, map[string]bool{}, map[string]bool{}
	defer includeSelf(paths, own)
	for _, id := range ids {
		if ctx.Err() != nil {
			return nil, 0, ctx.Err()
		}
		self := id == uint32(os.Getpid())
		for _, path := range []string{image(id), workingDir(id)} {
			if path == "" || seen[path] && !self {
				continue
			}
			seen[path] = true
			// The scan has every name as the disk spells it.
			if real, err := filepath.EvalSymlinks(path); err == nil {
				path = real
			}
			if self {
				mark(own, path)
			} else {
				mark(paths, path)
			}
		}
	}
	return paths, 0, nil
}

// image is the file a process was started from, or "" if nobody may know.
func image(id uint32) string {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, id)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	name := make([]uint16, windows.MAX_LONG_PATH)
	size := uint32(len(name))
	if windows.QueryFullProcessImageName(h, 0, &name[0], &size) != nil {
		return ""
	}
	return windows.UTF16ToString(name[:size])
}

// workingDir is the folder a process works in, or "" if nobody may know. Windows
// has no call for it, so it is read where the process keeps it.
func workingDir(id uint32) string {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_VM_READ, false, id)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	// Addresses in there mean nothing here, so they are numbers and no pointers.
	var info [6]uintptr // PROCESS_BASIC_INFORMATION
	if windows.NtQueryInformationProcess(h, windows.ProcessBasicInformation, unsafe.Pointer(&info), uint32(unsafe.Sizeof(info)), nil) != nil {
		return ""
	}
	var params uintptr
	if !peek(h, info[1]+unsafe.Offsetof(windows.PEB{}.ProcessParameters), &params, unsafe.Sizeof(params)) {
		return ""
	}
	var name struct { // NTUnicodeString
		length, _ uint16
		buffer    uintptr
	}
	if !peek(h, params+unsafe.Offsetof(windows.RTL_USER_PROCESS_PARAMETERS{}.CurrentDirectory), &name, unsafe.Sizeof(name)) || name.length < 2 {
		return ""
	}
	path := make([]uint16, name.length/2)
	if !peek(h, name.buffer, &path[0], uintptr(len(path))*2) {
		return ""
	}
	return windows.UTF16ToString(path)
}

// peek copies size bytes of another process to where to points.
func peek[T any](h windows.Handle, at uintptr, to *T, size uintptr) bool {
	var n uintptr
	return windows.ReadProcessMemory(h, at, (*byte)(unsafe.Pointer(to)), size, &n) == nil && n == size
}

func init() {
	inUse = func(ctx context.Context, dir string) error {
		file, err := check.Running(ctx, dir)
		if err != nil || file == "" {
			return err
		}
		if rel, err := filepath.Rel(dir, file); err == nil {
			file = rel
		}
		return fmt.Errorf("正被占用 \"%s\"", file)
	}
}
