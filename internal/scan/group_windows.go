//go:build windows

package scan

import (
	"os/exec"
	"syscall"
)

func detachGit(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
}
