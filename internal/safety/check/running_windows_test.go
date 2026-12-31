package check

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func TestLoadedProbeOnlyIgnoresKnownDisappearance(t *testing.T) {
	old := loadProbe
	t.Cleanup(func() { loadProbe = old })
	unknown := errors.New("unexpected open failure")
	for _, c := range []struct {
		name string
		err  error
		busy bool
		want error
	}{
		{"sharing violation", windows.ERROR_SHARING_VIOLATION, true, nil},
		{"file disappeared", windows.ERROR_FILE_NOT_FOUND, false, nil},
		{"path disappeared", windows.ERROR_PATH_NOT_FOUND, false, nil},
		{"unknown error", unknown, false, unknown},
	} {
		t.Run(c.name, func(t *testing.T) {
			loadProbe = func(string, uint32) error { return c.err }
			busy, err := loaded("unused")
			if busy != c.busy || !errors.Is(err, c.want) {
				t.Fatalf("loaded = %v, %v; want %v, %v", busy, err, c.busy, c.want)
			}
		})
	}
}

func TestInUseFailsClosedWhenDirectoryProbeIsDenied(t *testing.T) {
	old := deleteProbe
	t.Cleanup(func() { deleteProbe = old })
	deleteProbe = func(string, uint32) error { return windows.ERROR_ACCESS_DENIED }

	path, err := InUse(t.Context(), t.TempDir())
	if path != "" || !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		t.Fatal(path, err)
	}
}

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
