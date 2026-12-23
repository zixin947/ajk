package agent

import (
	"os"
	"path/filepath"
	"strings"
)

func (p Plugin) Found(home string) bool {
	paths := append([]string{p.HomeRelative}, p.Private...)
	for _, r := range p.Records {
		paths = append(paths, r.Dir)
	}
	for _, dir := range paths {
		if dir != "" {
			if st, e := os.Lstat(filepath.Join(home, dir)); e == nil && st.IsDir() {
				return true
			}
		}
	}
	return false
}
func Private(home, path string) bool {
	rel, e := filepath.Rel(home, path)
	if e != nil || !filepath.IsLocal(rel) {
		return false
	}
	rel = strings.ToLower(filepath.ToSlash(rel))
	if !strings.HasPrefix(rel, ".") && !strings.HasPrefix(rel, "library/") {
		return false
	}
	for _, allowed := range []string{".codex/worktrees/", ".claude/worktrees/", ".t3/worktrees/", ".t3/scratch/"} {
		if strings.HasPrefix(rel+"/", allowed) {
			return false
		}
	}
	for _, p := range plugins {
		for _, dir := range p.Private {
			dir = strings.ToLower(dir)
			if rel == dir || strings.HasPrefix(rel, dir+"/") {
				return true
			}
		}
	}
	return false
}
