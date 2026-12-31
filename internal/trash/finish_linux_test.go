package trash

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/zixin947/ajk/internal/testenv"
)

func TestFinishInterruptedRestore(t *testing.T) {
	h, e := filepath.EvalSymlinks(testenv.Home(t))
	if e != nil {
		t.Fatal(e)
	}
	dst := filepath.Join(h, "folder")
	if e = os.Mkdir(dst, 0700); e != nil {
		t.Fatal(e)
	}
	src, e := Move(dst)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.Rename(src, dst); e != nil {
		t.Fatal(e)
	}
	info := filepath.Join(filepath.Dir(filepath.Dir(src)), "info", filepath.Base(src)+".trashinfo")
	if FinishRestore(src, filepath.Join(h, "other")) == nil {
		t.Fatal("wrong target accepted")
	}
	if _, e = os.Stat(info); e != nil {
		t.Fatal(e)
	}
	if e = FinishRestore(src, dst); e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(info); !os.IsNotExist(e) {
		t.Fatal("metadata left behind")
	}
	if e = FinishRestore(src, dst); e != nil {
		t.Fatal(e)
	}
}
