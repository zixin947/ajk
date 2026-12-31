package scan

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"

	"github.com/zixin947/ajk/internal/agent"
	"github.com/zixin947/ajk/internal/crew"
)

func pointer(path string) string {
	st, e := os.Lstat(path)
	if e != nil || !st.Mode().IsRegular() || st.Size() > 8192 {
		return ""
	}
	f, e := os.Open(path)
	if e != nil {
		return ""
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, 8193))
	if e != nil || len(b) > 8192 {
		return ""
	}
	return strings.TrimRight(string(b), "\r\n")
}
func absolute(base, p string) string {
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Join(base, p)
}

// Linked checks both plain files without running Git in an untrusted directory.
func Linked(home, main, tree string) bool {
	h, e := filepath.EvalSymlinks(home)
	if runtime.GOOS != "darwin" || e != nil || !contains(h, tree) || agent.Holds(h, tree) || unsafeRoot(h, tree) || !realDir(tree) || !sameVolume(h, tree) || !realDir(main) {
		return false
	}
	dot := filepath.Join(tree, ".git")
	target, ok := strings.CutPrefix(pointer(dot), "gitdir: ")
	if !ok {
		return false
	}
	meta := absolute(tree, target)
	if filepath.Dir(meta) != filepath.Join(main, ".git/worktrees") || !realDir(meta) {
		return false
	}
	return absolute(meta, pointer(filepath.Join(meta, "gitdir"))) == dot && absolute(meta, pointer(filepath.Join(meta, "commondir"))) == filepath.Join(main, ".git")
}
func (s *scanner) linked() {
	if runtime.GOOS != "darwin" {
		return
	}
	trees := s.linkedDirs
	for _, repo := range s.repos {
		dir := filepath.Join(repo, ".git/worktrees")
		if !realDir(dir) {
			continue
		}
		entries, e := os.ReadDir(dir)
		if e != nil {
			s.warn(e)
			continue
		}
		for _, ent := range entries {
			if s.ctx.Err() != nil {
				return
			}
			if !ent.IsDir() {
				continue
			}
			meta := filepath.Join(dir, ent.Name())
			dot := absolute(meta, pointer(filepath.Join(meta, "gitdir")))
			path := filepath.Dir(dot)
			if filepath.Base(dot) != ".git" || s.routes != nil && !s.routes[path] {
				continue
			}
			if missingLocal(s.home, path) && absolute(meta, pointer(filepath.Join(meta, "commondir"))) == filepath.Join(repo, ".git") {
				if !s.background && s.routes == nil && strings.HasPrefix(pointer(filepath.Join(meta, "locked")), "AJK-") {
					releaseEmpty(s.ctx, s.home, repo, path, meta)
				}
				s.reportTree(path, repo, "registration-only", "只剩 Git 登记，原位置找不到工作区目录")
				continue
			}
			if !Linked(s.home, repo, path) {
				continue
			}
			if real, e := s.resolveRoot(path); e != nil || real != path {
				continue
			}
			trees[path] = repo
		}
	}
	s.linkedDirs = trees
	for path := range trees {
		if !s.visited[path] {
			s.pool.Add(func() { s.visitPath(path, 0, true) })
		}

	}
	if len(trees) == 0 {
		return
	}
	s.pool.RunContext(s.ctx, crew.Size())
	for n, v := range s.result.Items {
		for d := v.Path; d != filepath.Dir(d); d = filepath.Dir(d) {
			if main := trees[d]; main != "" {
				if owner := agent.PrivateOwner(s.home, d); owner != "" {
					s.result.Items[n].Agent = owner
				}
				s.result.Items[n].LinkedRoot = d
				s.result.Items[n].LinkedMain = main
				break
			}
		}
	}
}

func (s *scanner) inLinked(dir string) bool {
	for d := dir; d != filepath.Dir(d); d = filepath.Dir(d) {
		if s.linkedDirs[d] != "" {
			return true
		}
	}
	return false
}

// Only report absence beneath a verified local parent. An unavailable mount,
// permission error or symlink must not be presented as a deleted checkout.
func missingLocal(home, path string) bool {
	h, e := filepath.EvalSymlinks(home)
	if e != nil || !contains(h, path) || unsafeRoot(h, path) {
		return false
	}
	parent := filepath.Dir(path)
	if !realDir(parent) || !sameVolume(h, parent) {
		return false
	}
	_, e = os.Lstat(path)
	return os.IsNotExist(e)
}
func (s *scanner) reportTree(path, main, state, reason string) {
	id := fmt.Sprintf("%x", sha256.Sum256([]byte(state+"\x00"+main+"\x00"+path)))
	s.add(Item{Kind: Worktree, Path: path, Project: Project{Root: main, Name: filepath.Base(main)}, ID: id, Agent: registered(s.home, path), WorkspaceState: state, DeleteMode: ReportOnly, Protected: reason})
}

// A broken gitdir pointer is evidence for display only. Never ask Git to
// interpret the checkout or its descendants when the main repository is gone.
func (s *scanner) unavailableMain(path string) bool {
	if runtime.GOOS != "darwin" {
		return false
	}
	target, ok := strings.CutPrefix(pointer(filepath.Join(path, ".git")), "gitdir: ")
	if !ok || target == "" {
		return false
	}
	meta := absolute(path, target)
	main := filepath.Dir(filepath.Dir(filepath.Dir(meta)))
	if filepath.Dir(meta) != filepath.Join(main, ".git/worktrees") {
		return false
	}
	if realDir(filepath.Join(main, ".git")) {
		return false
	}
	if missingRepository(s.home, main) {
		s.reportTree(path, main, "missing-main", "原位置找不到主仓库，工作区可能是唯一副本")
	}
	return true
}

// A missing .git alone does not prove that the repository is gone. A bare
// repository stores its metadata directly in main. Even a partial layout or
// a failed lookup is enough to withhold the missing-main diagnosis.
func missingRepository(home, main string) bool {
	if missingLocal(home, main) {
		return true
	}
	if !missingLocal(home, filepath.Join(main, ".git")) {
		return false
	}
	for _, marker := range []string{"HEAD", "objects", "refs", "packed-refs", "config", "commondir", "gitdir", "worktrees", "reftable"} {
		if _, err := os.Lstat(filepath.Join(main, marker)); !os.IsNotExist(err) {
			return false
		}
	}
	return true
}

func lockText(path string) string {
	var b strings.Builder
	n := 0
	for _, r := range pointer(path) {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == '\u2028' || r == '\u2029' {
			continue
		}
		b.WriteRune(r)
		n++
		if n == 160 {
			break
		}
	}
	return strings.TrimSpace(b.String())
}

// MainUnavailable prevents Git from interpreting a checkout whose main
// repository is absent or inaccessible. A reachable symlink can still be
// queried for tracked files, but never establishes worktree removal rights.
func MainUnavailable(dir string) bool {
	if runtime.GOOS != "darwin" {
		return false
	}
	main, err := project(dir)
	if err != nil || main == "" || main == dir {
		return false
	}
	_, err = os.Stat(filepath.Join(main, ".git"))
	return err != nil
}
