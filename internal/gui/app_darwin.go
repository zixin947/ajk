//go:build desktop

package gui

import (
	"os"
	"os/exec"
	"strings"
)

// bundled says whether this runs from AJK.app. macOS refuses notifications,
// and stops the process, for a bare binary.
func bundled() bool {
	exe, err := os.Executable()
	return err == nil && strings.Contains(exe, ".app/Contents/MacOS/")
}

func systemLanguage() string {
	out, err := exec.Command("/usr/bin/defaults", "read", "-g", "AppleLanguages").Output()
	if err != nil {
		return "en"
	}
	first, _, _ := strings.Cut(strings.Trim(strings.TrimSpace(string(out)), "()\n \""), "\"")
	return strings.ToLower(strings.TrimSpace(first))
}
