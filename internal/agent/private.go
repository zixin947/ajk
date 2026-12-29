package agent

import (
	"os"
	"path/filepath"
	"runtime"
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
func modelDir(rel string) bool {
	return runtime.GOOS == "darwin" && (rel == ".ollama" || rel == ".lmstudio" || strings.HasPrefix(rel, ".ollama/") || strings.HasPrefix(rel, ".lmstudio/"))
}
func Private(home, path string) bool {
	return PrivateOwner(home, path) != ""
}

// Holds reports whether path is an agent's own folder, or has one inside.
// No Git registration turns such a folder into something to remove.
func Holds(home, path string) bool {
	rel, e := filepath.Rel(home, path)
	if e != nil || !filepath.IsLocal(rel) {
		return false
	}
	rel = strings.ToLower(filepath.ToSlash(rel))
	if modelDir(rel) {
		return true
	}
	for _, p := range plugins {
		for _, dir := range p.Private {
			if dir = strings.ToLower(dir); rel == "." || strings.HasPrefix(dir+"/", rel+"/") {
				return true
			}
		}
	}
	return false
}
func PrivateOwner(home, path string) string {
	rel, e := filepath.Rel(home, path)
	if e != nil || !filepath.IsLocal(rel) {
		return ""
	}
	rel = strings.ToLower(filepath.ToSlash(rel))
	if !strings.HasPrefix(rel, ".") && !strings.HasPrefix(rel, "library/") {
		return ""
	}
	for _, allowed := range []string{".codex/worktrees/", ".claude/worktrees/", ".t3/worktrees/", ".t3/scratch/"} {
		if strings.HasPrefix(rel+"/", allowed) {
			return ""
		}
	}
	if modelDir(rel) {
		return "local-models"
	}
	best, id := 0, ""
	for _, p := range plugins {
		for _, dir := range p.Private {
			dir = strings.ToLower(dir)
			if rel == dir || strings.HasPrefix(rel, dir+"/") {
				if len(dir) > best {
					best = len(dir)
					id = p.ID
				}
			}
		}
	}
	return id
}
