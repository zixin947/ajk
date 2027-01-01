package trash

import (
	"encoding/binary"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// ErrDestroyed says that the system deleted something for good instead.
var ErrDestroyed = errors.New("系统没有放进回收站，已经直接删除")

// ErrUnsure says that something is gone, and nobody can tell whether the recycle
// bin has it.
var ErrUnsure = errors.New("没能确认放进了回收站，请打开回收站看一看")

// ErrStill says that something is still there, though the system reported success.
var ErrStill = errors.New("没有完全移入回收站")

var (
	errUnread = errors.New("读不出回收站的设置")
	errInside = errors.New("读不出回收站里的内容")
	setting   = number
)

// never is a reason the user cannot do anything about.
type never string

func (n never) Error() string { return string(n) }

// Never says that the recycle bin cannot take what is at a path.
func Never(path string) bool {
	err := reaches(path)
	if err == nil {
		err = fits(path)
	}
	var n never
	return errors.As(err, &n)
}

// longest is how many characters the path of a file may have. With one more
// anywhere below a folder, the shell deletes all of it and reports success.
const longest = 259

// fits refuses what the recycle bin would not keep. The shell deletes such a
// thing for good, without a word.
func fits(path string) error {
	var bytes int64
	err := filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if len(utf16.Encode([]rune(p))) > longest {
			return never("里面有太长的路径，回收站收不下")
		}
		if d.Type().IsRegular() {
			i, err := d.Info()
			if err != nil {
				return err
			}
			bytes += i.Size()
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, key := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		off, err := setting(key, `Software\Microsoft\Windows\CurrentVersion\Policies\Explorer`, "NoRecycleFiles", 0)
		if err != nil {
			return err
		}
		if off != 0 {
			return errors.New("回收站已停用")
		}
	}
	drive, err := windows.UTF16PtrFromString(mount(path))
	if err != nil {
		return err
	}
	most, err := capacity(drive)
	if err != nil {
		return err
	}
	if uint64(bytes)>>20 >= most {
		return errors.New("比这个盘的回收站容量大")
	}
	// A full one drops what was deleted first, which may be wanted back.
	size, ok := query(drive)
	if !ok {
		// Without an answer only an empty one is certain, as on a new drive.
		dir, err := binOf(path)
		if err != nil {
			return err
		}
		if names, err := listed(dir); err != nil || len(names) > 0 {
			return errInside
		}
		size = 0
	}
	if uint64(size+bytes)>>20 >= most {
		return errors.New("回收站快满了，再放会挤掉更早删除的内容，请先清空回收站")
	}
	return nil
}

// volumes is where Windows keeps what is set for the bin of each drive.
var volumes = `Software\Microsoft\Windows\CurrentVersion\Explorer\BitBucket\Volume\`

func settings(drive *uint16) (string, error) {
	var buf [64]uint16
	if err := windows.GetVolumeNameForVolumeMountPoint(drive, &buf[0], uint32(len(buf))); err != nil {
		return "", never("这个位置没有回收站")
	}
	_, id, _ := strings.Cut(strings.TrimSuffix(windows.UTF16ToString(buf[:]), `\`), "Volume")
	return volumes + id, nil
}

// capacity is how many megabytes the bin of a drive takes. The shell deletes
// what is larger for good, so it has to be known before anything is moved.
func capacity(drive *uint16) (uint64, error) {
	path, err := settings(drive)
	if err != nil {
		return 0, err
	}
	off, err := setting(registry.CURRENT_USER, path, "NukeOnDelete", 0)
	if err != nil {
		return 0, err
	}
	if off != 0 {
		return 0, errors.New("这个盘的回收站已停用")
	}
	var free, total, unused uint64
	if err := windows.GetDiskFreeSpaceEx(drive, &free, &total, &unused); err != nil {
		return 0, err
	}
	return setting(registry.CURRENT_USER, path, "MaxCapacity", usual(total))
}

// usual is the capacity Windows gives a drive by itself: a tenth of the first
// 40 GB, and a twentieth of the rest. It is only written down once something was
// deleted there, so a new drive has none yet.
func usual(total uint64) uint64 {
	mb := total >> 20
	first := min(mb, 40<<10)
	return first/10 + (mb-first)/20
}

var queryBin = windows.NewLazySystemDLL("shell32.dll").NewProc("SHQueryRecycleBinW")

// query asks how many bytes lie in the bin of a drive.
var query = func(drive *uint16) (int64, bool) {
	var now struct {
		length      uint32
		size, items int64
	}
	now.length = uint32(unsafe.Sizeof(now))
	code, _, _ := queryBin.Call(uintptr(unsafe.Pointer(drive)), uintptr(unsafe.Pointer(&now)))
	return now.size, code == 0
}

// binOf is the folder where the bin keeps what this user deleted on the drive.
var binOf = func(path string) (string, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "", errInside
	}
	return filepath.Join(mount(path), "$Recycle.Bin", user.User.Sid.String()), nil
}

// mount is where the drive of a path begins. It may stand in a folder.
func mount(path string) string {
	letter := filepath.VolumeName(path) + `\`
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return letter
	}
	buf := make([]uint16, windows.MAX_LONG_PATH)
	if windows.GetVolumePathName(name, &buf[0], uint32(len(buf))) != nil {
		return letter
	}
	return windows.UTF16ToString(buf)
}

// number reads a setting, and is missing if there is none. One that is there but
// cannot be read may say anything, so nobody guesses.
func number(root registry.Key, path, name string, missing uint64) (uint64, error) {
	k, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if err == nil {
		defer k.Close()
		var v uint64
		if v, _, err = k.GetIntegerValue(name); err == nil {
			return v, nil
		}
	}
	if err == registry.ErrNotExist {
		return missing, nil
	}
	return 0, errUnread
}

// listed names what lies in a bin. A drive where nothing was deleted yet has none,
// and so nothing in it.
func listed(dir string) (map[string]bool, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if _, e := os.Lstat(dir); !errors.Is(e, fs.ErrNotExist) {
			return nil, errInside
		}
		// Unless the drive keeps no folder for each user, and all lies in one.
		all, err := os.ReadDir(filepath.Dir(dir))
		if err != nil && !errors.Is(err, fs.ErrNotExist) || slices.ContainsFunc(all, func(e fs.DirEntry) bool { return strings.HasPrefix(e.Name(), "$I") }) {
			return nil, errInside
		}
	}
	names := map[string]bool{}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "$") {
			names[e.Name()] = true
		}
	}
	return names, nil
}

// fate says what became of something that is gone: nil if the bin has it,
// ErrDestroyed if nothing new in there could be it, and ErrUnsure otherwise.
func fate(dir, path string, before map[string]bool, since time.Time, was fs.FileInfo) error {
	now, err := listed(dir)
	if err != nil {
		return ErrUnsure
	}
	out := ErrDestroyed
	for name := range now {
		if before[name] {
			continue
		}
		// $I holds the record of what lies beside it as $R.
		id, isRecord := strings.CutPrefix(name, "$I")
		if !isRecord {
			if !now["$I"+strings.TrimPrefix(name, "$R")] {
				out = ErrUnsure
			}
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			out = ErrUnsure
			continue
		}
		switch records(b, path, since) {
		case same:
			if now["$R"+id] {
				info, err := os.Lstat(filepath.Join(dir, "$R"+id))
				if err == nil && os.SameFile(was, info) {
					return nil
				}
			}
			out = ErrUnsure
		case maybe:
			out = ErrUnsure
		}
	}
	return out
}

type match int

const (
	other match = iota
	maybe
	same
)

// records says whether what the bin noted is about one thing.
func records(b []byte, path string, since time.Time) match {
	if len(b) < 28 {
		return maybe
	}
	name := b[24:]
	switch binary.LittleEndian.Uint64(b) {
	case 1:
	case 2:
		name = b[28:] // its length comes first
	default:
		return maybe
	}
	u := make([]uint16, len(name)/2)
	for i := range u {
		u[i] = binary.LittleEndian.Uint16(name[2*i:])
	}
	end := slices.Index(u, 0)
	if end <= 0 {
		return maybe // cut off
	}
	was := windows.UTF16ToString(u[:end])
	if !strings.EqualFold(filepath.Base(was), filepath.Base(path)) {
		return other
	}
	at := windows.Filetime{LowDateTime: binary.LittleEndian.Uint32(b[16:]), HighDateTime: binary.LittleEndian.Uint32(b[20:])}
	if time.Unix(0, at.Nanoseconds()).Before(since.Add(-2 * time.Second)) {
		return maybe
	}
	if strings.EqualFold(was, path) {
		return same
	}
	// The same place may be spelled another way there.
	a, err := os.Stat(filepath.Dir(was))
	if err != nil {
		return maybe
	}
	if b, err := os.Stat(filepath.Dir(path)); err != nil || !os.SameFile(a, b) {
		return maybe
	}
	return same
}
