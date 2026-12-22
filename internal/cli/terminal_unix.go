//go:build linux || darwin

package cli

import (
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

func isTerminal(f *os.File) bool {
	var term syscall.Termios
	_, _, err := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), terminalRequest, uintptr(unsafe.Pointer(&term)))
	runtime.KeepAlive(f)
	return err == 0
}
