//go:build darwin || linux

package appdir

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
)

func HomeTrash() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	if runtime.GOOS == "darwin" {
		return filepath.Join(home, ".Trash"), nil
	}
	data := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(data) {
		data = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(data, "Trash"), nil
}
func VolumeTrash(top string) string {
	uid := strconv.Itoa(os.Getuid())
	if runtime.GOOS == "darwin" {
		return filepath.Join(top, ".Trashes", uid)
	}
	return filepath.Join(top, ".Trash-"+uid)
}
