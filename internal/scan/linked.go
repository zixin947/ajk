package scan

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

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
			if filepath.Base(dot) != ".git" || s.routes != nil && !s.routes[path] || !Linked(s.home, repo, path) {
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
