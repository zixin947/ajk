package scan

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/safety/check"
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

func (i *Item) ChecksRootFiles() bool { return i.Kind == Dependency || i.Kind == Build }

// RootFileReason only examines direct children. Keep the existing recursive
// build checks in EntryReasonAt, including for recovered staging folders.
func (i *Item) RootFileReason(d os.DirEntry) string {
	if !i.ChecksRootFiles() || !d.Type().IsRegular() {
		return ""
	}
	if i.Kind == Dependency {
		if reason := check.Entry(d.Name(), true); reason != "" {
			return reason
		}
	}
	db := check.DatabaseName(d.Name())
	if db == "" {
		return ""
	}
	name := filepath.Base(i.Path)
	for staged(name) {
		name = name[1:strings.LastIndex(name, ".ajk-deleting-")]
	}
	if i.Kind == Build && name == ".build" && db == "build.db" {
		return ""
	}
	if r, ok := lookupRule(name); i.Kind == Dependency || ok && r.kind == Dependency {
		return "依赖目录最外层含数据库或旁文件"
	}
	return "构建目录最外层含数据库或旁文件"
}
