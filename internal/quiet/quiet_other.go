//go:build !windows

// Package quiet keeps the programs AJK runs from opening windows.
package quiet

import "os/exec"

// Run changes nothing here.
func Run(cmd *exec.Cmd) *exec.Cmd { return cmd }
