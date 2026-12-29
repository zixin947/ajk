package scan

import (
	"path/filepath"
	"regexp"
	"strings"

	"github.com/zixin947/ajk/internal/safety/check"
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
	name := strings.ToLower(filepath.Base(file))
	recognized := false
	switch {
	case file == "INSTALLATION_COMPLETE", file == "DEPENDENCIES_VALIDATED":
		recognized = true
	case file == "pw_run.sh":
		recognized = strings.HasPrefix(rev, "webkit-")
	case strings.Contains(file, ".app/Contents/MacOS/"), strings.Contains(file, ".app/Contents/Frameworks/"), strings.Contains(file, ".app/Contents/Resources/"), strings.HasPrefix(file, "chrome-headless-shell-mac-"):
		recognized = personalKind(name) == "" && check.Entry(name, true) == ""
		switch filepath.Ext(name) {
		case "", ".js", ".mjs", ".png", ".gif", ".jpg", ".dylib", ".so":
			recognized = true
		}
	case strings.HasPrefix(file, "ffmpeg-mac"):
		recognized = strings.HasPrefix(rev, "ffmpeg-") && filepath.Ext(name) == ""
	}
	return recognized && marker(filepath.Join(pkg, ".local-browsers", rev), "INSTALLATION_COMPLETE")
}
