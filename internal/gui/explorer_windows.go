package gui

import (
	"errors"
	"fmt"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

func init() { showFile = explorer }

var (
	shell32     = windows.NewLazySystemDLL("shell32.dll")
	placeOf     = shell32.NewProc("ILCreateFromPathW")
	freePlace   = shell32.NewProc("ILFree")
	selectPlace = shell32.NewProc("SHOpenFolderAndSelectItems")
)

// explorer shows a file or folder selected in the folder it is in. A window
// that is open there already is used again, which explorer.exe /select never does.
func explorer(path string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE); err == nil || errors.Is(err, syscall.Errno(windows.S_FALSE)) {
		defer windows.CoUninitialize()
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	place, _, _ := placeOf.Call(uintptr(unsafe.Pointer(name)))
	runtime.KeepAlive(name)
	if place == 0 {
		return errors.New("unknown to the shell: " + path)
	}
	defer freePlace.Call(place)
	if code, _, _ := selectPlace.Call(place, 0, 0, 0); int32(code) < 0 {
		return fmt.Errorf("SHOpenFolderAndSelectItems code=%#x", uint32(code))
	}
	return nil
}
