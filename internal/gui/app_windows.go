//go:build desktop

package gui

import (
	"strings"

	"golang.org/x/sys/windows"
)

func bundled() bool { return true }

// systemLanguage is the one Windows shows its own menus in.
func systemLanguage() string {
	names, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	if err != nil || len(names) == 0 {
		return "en"
	}
	return strings.ToLower(names[0])
}
