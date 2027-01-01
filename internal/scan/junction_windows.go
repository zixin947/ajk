package scan

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

func init() { platformReal = throughJunctions }

// ResolvePath resolves a Windows process path the same way as a scan root.
func ResolvePath(path string) (string, error) { return throughJunctions(path) }

// PathUsesJunction reports whether a process path traverses a junction.
func PathUsesJunction(path string) bool { return hasJunction(path) }

// throughJunctions is filepath.EvalSymlinks, which stops at a junction, for
// paths that lead through one. Any other path keeps the answer it had, so that
// mapped and substituted drives keep their letter.
func throughJunctions(path string) (string, error) {
	real, err := filepath.EvalSymlinks(path)
	if err == nil && !hasJunction(real) {
		return real, nil
	}
	final, e := finalPath(path)
	if e != nil {
		if err == nil {
			err = e
		}
		// Not wrapped: callers ask os.IsNotExist, which does not unwrap.
		return "", err
	}
	final = strings.TrimPrefix(final, `\\?\`)
	if len(filepath.VolumeName(final)) != 2 {
		return "", errors.New("folder has no drive letter: " + path)
	}
	return final, nil
}

func hasJunction(path string) bool {
	for ; filepath.Dir(path) != path; path = filepath.Dir(path) {
		// A cloud folder is irregular as well, but still a folder.
		if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeIrregular != 0 && !info.IsDir() {
			return true
		}
	}
	return false
}

// finalPath asks the system where path ends up, in the \\?\ form.
func finalPath(path string) (string, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", err
	}
	h, err := windows.CreateFile(name, windows.FILE_READ_ATTRIBUTES, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, windows.MAX_LONG_PATH)
	n, err := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), 0)
	if err != nil {
		return "", err
	}
	if n == 0 || int(n) >= len(buf) {
		return "", errors.New("unknown final path: " + path)
	}
	return windows.UTF16ToString(buf[:n]), nil
}
