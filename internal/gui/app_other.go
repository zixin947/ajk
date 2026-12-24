//go:build desktop && !darwin && !windows

package gui

import (
	"os"
	"strings"
)

func bundled() bool { return true }

func systemLanguage() string {
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(name); v != "" {
			return strings.ToLower(v)
		}
	}
	return "en"
}
