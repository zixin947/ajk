package trash

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/zixin947/ajk/internal/testenv"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// note is what Windows 10 writes down about a thing in the bin.
func note(at time.Time, path string) []byte {
	b := binary.LittleEndian.AppendUint64(nil, 2)
	b = binary.LittleEndian.AppendUint64(b, 3)
	b = binary.LittleEndian.AppendUint64(b, uint64(at.UnixNano()/100+116444736000000000))
	u := windows.StringToUTF16(path)
	b = binary.LittleEndian.AppendUint32(b, uint32(len(u)))
	for _, c := range u {
		b = binary.LittleEndian.AppendUint16(b, c)
	}
	return b
}

// pretend puts a bin and a shell of its own in place of the real ones, so that
// nothing here can reach the recycle bin of this computer.
func pretend(t *testing.T) (file, bin string) {
	t.Helper()
	home, err := filepath.EvalSymlinks(testenv.Home(t))
	must(t, err)
	file, bin = filepath.Join(home, "p", "film.mp4"), filepath.Join(home, "bin")
	must(t, os.MkdirAll(filepath.Dir(file), 0700))
	must(t, os.WriteFile(file, []byte("abc"), 0600))
	oldBin, oldShell, oldQuery, oldSetting := binOf, shell, query, setting
	t.Cleanup(func() { binOf, shell, query, setting = oldBin, oldShell, oldQuery, oldSetting })
	binOf = func(string) (string, error) { return bin, nil }
	query = func(*uint16) (int64, bool) { return 0, true }
	setting = func(_ registry.Key, _ string, _ string, missing uint64) (uint64, error) { return missing, nil }
	shell = func(string) error { t.Fatal("nobody said what the shell does"); return nil }
	return file, bin
}

