package scan

import (
	"path/filepath"
	"regexp"
	"strings"
)

// PLAYWRIGHT_BROWSERS_PATH=0 puts browsers under the local driver package.
// A Python wheel's RECORD lists the driver, but not a later browser download.
var browserRevision = regexp.MustCompile(`^(chromium(_headless_shell)?|webkit|firefox|ffmpeg)-[0-9]+$`)

func installedBrowser(pkg, rel string) bool {
	sub, ok := strings.CutPrefix(rel, ".local-browsers/")
	if !ok {
		return false
	}
	rev, file, ok := strings.Cut(sub, "/")
	if !ok || !browserRevision.MatchString(rev) {
		return false
	}
	// Ordinary executables and scripts never reach this check.
	switch strings.ToLower(filepath.Ext(file)) {
	case ".png", ".gif", ".jpg":
		return (strings.Contains(file, ".app/Contents/") || strings.HasPrefix(file, "chrome-headless-shell-mac-")) &&
			marker(filepath.Join(pkg, ".local-browsers", rev), "INSTALLATION_COMPLETE")
	}
	return false
}
