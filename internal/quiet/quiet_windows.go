// Package quiet keeps the programs AJK runs from opening windows.
package quiet

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// Run is called before a command starts. The desktop app has no console, so
// Windows would open one for every git it runs.
func Run(cmd *exec.Cmd) *exec.Cmd {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CreationFlags |= windows.CREATE_NO_WINDOW
	return cmd
}
