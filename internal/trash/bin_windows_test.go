package trash

import (
	"crypto/rand"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/zixin947/ajk/internal/testenv"
)

// The shell deletes a folder for good, and reports success, when one path in it
// is too long. Before the check, this folder was gone and not in the bin.
func TestLongPathStays(t *testing.T) {
	home := testenv.Home(t)
	home, err := filepath.EvalSymlinks(home)
	if err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(home, "f")
	deep := folder
	for longest+1-len(deep) > 100 {
		deep = filepath.Join(deep, strings.Repeat("a", 60))
	}
	if err := os.MkdirAll(deep, 0700); err != nil {
		t.Fatal(err)
	}
	fitting := filepath.Join(deep, strings.Repeat("b", longest-len(deep)-1))
	if err := os.WriteFile(fitting, []byte("abc"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := fits(folder); err != nil {
		t.Fatal("a path that fits:", err)
	}
	if err := os.WriteFile(fitting+"b", []byte("abc"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Move(folder); err == nil {
		t.Fatal("moved")
	}
	if b, err := os.ReadFile(fitting + "b"); err != nil || string(b) != "abc" {
		t.Fatal("lost", err)
	}
}

// Never is for what the user cannot change. A bin that is full or turned off is
// something else, and so is a file that is gone.
func TestNever(t *testing.T) {
	home, err := filepath.EvalSymlinks(testenv.Home(t))
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(home, "a.txt")
	if err := os.WriteFile(file, []byte("abc"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		path string
		want bool
	}{
		{file, false},
		{filepath.Join(home, "gone.txt"), false},
		{filepath.Join(home, strings.Repeat("b", longest)), true},
		{`\\server\share\a.txt`, true},
		{`\\?\` + file, true},
	} {
		if got := Never(c.path); got != c.want {
			t.Errorf("%s: %v", c.path, got)
		}
	}
}

func TestRecordOfBin(t *testing.T) {
	now := time.Now()
	record := func(version uint64, at time.Time, path string) []byte {
		b := binary.LittleEndian.AppendUint64(nil, version)
		b = binary.LittleEndian.AppendUint64(b, 3)
		b = binary.LittleEndian.AppendUint64(b, uint64(at.UnixNano()/100+116444736000000000))
		if version == 2 {
			b = binary.LittleEndian.AppendUint32(b, uint32(len(path)+1))
		}
		for _, r := range path + "\x00" {
			b = binary.LittleEndian.AppendUint16(b, uint16(r))
		}
		return b
	}
	for _, test := range []struct {
		name string
		b    []byte
		want match
	}{
		{"Windows 10", record(2, now, `D:\p\Copy`), same},
		{"Windows 7", record(1, now, `D:\p\copy`), same},
		{"another thing", record(2, now, `D:\p\copy2`), other},
		{"another place", record(2, now, `D:\ajk-test-none\copy`), maybe},
		{"long ago", record(2, now.Add(-time.Hour), `D:\p\copy`), maybe},
		{"cut off", record(2, now, `D:\p\copy`)[:20], maybe},
		{"cut off in the name", record(2, now, `D:\p\copy`)[:40], maybe},
		{"a later Windows", record(3, now, `D:\p\copy`), maybe},
	} {
		if got := records(test.b, `D:\p\copy`, now); got != test.want {
			t.Error(test.name, got)
		}
	}
}

// huge makes a file that is larger than its drive, and takes up no room. The
// shell deletes such a file for good and reports success. IFileOperation does
// so too, even with FOFX_RECYCLEONDELETE and a sink that refuses.
func huge(t *testing.T, path string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	const setSparse = 0x900c4
	var n uint32
	if err := windows.DeviceIoControl(windows.Handle(f.Fd()), setSparse, nil, 0, nil, 0, &n, nil); err != nil {
		t.Skip("no sparse files here:", err)
	}
	drive, err := windows.UTF16PtrFromString(mount(path))
	if err != nil {
		t.Fatal(err)
	}
	var free, total, unused uint64
	if err := windows.GetDiskFreeSpaceEx(drive, &free, &total, &unused); err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(int64(total) + 1<<30); err != nil {
		t.Skip("no file of that size here:", err)
	}
}

// A drive that was just formatted has no settings until something small was
// deleted there. Before the check, what was too large was gone for good. Only
// the answer is looked at: a mistake here must not reach the real recycle bin.
func TestTooLarge(t *testing.T) {
	home, err := filepath.EvalSymlinks(testenv.Home(t))
	if err != nil {
		t.Fatal(err)
	}
	small := filepath.Join(home, "small.txt")
	if err := os.WriteFile(small, []byte("abc"), 0600); err != nil {
		t.Fatal(err)
	}
	drive, err := windows.UTF16PtrFromString(mount(small))
	if err != nil {
		t.Fatal(err)
	}
	// What lies in the bin of this computer counts as well.
	var now struct {
		length      uint32
		size, items int64
	}
	now.length = uint32(unsafe.Sizeof(now))
	queryBin.Call(uintptr(unsafe.Pointer(drive)), uintptr(unsafe.Pointer(&now)))
	room := uint32(now.size>>20) + 5
	old := volumes
	t.Cleanup(func() { volumes = old })
	for _, c := range []struct {
		name  string
		set   func(k registry.Key) error // nil leaves the drive without settings
		small bool
		why   string
	}{
		{"as the drive is set", nil, true, "容量"},
		{"nothing set", nil, true, "容量"},
		{"no capacity set", func(k registry.Key) error { return k.SetDWordValue("NukeOnDelete", 0) }, true, "容量"},
		{"a capacity", func(k registry.Key) error { return k.SetDWordValue("MaxCapacity", room) }, true, "容量"},
		{"a capacity nobody can read", func(k registry.Key) error { return k.SetStringValue("MaxCapacity", "5") }, false, errUnread.Error()},
		{"turned off", func(k registry.Key) error { return k.SetDWordValue("NukeOnDelete", 1) }, false, "停用"},
		{"nobody can read whether it is off", func(k registry.Key) error { return k.SetStringValue("NukeOnDelete", "0") }, false, errUnread.Error()},
	} {
		t.Run(c.name, func(t *testing.T) {
			volumes = old
			if c.name != "as the drive is set" {
				volumes = `Software\ajk-test-` + rand.Text() + `\`
			}
			if c.set != nil {
				path, err := settings(drive)
				if err != nil {
					t.Fatal(err)
				}
				k, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.SET_VALUE)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() {
					registry.DeleteKey(registry.CURRENT_USER, path)
					registry.DeleteKey(registry.CURRENT_USER, strings.TrimSuffix(filepath.Dir(path), `\`))
				})
				err = c.set(k)
				k.Close()
				if err != nil {
					t.Fatal(err)
				}
			}
			if err := fits(small); (err == nil) != c.small {
				t.Error("small:", err)
			}
			large := filepath.Join(home, "large.bin")
			huge(t, large)
			if err := fits(large); err == nil || !strings.Contains(err.Error(), c.why) {
				t.Error("large:", err)
			}
		})
	}
}

// Only what is not there is missing. Windows lets nobody read SAM.
func TestNumber(t *testing.T) {
	for _, c := range []struct {
		root       registry.Key
		path, name string
		want       uint64
		err        error
	}{
		{registry.CURRENT_USER, `Software\ajk-test-none\deeper`, "MaxCapacity", 7, nil},
		{registry.CURRENT_USER, `Software`, "ajk-test-none", 7, nil},
		{registry.LOCAL_MACHINE, `SAM\SAM`, "MaxCapacity", 0, errUnread},
	} {
		if got, err := number(c.root, c.path, c.name, 7); got != c.want || err != c.err {
			t.Errorf("%s %s: %d, %v", c.path, c.name, got, err)
		}
	}
}

// What Windows set by itself for drives of these sizes, in megabytes.
func TestUsual(t *testing.T) {
	for total, want := range map[uint64]uint64{511: 51, 1023: 102, 20479: 2047, 40960: 4096, 102399: 7167, 316937: 17894, 327681: 18432, 395265: 21811} {
		if got := usual(total<<20 + 1<<19); got != want {
			t.Errorf("%d MB: %d, want %d", total, got, want)
		}
	}
}
