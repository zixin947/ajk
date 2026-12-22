package scan

import (
	"os"
	"path/filepath"
)

func realDir(p string) bool {
	f, e := os.Lstat(p)
	if e != nil || !f.IsDir() {
		return false
	}
	r, e := filepath.EvalSymlinks(p)
	return e == nil && r == p
}
