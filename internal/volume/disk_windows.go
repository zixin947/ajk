package volume

import (
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// Drive is the letter a path is on, such as "C:", or empty for a path without
// one.
func Drive(path string) string {
	name := filepath.VolumeName(path)
	if len(name) != 2 || name[1] != ':' {
		return ""
	}
	return strings.ToUpper(name)
}

// Read reports the drive a path is on. A mapped drive is left out: one that is
// offline holds up the answer for many seconds.
func Read(path string) *Space {
	drive := Drive(path)
	root, err := windows.UTF16PtrFromString(drive + `\`)
	if drive == "" || err != nil {
		return nil
	}
	switch windows.GetDriveType(root) {
	case windows.DRIVE_FIXED, windows.DRIVE_REMOVABLE, windows.DRIVE_RAMDISK:
	default:
		return nil
	}
	var free, total uint64
	if windows.GetDiskFreeSpaceEx(root, &free, &total, nil) != nil || total == 0 || free > total {
		return nil
	}
	return &Space{Name: drive, Strain: Strain(free, total), Free: free, Total: total}
}
