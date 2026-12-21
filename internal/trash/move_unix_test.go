//go:build darwin || linux

package trash

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/testenv"
)

func TestRenameAcrossDevices(t *testing.T) {
	home := testenv.Home(t)
	source := filepath.Join(home, "data.txt")
	if err := os.WriteFile(source, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	_, err := moveWithRename(source, func(old, new string) error { return syscall.EXDEV })
	if !errors.Is(err, syscall.EXDEV) {
		t.Fatal(err)
	}
	if b, e := os.ReadFile(source); e != nil || string(b) != "keep" {
		t.Fatal("source changed")
	}
}

func TestUnsafeTrash(t *testing.T) {
	home := testenv.Home(t)
	source := filepath.Join(home, "keep")
	if err := os.WriteFile(source, nil, 0600); err != nil {
		t.Fatal(err)
	}
	dir, err := appdir.HomeTrash()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(home, dir); err != nil {
		t.Fatal(err)
	}
	if _, err := Move(source); err == nil {
		t.Fatal("accepted linked trash")
	}
	if _, err := os.Stat(source); err != nil {
		t.Fatal(err)
	}
}
