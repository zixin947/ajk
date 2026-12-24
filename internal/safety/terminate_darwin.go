//go:build !desktop || !cgo

package safety

import "golang.org/x/sys/unix"

func terminateApp(pid int) bool { return unix.Kill(pid, unix.SIGTERM) == nil }

func appName(string) string { return "" }
