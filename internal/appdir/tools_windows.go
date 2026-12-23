package appdir

import (
	"path/filepath"
	"strings"
)

// A folder keeps the case it was made with: pip\cache by a recent pip and
// pip\Cache by an old one. A path that leads elsewhere stays as it was, and is
// refused later.
func init() {
	diskName = func(path string) string {
		if real, err := filepath.EvalSymlinks(path); err == nil && strings.EqualFold(real, path) {
			return real
		}
		return path
	}
}
