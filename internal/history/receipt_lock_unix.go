//go:build !windows

package history

import (
	"golang.org/x/sys/unix"
	"os"
)

func lockReceiptFile(f *os.File) error { return unix.Flock(int(f.Fd()), unix.LOCK_EX) }
