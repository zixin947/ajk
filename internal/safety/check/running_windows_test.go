package check

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// Where nobody can say whether a file is in use, it is not taken for free.
func TestNotKnown(t *testing.T) {
	if yes, err := used(windows.InvalidHandle); yes || err == nil {
		t.Fatal(yes, err)
	}
	dir := t.TempDir()
	path, err := first(t.Context(), dir, func(string, bool) (bool, error) { return used(windows.InvalidHandle) })
	if path != "" || err == nil || !strings.Contains(err.Error(), filepath.Base(dir)) {
		t.Fatal(path, err)
	}
	ctx, stop := context.WithCancel(t.Context())
	stop()
	if path, err := Running(ctx, dir); path != "" || err == nil {
		t.Fatal(path, err)
	}
}
