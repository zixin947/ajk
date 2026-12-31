package trash

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/zixin947/ajk/internal/testenv"
)

func TestFinishInterruptedRestore(t *testing.T) {
	for _, link := range []bool{false, true} {
		t.Run(map[bool]string{false: "direct", true: "linked"}[link], func(t *testing.T) {
			checkInterrupted(t, link)
		})
	}
}

func checkInterrupted(t *testing.T, link bool) {
	h, e := filepath.EvalSymlinks(testenv.Home(t))
	if e != nil {
		t.Fatal(e)
	}
	if link {
		data := filepath.Join(h, "actual")
		alias := filepath.Join(h, "alias")
		if err := os.Mkdir(data, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(data, alias); err != nil {
			t.Fatal(err)
		}
		t.Setenv("XDG_DATA_HOME", alias)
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
	if e = os.Rename(info, info+".saved"); e != nil {
		t.Fatal(e)
	}
	if e = os.Symlink(info+".saved", info); e != nil {
		t.Fatal(e)
	}
	if FinishRestore(src, dst) == nil {
		t.Fatal("accepted metadata symlink")
	}
	if e = os.Remove(info); e != nil {
		t.Fatal(e)
	}
	if e = os.Rename(info+".saved", info); e != nil {
		t.Fatal(e)
	}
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

func TestFinishAfterDataDirectoryRemoved(t *testing.T) {
	h, err := filepath.EvalSymlinks(testenv.Home(t))
	if err != nil {
		t.Fatal(err)
	}
	data := filepath.Join(h, "isolated-data")
	t.Setenv("XDG_DATA_HOME", data)
	dst := filepath.Join(h, "folder")
	if err = os.Mkdir(dst, 0700); err != nil {
		t.Fatal(err)
	}
	src, err := Move(dst)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Rename(src, dst); err != nil {
		t.Fatal(err)
	}
	if err = os.RemoveAll(data); err != nil {
		t.Fatal(err)
	}
	if err = FinishRestore(src, dst); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Lstat(data); !os.IsNotExist(err) {
		t.Fatal("recreated data directory")
	}
}
