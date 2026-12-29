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
var uvDB = regexp.MustCompile("^git-v0/db/[0-9a-f]{16}/[.]git$")
var uvStub = regexp.MustCompile("^sdists-v[0-9]+/[.]git$")
var uvClone = regexp.MustCompile("^git-v0/checkouts/[0-9a-f]{16}/[0-9a-f]{7,40}/[.]git$")

// A matching name alone is not evidence. Reject altered checkouts, extra
// files, linked worktrees, local commits and clones still being written.
func (i *Item) managedClone(path string) bool {
	if runtime.GOOS != "darwin" || i.Kind != ToolCache {
		return false
	}
	rel, e := filepath.Rel(i.Path, path)
	if e != nil {
		return false
	}
	if i.Tool == "uv" {
		if _, ok := tagged(i.Path); !ok || !marker(i.Path, "CACHEDIR.TAG") {
			return false
		}
		if uvStub.MatchString(rel) {
			return emptyMarker(path) && marker(filepath.Dir(path), ".gitignore")
		}
		if uvDB.MatchString(rel) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			return uvMirror(ctx, filepath.Dir(path), "")
		}
	}
	if !(i.Tool == "uv" && uvClone.MatchString(rel) || (i.Tool == "npm" || strings.HasPrefix(i.Tool, "npm-t3")) && npmClone.MatchString(rel)) {
		return false
	}
	repo := filepath.Dir(path)
	if !realDir(path) || !marker(path, "HEAD") || !marker(path, "index") || !marker(path, "config") {
		return false
	}
	if i.Tool != "uv" && !realDir(filepath.Join(i.Path, "content-v2")) {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	pinned := false
	if i.Tool == "uv" {
		if !emptyMarker(filepath.Join(repo, ".ok")) && !emptyMarker(repo+".ok") {
			return false
		}
		head, e := git(ctx, repo, "rev-parse", "HEAD")
		db := filepath.Join(i.Path, "git-v0/db", filepath.Base(filepath.Dir(repo)))
		if e != nil || !oid.MatchString(head) || !uvMirror(ctx, db, head) {
			return false
		}
		pinned = true
	}
	if verifyPinnedCheckout(ctx, repo, false, pinned) != nil {
		return false
	}
	if i.Tool == "uv" {
		head, err := git(ctx, repo, "rev-parse", "HEAD")
		return err == nil && strings.HasPrefix(head, filepath.Base(repo))
	}
	return true
}

func emptyMarker(path string) bool {
	st, e := os.Lstat(path)
	return e == nil && st.Mode().IsRegular() && st.Size() == 0
}

// The local uv database has no worktree data or local branches. Only
// accept a checkout if its exact commit is reachable from a fetched ref.
func uvMirror(ctx context.Context, repo, head string) bool {
	if !realDir(repo) {
		return false
	}
	entries, e := os.ReadDir(repo)
	if e != nil || len(entries) != 1 || entries[0].Name() != ".git" || !entries[0].IsDir() {
		return false
	}
	m := filepath.Join(repo, ".git")
	for _, f := range []string{"HEAD", "config", "FETCH_HEAD"} {
		if !marker(m, f) {
			return false
		}
	}
	for _, f := range []string{"index", "index.lock", "objects/info/alternates", "commondir", "worktrees"} {
		if _, e := os.Lstat(filepath.Join(m, f)); !os.IsNotExist(e) {
			return false
		}
	}
	refs, e := git(ctx, repo, "for-each-ref", "--format=%(refname)")
	if e != nil || refs == "" {
		return false
	}
	for _, ref := range strings.Split(refs, "\n") {
		if !strings.HasPrefix(ref, "refs/remotes/") {
			return false
		}
	}
	if head == "" {
		return true
	}
	match, e := git(ctx, repo, "for-each-ref", "--contains="+head, "--format=%(refname)", "refs/remotes/")
	return e == nil && match != ""
}
