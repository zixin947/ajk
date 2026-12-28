package scan

import (
	"os"
	"path/filepath"
	"strings"
)

func init() { excludedSession = sessionExcluded }

// Agent sessions may legitimately name Desktop, Documents or Downloads.
// Inspect link text before entering its target, including intermediate links.
// A missing project can still have useful historical attribution.
func sessionExcluded(path string) bool {
	for range 40 {
		if !filepath.IsAbs(path) || excluded(path) {
			return true
		}
		parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
		linked := false
		dir := "/"
		for j, part := range parts {
			dir = filepath.Join(dir, part)
			st, err := aliasLstat(dir)
			if err != nil {
				return !os.IsNotExist(err)
			}
			if st.Mode()&os.ModeSymlink == 0 {
				continue
			}
			linked = true
			dest, err := aliasReadlink(dir)
			if err != nil {
				return true
			}
			if !filepath.IsAbs(dest) {
				dest = filepath.Join(filepath.Dir(dir), dest)
			}
			path = filepath.Join(dest, filepath.Join(parts[j+1:]...))
			break
		}
		if !linked {
			return false
		}
	}
	return true
}
