package scan

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/zixin947/ajk/internal/safety/check"
	"github.com/zixin947/ajk/internal/testenv"
	"golang.org/x/sys/unix"
)

func TestTrashVolumeLookup(t *testing.T) {
	h := testenv.Home(t)
	dir := filepath.Join(h, "folder")
	mkdir(t, dir)
	parent, e := check.Capture(h)
	if e != nil {
		t.Fatal(e)
	}
	fp, e := check.Capture(dir)
	if e != nil {
		t.Fatal(e)
	}
	r := trashReceipt{Dest: dir, Parent: parent, Folder: fp}
	if r.folderGone(os.Lstat) {
		t.Fatal("live directory")
	}
	for _, err := range []error{syscall.EACCES, syscall.EIO, syscall.ENOTDIR, syscall.ENODEV} {
		calls := 0
		if r.folderGone(func(path string) (os.FileInfo, error) {
			calls++
			if calls == 1 {
				return os.Lstat(path)
			}
			return nil, &os.PathError{Op: "lstat", Path: path, Err: err}
		}) || calls != 2 {
			t.Fatal(err, calls)
		}
	}
	if r.folderGone(func(string) (os.FileInfo, error) { return nil, syscall.ENOENT }) {
		t.Fatal("volume unavailable")
	}
	other := filepath.Join(h, "copy")
	if err := unix.Clonefile(dir, other, unix.CLONE_NOFOLLOW); err != nil {
		t.Fatal(err)
	}
	l := TreeLock{Meta: filepath.Join(h, "registration")}
	if l.RememberTrash(other, fp) == nil {
		t.Fatal("recorded a different directory")
	}
	if _, e := os.Stat(receiptPath(l.Meta)); !os.IsNotExist(e) {
		t.Fatal("unexpected receipt")
	}
	if e := os.Remove(dir); e != nil {
		t.Fatal(e)
	}
	if !r.folderGone(os.Lstat) {
		t.Fatal("removed directory")
	}
	r.Folder.Device++
	if r.folderGone(os.Lstat) {
		t.Fatal("changed device")
	}
}

func TestFinderMetadataContent(t *testing.T) {
	h := testenv.Home(t)
	for _, tc := range []struct {
		name, data string
		want       bool
	}{
		{".localized", "", true}, {".localized", "x", false}, {".DS_Store", "", false}, {".DS_Store", "\x00\x00\x00\x01Bud", false}, {".DS_Store", "\x00\x00\x00\x02Bud1", false}, {".DS_Store", "\x00\x00\x00\x01Bud1", true}, {"desktop.ini", "", false}, {"Thumbs.db", "", false},
	} {
		write(t, filepath.Join(h, tc.name), tc.data)
		if finderMetadata(h, tc.name) != tc.want {
			t.Error(tc.name, len(tc.data))
		}
	}
	dir := filepath.Join(h, "sub")
	mkdir(t, dir)
	if err := os.Symlink(filepath.Join(h, ".DS_Store"), filepath.Join(dir, ".DS_Store")); err != nil {
		t.Fatal(err)
	}
	if finderMetadata(dir, ".DS_Store") {
		t.Fatal("symbolic link")
	}
}
