package scan

import (
	"context"
	"github.com/zixin947/ajk/internal/appdir"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// Scope includes pnpm's metadata and expired package runner caches.
// Pin the command to this root, never follow a configured external cache.
func PnpmCache(home string) string {
	if x := os.Getenv("XDG_CACHE_HOME"); filepath.IsAbs(x) {
		return filepath.Join(x, "pnpm")
	}
	return filepath.Join(home, "Library/Caches/pnpm")
}
func (i Item) CheckScope(home string, p appdir.Protection) string {
	if runtime.GOOS != "darwin" || i.Kind != ToolCache || !strings.HasPrefix(i.Tool, "pnpm-") {
		return ""
	}
	root := PnpmCache(home)
	if !contains(home, root) || len(i.ExtraPaths) != 1 || i.ExtraPaths[0] != root {
		return "缓存位置异常"
	}
	if Protected(p, Item{Path: root}) {
		return "白名单"
	}
	for d := root; d != home; d = filepath.Dir(d) {
		st, e := os.Lstat(d)
		if !os.IsNotExist(e) && (e != nil || !st.IsDir()) {
			return "缓存位置异常"
		}
		if filepath.Dir(d) == d {
			return "缓存位置异常"
		}
	}
	return ""
}

var npmClone = regexp.MustCompile("^tmp/git-clone[A-Za-z0-9]{6}/[.]git$")
var uvClone = regexp.MustCompile("^git-v0/checkouts/[0-9a-f]{16}/[0-9a-f]{7,40}/[.]git$")

// A matching name alone is not evidence. Reject altered checkouts, extra
// files, linked worktrees, local commits and clones still being written.
func (i Item) managedClone(path string) bool {
	if runtime.GOOS != "darwin" || i.Kind != ToolCache {
		return false
	}
	rel, e := filepath.Rel(i.Path, path)
	if e != nil {
		return false
	}
	if !(i.Tool == "uv" && uvClone.MatchString(rel) || (i.Tool == "npm" || strings.HasPrefix(i.Tool, "npm-t3")) && npmClone.MatchString(rel)) {
		return false
	}
	repo := filepath.Dir(path)
	if !realDir(path) || !marker(path, "HEAD") || !marker(path, "index") || !marker(path, "config") {
		return false
	}
	if i.Tool == "uv" && !marker(i.Path, "CACHEDIR.TAG") {
		return false
	}
	if i.Tool != "uv" && !realDir(filepath.Join(i.Path, "content-v2")) {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if verifyCheckout(ctx, repo, false) != nil {
		return false
	}
	if i.Tool == "uv" {
		head, err := git(ctx, repo, "rev-parse", "HEAD")
		return err == nil && strings.HasPrefix(head, filepath.Base(repo))
	}
	return true
}
