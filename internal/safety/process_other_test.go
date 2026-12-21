//go:build !linux

package safety

import "testing"

func isolateProcesses(*testing.T, ...int) {}
