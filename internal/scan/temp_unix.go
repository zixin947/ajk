//go:build !windows

package scan

import (
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"syscall"
)

func claudeRoot(h string) string {
	u, e := user.Current()
	if e != nil || h != u.HomeDir {
		return ""
	}
	base := "/tmp"
	if runtime.GOOS == "darwin" {
		base = "/private/tmp"
	}
	return filepath.Join(base, fmt.Sprintf("claude-%d", os.Getuid()))
}
func ownedDir(p string) bool {
	f, e := os.Lstat(p)
	return e == nil && f.IsDir() && currentOwner(f.Sys().(*syscall.Stat_t).Uid)
}
func currentOwner(uid uint32) bool { return uid == uint32(os.Getuid()) }
