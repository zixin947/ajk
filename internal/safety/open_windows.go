package safety

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/zixin947/ajk/internal/safety/check"
	"github.com/zixin947/ajk/internal/scan"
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
	for _, id := range ids {
		if ctx.Err() != nil {
			return nil, 0, ctx.Err()
		}
		self := id == uint32(os.Getpid())
		dir, err := workingDir(id)
		if err != nil {
			includeSelf(paths, own)
			return paths, 0, err
		}
		// A process image can be system-owned or inaccessible. Keep an
		// unresolved image as a best-effort path hint; a working directory is
		// authoritative activity evidence and must fail closed when unresolved.
		if err := addProcessPath(paths, own, seen, image(id), self, false); err != nil {
			return paths, 0, err
		}
		if err := addProcessPath(paths, own, seen, dir, self, true); err != nil {
			return paths, 0, err
		}
	}
	includeSelf(paths, own)
	return paths, 0, nil
}

func addProcessPath(paths, own, seen map[string]bool, path string, self, required bool) error {
	if path == "" || !self && seen[path] {
		return nil
	}
	if !self {
		seen[path] = true
	}
	// Resolve junctions exactly as the scan does. A process can exit after
	// enumeration and leave an image path behind; a path that has disappeared
	// cannot identify a project that is still in use.
	real, err := scan.ResolvePath(path)
	if err != nil {
		if self {
			return nil
		}
		if _, statErr := os.Stat(path); os.IsNotExist(statErr) {
			return nil
		}
		if required || scan.PathUsesJunction(path) {
			return fmt.Errorf("process path is unknown: %w", err)
		}
		// An unrelated inaccessible process path is not enough to mark every
		// project busy. Its raw spelling still protects any matching candidate.
		mark(paths, path)
		return nil
	}
	path = real
	if self {
		mark(own, path)
	} else {
		mark(paths, path)
	}
	return nil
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
func workingDir(id uint32) (dir string, result error) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_VM_READ, false, id)
	if err != nil {
		return "", nil // system, another user, or a process that has ended
	}
	defer windows.CloseHandle(h)
	defer func() {
		// Process enumeration is a snapshot. A short-lived process can exit
		// before its PEB is read; it cannot still be using the project.
		const stillActive = 259
		var code uint32
		if result != nil && windows.GetExitCodeProcess(h, &code) == nil && code != stillActive {
			dir, result = "", nil
			return
		}
		// A process owned by another account cannot be inspected reliably from
		// this session. Do not let an unrelated service make every project look
		// occupied; same-account processes still fail closed when unreadable.
		if result != nil {
			sameUser, err := processBelongsToCurrentUser(h)
			if err == nil && !sameUser {
				dir, result = "", nil
			}
		}
	}()
	// On 64-bit Windows a WoW64 process has a second, 32-bit PEB. Its
	// CurrentDirectory changes there when the process calls SetCurrentDirectory.
	const processWow64Information = 26
	var peb32 uintptr
	if err := windows.NtQueryInformationProcess(h, processWow64Information, unsafe.Pointer(&peb32), uint32(unsafe.Sizeof(peb32)), nil); err != nil {
		return "", fmt.Errorf("process %d working directory: query WoW64 PEB: %w", id, err)
	}
	if peb32 != 0 {
		return workingDir32(h, peb32, id)
	}
	// Addresses in there mean nothing here, so they are numbers and no pointers.
	var info [6]uintptr // PROCESS_BASIC_INFORMATION
	if err := windows.NtQueryInformationProcess(h, windows.ProcessBasicInformation, unsafe.Pointer(&info), uint32(unsafe.Sizeof(info)), nil); err != nil {
		return "", fmt.Errorf("process %d working directory: query PEB: %w", id, err)
	}
	if info[1] == 0 {
		return "", nil
	}
	var params uintptr
	if err := peek(h, info[1]+unsafe.Offsetof(windows.PEB{}.ProcessParameters), &params, unsafe.Sizeof(params)); err != nil {
		return "", fmt.Errorf("process %d working directory: read process parameters: %w", id, err)
	}
	if params == 0 {
		return "", nil
	}
	var name struct { // NTUnicodeString
		length, _ uint16
		buffer    uintptr
	}
	if err := peek(h, params+unsafe.Offsetof(windows.RTL_USER_PROCESS_PARAMETERS{}.CurrentDirectory), &name, unsafe.Sizeof(name)); err != nil {
		return "", fmt.Errorf("process %d working directory: read current directory: %w", id, err)
	}
	if name.length < 2 {
		return "", nil
	}
	path := make([]uint16, name.length/2)
	if err := peek(h, name.buffer, &path[0], uintptr(len(path))*2); err != nil {
		return "", fmt.Errorf("process %d working directory: read current directory path: %w", id, err)
	}
	return windows.UTF16ToString(path), nil
}

// workingDir32 reads the 32-bit PEB of a WoW64 process from this 64-bit one.
func workingDir32(h windows.Handle, peb uintptr, id uint32) (string, error) {
	var params uint32
	if err := peek(h, peb+0x10, &params, unsafe.Sizeof(params)); err != nil {
		return "", fmt.Errorf("process %d working directory: read 32-bit process parameters: %w", id, err)
	}
	if params == 0 {
		return "", nil
	}
	var name struct {
		length, maximum uint16
		buffer          uint32
	}
	if err := peek(h, uintptr(params)+0x24, &name, unsafe.Sizeof(name)); err != nil {
		return "", fmt.Errorf("process %d working directory: read 32-bit current directory: %w", id, err)
	}
	if name.length < 2 {
		return "", nil
	}
	if name.buffer == 0 {
		return "", fmt.Errorf("process %d working directory is unknown", id)
	}
	path := make([]uint16, name.length/2)
	if err := peek(h, uintptr(name.buffer), &path[0], uintptr(len(path))*2); err != nil {
		return "", fmt.Errorf("process %d working directory: read 32-bit current directory path: %w", id, err)
	}
	return windows.UTF16ToString(path), nil
}

// peek copies size bytes of another process to where to points.
func peek[T any](h windows.Handle, at uintptr, to *T, size uintptr) error {
	var n uintptr
	if err := windows.ReadProcessMemory(h, at, (*byte)(unsafe.Pointer(to)), size, &n); err != nil {
		return err
	}
	if n != size {
		return fmt.Errorf("read %d of %d bytes", n, size)
	}
	return nil
}

func processBelongsToCurrentUser(h windows.Handle) (bool, error) {
	var token windows.Token
	if err := windows.OpenProcessToken(h, windows.TOKEN_QUERY, &token); err != nil {
		return false, err
	}
	defer token.Close()
	user, err := token.GetTokenUser()
	if err != nil {
		return false, err
	}
	current, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return false, err
	}
	return user.User.Sid.Equals(current.User.Sid), nil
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
