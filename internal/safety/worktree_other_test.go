//go:build !linux

package safety

import "testing"

func isolateWorktreeProcesses(t *testing.T) {}
