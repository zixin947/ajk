package scan

import (
	"os"
	"path/filepath"
	"regexp"
	"syscall"
)

var temporaryClone = regexp.MustCompile("^tmp/git-clone[A-Za-z0-9]{6}(/\\.git)?$")

// npm can be interrupted before writing the index or even HEAD. The
// evidence here is npm's exact scratch location, never the Git contents.
func init() { npmCacheEntry = npmScratch }
func npmScratch(root, path string) (string, bool) {
	return npmScratchFor(root, path, os.Getuid())
}
func npmScratchFor(root, path string, uid int) (string, bool) {
	if filepath.Base(root) != "_cacache" {
		return "", false
	}
	rel, err := filepath.Rel(root, path)
	if err != nil || rel != "tmp" && !temporaryClone.MatchString(rel) {
		return "", false
	}
	dir := path
	if filepath.Base(dir) == ".git" {
		dir = filepath.Dir(dir)
	}
	real, err := filepath.EvalSymlinks(dir)
	if err != nil || real != dir {
		return "缓存位置异常", true
	}
	for ; ; dir = filepath.Dir(dir) {
		st, e := os.Lstat(dir)
		if e != nil || !st.IsDir() || int(st.Sys().(*syscall.Stat_t).Uid) != uid {
			return "缓存位置异常", true
		}
		if dir == root {
			break
		}
	}
	return "", true
}
