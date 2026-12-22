package scan

import (
	"io/fs"
	"os"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// fileStat is FILE_STAT_INFORMATION from ntifs.h.
type fileStat struct {
	fileID                                 uint64
	created, accessed, written, changed    int64
	allocated, size                        int64
	attributes, reparseTag, links, granted uint32
}

const fileStatInformation = 68

// Present since Windows 10 1709. Older systems and file systems without
// support fall back to opening the file.
var queryByName = windows.NewLazySystemDLL("ntdll.dll").NewProc("NtQueryInformationByName")

// linkedFile is a listed file whose links are already known.
type linkedFile struct {
	os.FileInfo
	volume, id, links uint64
}

func (f *linkedFile) Type() fs.FileMode          { return f.Mode().Type() }
func (f *linkedFile) Info() (fs.FileInfo, error) { return f, nil }

func init() { readFolder = readLinks }

// readLinks lists a folder and asks for the links of its files by name, through
// the one handle of the folder. Opening every file dominates a scan. Whatever
// has no sure answer stays a plain entry, which linkKey opens.
func readLinks(dir string) ([]os.DirEntry, error) {
	f, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	entries, err := f.ReadDir(-1)
	folder := syscall.Handle(f.Fd())
	var data syscall.ByHandleFileInformation
	if queryByName.Find() != nil || syscall.GetFileInformationByHandle(folder, &data) != nil {
		return entries, err
	}
	for i, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		info, e := e.Info()
		if e != nil {
			continue
		}
		if stat, ok := statByName(windows.Handle(folder), info.Name()); ok {
			entries[i] = &linkedFile{info, uint64(data.VolumeSerialNumber), stat.fileID, uint64(stat.links)}
		}
	}
	return entries, err
}

func statByName(folder windows.Handle, file string) (fileStat, bool) {
	var stat fileStat
	name, err := windows.NewNTUnicodeString(file)
	if err != nil {
		return stat, false
	}
	object := windows.OBJECT_ATTRIBUTES{RootDirectory: folder, ObjectName: name, Attributes: windows.OBJ_CASE_INSENSITIVE}
	object.Length = uint32(unsafe.Sizeof(object))
	var status windows.IO_STATUS_BLOCK
	code, _, _ := queryByName.Call(uintptr(unsafe.Pointer(&object)), uintptr(unsafe.Pointer(&status)), uintptr(unsafe.Pointer(&stat)), unsafe.Sizeof(stat), fileStatInformation)
	// A file this user cannot read must still fail to open and leave the
	// measurement incomplete.
	return stat, code == 0 && stat.links > 0 && stat.reparseTag == 0 && stat.granted&windows.FILE_GENERIC_READ == windows.FILE_GENERIC_READ
}

func linkKey(info os.FileInfo, path string) (key, uint64, error) {
	if f, ok := info.(*linkedFile); ok {
		if f.links < 2 {
			return key{}, 0, nil
		}
		return key{f.volume, f.id}, f.links, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return key{}, 0, err
	}
	defer f.Close()
	var data syscall.ByHandleFileInformation
	if err = syscall.GetFileInformationByHandle(syscall.Handle(f.Fd()), &data); err != nil {
		return key{}, 0, err
	}
	if data.NumberOfLinks < 2 {
		return key{}, 0, nil
	}
	return key{uint64(data.VolumeSerialNumber), uint64(data.FileIndexHigh)<<32 | uint64(data.FileIndexLow)}, uint64(data.NumberOfLinks), nil
}
