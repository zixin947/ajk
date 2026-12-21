//go:build darwin || linux

package check

import (
	"os"
	"syscall"
)

func identity(_ string, info os.FileInfo) (uint64, uint64, error) {
	st := info.Sys().(*syscall.Stat_t)
	return uint64(st.Dev), uint64(st.Ino), nil
}
