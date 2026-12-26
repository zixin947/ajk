package trash

import (
	"encoding/binary"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// ErrDestroyed says that the system deleted something for good instead.
var ErrDestroyed = errors.New("系统没有放进回收站，已经直接删除")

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
		if number(key, `Software\Microsoft\Windows\CurrentVersion\Policies\Explorer`, "NoRecycleFiles", 0) != 0 {
			return errors.New("回收站已停用")
		}
	}
	drive, err := windows.UTF16PtrFromString(mount(path))
	if err != nil {
		return err
	}
	var buf [64]uint16
	if err := windows.GetVolumeNameForVolumeMountPoint(drive, &buf[0], uint32(len(buf))); err != nil {
		return never("这个位置没有回收站")
	}
	_, id, _ := strings.Cut(strings.TrimSuffix(windows.UTF16ToString(buf[:]), `\`), "Volume")
	settings := `Software\Microsoft\Windows\CurrentVersion\Explorer\BitBucket\Volume\` + id
	if number(registry.CURRENT_USER, settings, "NukeOnDelete", 0) != 0 {
		return errors.New("这个盘的回收站已停用")
	}
	// In megabytes. A drive nobody set is as Windows made it.
	most := number(registry.CURRENT_USER, settings, "MaxCapacity", 1<<40)
	if uint64(bytes)>>20 >= most {
		return errors.New("比这个盘的回收站容量大")
	}
	// A full one drops what was deleted first, which may be wanted back.
	var now struct {
		length      uint32
		size, items int64
	}
	now.length = uint32(unsafe.Sizeof(now))
	if code, _, _ := queryBin.Call(uintptr(unsafe.Pointer(drive)), uintptr(unsafe.Pointer(&now))); code == 0 && uint64(now.size+bytes)>>20 >= most {
		return errors.New("回收站快满了，再放会挤掉更早删除的内容，请先清空回收站")
	}
	return nil
}

var queryBin = windows.NewLazySystemDLL("shell32.dll").NewProc("SHQueryRecycleBinW")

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

func number(root registry.Key, path, name string, missing uint64) uint64 {
	k, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if err != nil {
		return missing
	}
	defer k.Close()
	if v, _, err := k.GetIntegerValue(name); err == nil {
		return v
	}
	return missing
}

// noted are the records in the bin of the drive, or nil if it cannot be read.
func noted(path string) (dir string, names map[string]bool) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "", nil
	}
	dir = filepath.Join(mount(path), "$Recycle.Bin", user.User.Sid.String())
	entries, err := os.ReadDir(dir)
	if err != nil {
		return dir, nil
	}
	names = map[string]bool{}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "$I") {
			names[e.Name()] = true
		}
	}
	return dir, names
}

// destroyed says that the bin has no new record of a thing moved there. Where
// it cannot be read, nothing is claimed.
func destroyed(path string, before map[string]bool, since time.Time) bool {
	dir, now := noted(path)
	if now == nil {
		return false
	}
	for name := range now {
		if before[name] {
			continue
		}
		if b, err := os.ReadFile(filepath.Join(dir, name)); err != nil || records(b, path, since) {
			return false
		}
	}
	return true
}

// records reads what the bin noted about one thing. Its place may be spelled
// another way there, so the name and the time have to do.
func records(b []byte, path string, since time.Time) bool {
	if len(b) < 28 {
		return false
	}
	at := windows.Filetime{LowDateTime: binary.LittleEndian.Uint32(b[16:]), HighDateTime: binary.LittleEndian.Uint32(b[20:])}
	if time.Unix(0, at.Nanoseconds()).Before(since.Add(-2 * time.Second)) {
		return false
	}
	name := b[24:]
	if binary.LittleEndian.Uint64(b) == 2 {
		name = b[28:] // its length comes first
	}
	u := make([]uint16, len(name)/2)
	for i := range u {
		u[i] = binary.LittleEndian.Uint16(name[2*i:])
	}
	return strings.EqualFold(filepath.Base(windows.UTF16ToString(u)), filepath.Base(path))
}
