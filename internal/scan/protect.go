package scan

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/zixin947/ajk/internal/appdir"
)

var stagedPattern = regexp.MustCompile(`^\..+\.ajk-deleting-[A-Z2-7]{26}$`)

func staged(name string) bool { return stagedPattern.MatchString(name) }

// Protect both descendants and containers of protected files.
func Protected(p appdir.Protection, item Item) bool {
	for _, list := range [][]string{p.Paths, p.Projects} {
		for _, path := range list {
			for _, candidate := range []string{path, canonical(path)} {
				a, b := strings.ToLower(candidate), strings.ToLower(item.Path)
				if contains(a, b) || contains(b, a) {
					return true
				}
			}
		}
	}
	for _, root := range p.Projects {
		if strings.EqualFold(canonical(root), canonical(item.Project.Root)) {
			return true
		}
	}
	return false
}

func canonical(path string) string {
	if platformReal != nil {
		if real, err := platformReal(path); err == nil {
			return real
		}
	}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return real
	}
	return path
}

func ProjectRoot(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", nil
	}
	for _, name := range []string{".git", "package.json", "pyproject.toml", "setup.py", "Cargo.toml", "pom.xml", "build.gradle", "pubspec.yaml"} {
		if _, err := os.Lstat(filepath.Join(path, name)); err == nil {
			if name == ".git" {
				return project(path)
			}
			return path, nil
		} else if !os.IsNotExist(err) {
			return "", err
		}
	}
	return "", nil
}