func TestFate(t *testing.T) {
	refused := errors.New("SHFileOperationW code=32 aborted=0")
	put := func(t *testing.T, bin, id string, b []byte) {
		must(t, os.MkdirAll(bin, 0700))
		must(t, os.WriteFile(filepath.Join(bin, "$I"+id), b, 0600))
	}
	// keep does what the shell does when all goes well.
	keep := func(t *testing.T, file, bin, spelled string) {
		put(t, bin, "AAAAAA.mp4", note(time.Now(), spelled))
		must(t, os.Rename(file, filepath.Join(bin, "$RAAAAAA.mp4")))
	}
	for _, c := range []struct {
		name  string
		fresh bool // the drive has no bin yet
		shell func(t *testing.T, file, bin string) error
		want  error
		stays bool
	}{
		{"in the bin", false, func(t *testing.T, file, bin string) error { keep(t, file, bin, file); return nil }, nil, false},
		{"the first one on a new drive", true, func(t *testing.T, file, bin string) error { keep(t, file, bin, file); return nil }, nil, false},
		{"its place is spelled another way", false, func(t *testing.T, file, bin string) error { keep(t, file, bin, `\\?\`+file); return nil }, nil, false},
		{"another one of that name went as well", false, func(t *testing.T, file, bin string) error {
			put(t, bin, "BBBBBB.mp4", note(time.Now(), filepath.Join(filepath.Dir(bin), "film.mp4")))
			keep(t, file, bin, file)
			return nil
		}, nil, false},
		{"beside a record nobody can read", false, func(t *testing.T, file, bin string) error {
			must(t, os.Mkdir(filepath.Join(bin, "$I000000.mp4"), 0700))
			keep(t, file, bin, file)
			return nil
		}, nil, false},
		{"a new one of that name comes at once", false, func(t *testing.T, file, bin string) error {
			keep(t, file, bin, file)
			return os.WriteFile(file, []byte("next"), 0600)
		}, nil, true},
		{"in the bin, though the shell complains", false, func(t *testing.T, file, bin string) error { keep(t, file, bin, file); return refused }, nil, false},

		{"deleted for good", false, func(t *testing.T, file, bin string) error { return os.Remove(file) }, ErrDestroyed, false},
		{"deleted for good on a new drive", true, func(t *testing.T, file, bin string) error { return os.Remove(file) }, ErrDestroyed, false},
		{"deleted for good, and the shell complains", false, func(t *testing.T, file, bin string) error { must(t, os.Remove(file)); return refused }, ErrDestroyed, false},
		{"deleted for good while something else went", false, func(t *testing.T, file, bin string) error {
			put(t, bin, "BBBBBB.mp4", note(time.Now(), filepath.Join(filepath.Dir(file), "other.mp4")))
			must(t, os.WriteFile(filepath.Join(bin, "$RBBBBBB.mp4"), nil, 0600))
			return os.Remove(file)
		}, ErrDestroyed, false},

		{"only one of that name from elsewhere", false, func(t *testing.T, file, bin string) error {
			put(t, bin, "BBBBBB.mp4", note(time.Now(), filepath.Join(filepath.Dir(bin), "film.mp4")))
			must(t, os.WriteFile(filepath.Join(bin, "$RBBBBBB.mp4"), nil, 0600))
			return os.Remove(file)
		}, ErrUnsure, false},
		{"a replacement with the same path went instead", false, func(t *testing.T, file, bin string) error {
			replacement := filepath.Join(filepath.Dir(file), "replacement.mp4")
			must(t, os.WriteFile(replacement, []byte("different file"), 0600))
			must(t, os.Remove(file))
			must(t, os.Rename(replacement, file))
			put(t, bin, "BBBBBB.mp4", note(time.Now(), file))
			must(t, os.Rename(file, filepath.Join(bin, "$RBBBBBB.mp4")))
			return nil
		}, ErrUnsure, false},
		{"a record nobody can read", false, func(t *testing.T, file, bin string) error {
			must(t, os.Mkdir(filepath.Join(bin, "$IAAAAAA.mp4"), 0700))
			return os.Remove(file)
		}, ErrUnsure, false},
		{"a record that is cut off", false, func(t *testing.T, file, bin string) error {
			b := note(time.Now(), file)
			put(t, bin, "AAAAAA.mp4", b[:len(b)-8])
			return os.Remove(file)
		}, ErrUnsure, false},
		{"a record of another time", false, func(t *testing.T, file, bin string) error {
			put(t, bin, "AAAAAA.mp4", note(time.Now().Add(-time.Hour), file))
			must(t, os.Rename(file, filepath.Join(bin, "$RAAAAAA.mp4")))
			return nil
		}, ErrUnsure, false},
		{"a record, and nothing with it", false, func(t *testing.T, file, bin string) error {
			put(t, bin, "AAAAAA.mp4", note(time.Now(), file))
			return os.Remove(file)
		}, ErrUnsure, false},
		{"something without a record", false, func(t *testing.T, file, bin string) error {
			return os.Rename(file, filepath.Join(bin, "$RAAAAAA.mp4"))
		}, ErrUnsure, false},
		{"nobody can read the bin any more", false, func(t *testing.T, file, bin string) error {
			must(t, os.Remove(filepath.Join(bin, "desktop.ini")))
			must(t, os.Remove(bin))
			must(t, os.WriteFile(bin, nil, 0600))
			return os.Remove(file)
		}, ErrUnsure, false},
		{"the whole place is gone, as with a drive that was pulled out", true, func(t *testing.T, file, bin string) error {
			return os.RemoveAll(filepath.Dir(file))
		}, ErrUnsure, false},
		{"the bin has no folder for each user", true, func(t *testing.T, file, bin string) error {
			keep(t, file, filepath.Dir(bin), file)
			return nil
		}, ErrUnsure, false},

		{"refused", false, func(t *testing.T, file, bin string) error { return refused }, refused, true},
		{"nothing happened", false, func(t *testing.T, file, bin string) error { return nil }, ErrStill, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			file, bin := pretend(t)
			if !c.fresh {
				must(t, os.Mkdir(bin, 0700))
				must(t, os.WriteFile(filepath.Join(bin, "desktop.ini"), nil, 0600))
			}
			shell = func(path string) error {
				if path != file {
					t.Fatal(path)
				}
				return c.shell(t, file, bin)
			}
			dest, err := Move(file)
			if err != c.want || (dest == "recycle-bin") != (c.want == nil) {
				t.Errorf("%q, %v, want %v", dest, err, c.want)
			}
			if _, err := os.Lstat(file); (err == nil) != c.stays {
				t.Error("source:", err)
			}
		})
	}
}

// What cannot be told beforehand stops it, as the bin may drop what is older, and
// nobody could tell afterwards where the thing went.
func TestUnknownBefore(t *testing.T) {
	silent := func(*uint16) (int64, bool) { return 0, false }
	some := func(t *testing.T, bin string) {
		must(t, os.Mkdir(bin, 0700))
		must(t, os.WriteFile(filepath.Join(bin, "$IAAAAAA.mp4"), nil, 0600))
	}
	for _, c := range []struct {
		name  string
		query func(*uint16) (int64, bool)
		bin   func(t *testing.T, bin string)
		goes  bool
	}{
		{"nobody says how much is in it", silent, some, false},
		{"nobody says, and it cannot be read", silent, func(t *testing.T, bin string) { must(t, os.WriteFile(bin, nil, 0600)) }, false},
		{"nobody says, and it is empty", silent, func(t *testing.T, bin string) {
			must(t, os.Mkdir(bin, 0700))
			must(t, os.WriteFile(filepath.Join(bin, "desktop.ini"), nil, 0600))
		}, true},
		{"nobody says, and the drive has none yet", silent, func(*testing.T, string) {}, true},
		{"the records cannot be read", query, func(t *testing.T, bin string) { must(t, os.WriteFile(bin, nil, 0600)) }, false},
		{"full", func(*uint16) (int64, bool) { return 1 << 60, true }, some, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			file, bin := pretend(t)
			c.bin(t, bin)
			if c.name != "the records cannot be read" {
				query = c.query
			}
			asked := false
			shell = func(string) error { asked = true; return errors.New("stop here") }
			_, err := Move(file)
			if asked != c.goes || err == nil {
				t.Errorf("asked the shell: %v, %v", asked, err)
			}
			if !c.goes && !strings.Contains(err.Error(), "回收站") {
				t.Error(err)
			}
			if Never(file) {
				t.Error("taken for something that never works")
			}
			if b, err := os.ReadFile(file); err != nil || string(b) != "abc" {
				t.Error("lost", err)
			}
		})
	}
}
