package scan

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/zixin947/ajk/internal/testenv"
)

func TestBulkMatchesPlain(t *testing.T) {
	root := testenv.Home(t)
	rng := rand.New(rand.NewPCG(99, 123))
	for i := range 150 {
		dir := filepath.Join(root, fmt.Sprint(rng.IntN(9)), fmt.Sprint(rng.IntN(4)))
		mkdir(t, dir)
		write(t, filepath.Join(dir, fmt.Sprintf("日文한글🌊\n %d", i)), strings.Repeat("a", rng.IntN(10240)))
	}
	mkdir(t, filepath.Join(root, "empty"))
	f := filepath.Join(root, strings.Repeat("b", 255))
	write(t, f, "x")
	if e := os.Link(f, filepath.Join(root, "hard")); e != nil {
		t.Fatal(e)
	}
	if e := os.Symlink(root, filepath.Join(root, "loop")); e != nil {
		t.Fatal(e)
	}
	measureWith := func(fn func(string) ([]os.DirEntry, error)) Result {
		old := readFolder
		defer func() { readFolder = old }()
		readFolder = fn
		r := Result{Items: []Item{{Path: root, Kind: Build}}}
		measure(&r, func(int) {})
		return r
	}
	plain := measureWith(os.ReadDir)
	fast := measureWith(fastRead)
	// The plain walk has no private allocation information.
	fast.Items[0].Size.Freeable = nil
	if !reflect.DeepEqual(plain, fast) {
		t.Fatal(plain, fast)
	}
	if _, err := bulkRead(root); err != nil {
		t.Fatal(err)
	}
}

// The package checks use both clocks and the write bits in both walks.
func TestBulkClocks(t *testing.T) {
	root := testenv.Home(t)
	write(t, filepath.Join(root, "file"), "data")
	mkdir(t, filepath.Join(root, "dir"))
	old := time.Now().Add(-90 * 24 * time.Hour)
	if e := os.Chtimes(filepath.Join(root, "file"), old, old); e != nil {
		t.Fatal(e)
	}
	entries, e := bulkRead(root)
	if e != nil || len(entries) != 2 {
		t.Fatal(entries, e)
	}
	for _, d := range entries {
		var want syscall.Stat_t
		if e := syscall.Lstat(filepath.Join(root, d.Name()), &want); e != nil {
			t.Fatal(e)
		}
		got := d.(*metadata).stat
		if got.Ctimespec != want.Ctimespec || got.Birthtimespec != want.Birthtimespec || got.Mtimespec != want.Mtimespec || d.(*metadata).Mode().Perm() != os.FileMode(want.Mode).Perm() || got.Ino != want.Ino || got.Flags != want.Flags {
			t.Fatalf("%s: got %+v want %+v", d.Name(), got, want)
		}
	}
}

func TestBulkLarge(t *testing.T) {
	root := testenv.Home(t)
	for i := range 20000 {
		write(t, filepath.Join(root, fmt.Sprint(i)), "")
	}
	entries, e := fastRead(root)
	if e != nil || len(entries) != 20000 {
		t.Fatal(e, len(entries))
	}
}

func TestBulkFallback(t *testing.T) {
	root := testenv.Home(t)
	if _, err := readChecked(root, func() { write(t, filepath.Join(root, "added"), "data") }); err == nil {
		t.Fatal("accepted changed directory")
	}
	// A FIFO is unsupported, so every entry must be returned via ReadDir.
	if err := syscall.Mkfifo(filepath.Join(root, "fifo"), 0600); err != nil {
		t.Fatal(err)
	}
	if entries, err := fastRead(root); err != nil || len(entries) != 2 {
		t.Fatal(entries, err)
	}
	if os.Geteuid() != 0 {
		if err := os.Chmod(root, 0); err != nil {
			t.Fatal(err)
		}
		defer os.Chmod(root, 0700)
		if _, err := fastRead(root); err == nil {
			t.Fatal("permission error lost")
		}
	}
}
func TestBulkBadRecords(t *testing.T) {
	if directoryStatus(syscall.Stat_t{Mode: syscall.S_IFDIR, Flags: 0x40000000}) == nil {
		t.Fatal("would list iCloud placeholder")
	}
	b := make([]byte, 132)
	put := func(offset int, n uint32) { binary.LittleEndian.PutUint32(b[offset:], n) }
	put(4, commonMask)
	put(12, dirMask)
	put(28, 100)
	put(32, 2)
	put(40, 2)
	b[128] = 'a'
	if _, e := decodeEntry(b); e != nil {
		t.Fatal(e)
	}
	for _, pair := range [][2]uint32{{108, 1}, {24, 13}, {28, 0xffffffff}, {32, 1024}, {4, 0}} {
		i := pair[0]
		old := binary.LittleEndian.Uint32(b[i:])
		put(int(i), pair[1])
		if _, e := decodeEntry(b); e == nil {
			t.Fatal(pair)
		}
		put(int(i), old)
	}
	for i := range 130 {
		if _, e := decodeEntry(b[:i]); e == nil {
			t.Fatal(i)
		}
	}
}

func TestBulkPrivateSize(t *testing.T) {
	for _, n := range []int{1024, 32768, 2 << 20} {
		root := testenv.Home(t)
		src := filepath.Join(root, "src")
		dst := filepath.Join(root, "dst")
		write(t, src, strings.Repeat("x", n))
		estimate := func(name string) int64 {
			entries, e := bulkRead(root)
			if e != nil {
				t.Fatal(e)
			}
			for _, v := range entries {
				if v.Name() == name {
					m := v.(*metadata)
					if m.private < 0 {
						return m.Size()
					}
					return m.private
				}
			}
			t.Fatal(name)
			return -1
		}
		if v := estimate("src"); v != int64(n) {
			t.Fatalf("plain %d got %d", n, v)
		}
		if e := unix.Clonefile(src, dst, 0); e != nil {
			if e == unix.ENOTSUP {
				t.Skip(e)
			}
			t.Fatal(e)
		}
		if v := estimate("dst"); v != 0 {
			t.Fatalf("clone %d got %d", n, v)
		}
		if n < 32768 {
			continue
		}
		f, e := os.OpenFile(dst, os.O_WRONLY, 0)
		if e != nil {
			t.Fatal(e)
		}
		_, e = f.WriteAt([]byte("changed"), 0)
		f.Close()
		if e != nil {
			t.Fatal(e)
		}
		if v := estimate("dst"); v <= 0 || v >= int64(n) {
			t.Fatalf("partial %d got %d", n, v)
		}
		if e := os.Remove(src); e != nil {
			t.Fatal(e)
		}
		if v := estimate("dst"); v != int64(n) {
			t.Fatalf("alone %d got %d", n, v)
		}
	}
}
