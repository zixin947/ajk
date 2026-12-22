//go:build !windows

package scan

import (
	"os"
	"syscall"
)

func linkKey(info os.FileInfo, _ string) (key, uint64, error) {
	stat := info.Sys().(*syscall.Stat_t)
	if stat.Nlink < 2 {
		return key{}, 0, nil
	}
	return key{uint64(stat.Dev), uint64(stat.Ino)}, uint64(stat.Nlink), nil
}
