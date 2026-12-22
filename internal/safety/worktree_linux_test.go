package safety

import (
	"context"
	"testing"
)

// CI can have inaccessible same-UID processes. Exercise strict denial separately.
func isolateWorktreeProcesses(t *testing.T) {
	old := readProcess
	t.Cleanup(func() { readProcess = old })
	readProcess = func(context.Context, string, map[string]bool) error { return nil }
}
