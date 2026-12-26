package trash

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
		want bool
	}{
		{"Windows 10", record(2, now, `D:\p\Copy`), true},
		{"Windows 7", record(1, now, `D:\p\copy`), true},
		{"another thing", record(2, now, `D:\p\copy2`), false},
		{"long ago", record(2, now.Add(-time.Hour), `D:\p\copy`), false},
		{"cut off", record(2, now, `D:\p\copy`)[:20], false},
	} {
		if got := records(test.b, `D:\p\copy`, now); got != test.want {
			t.Error(test.name, got)
		}
	}
}
