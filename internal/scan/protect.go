package scan

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/safety/check"
)

var stagedPattern = regexp.MustCompile(`^\..+\.ajk-deleting-[A-Z2-7]{26}$`)

func staged(name string) bool { return stagedPattern.MatchString(name) }

// Protect both descendants and containers of protected files.
func Protected(p appdir.Protection, item Item) bool {
	if item.brew != nil && len(p.Paths)+len(p.Projects) > 0 {
		for _, link := range item.brew.Entries {
			if link.Dir != "downloads" && Protected(p, Item{Path: filepath.Join(filepath.Dir(item.Path), link.Dir, link.Info.Name())}) {
				return true
			}
		}
	}
	for _, extra := range item.ExtraPaths {
		if Protected(p, Item{Path: extra}) {
			return true
		}
	}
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

// The filesystem path always stays the actual path. Only content rules
// use the original name and kind, including a stage recovered as Build.
func (i *Item) contentIdentity() (string, Kind) {
	name := filepath.Base(i.Path)
	if !strings.Contains(name, ".ajk-deleting-") {
		return name, i.Kind
	}
	for staged(name) {
		name = name[1:strings.LastIndex(name, ".ajk-deleting-")]
	}
	if runtime.GOOS == "darwin" && i.Kind == Build && name != filepath.Base(i.Path) {
		switch name {
		case "coverage", "htmlcov", "test-results", "TestResults", "playwright-report", "blob-report", "allure-results", "allure-report", ".pytest_cache", ".mypy_cache", ".ruff_cache", ".tox", ".nox", ".nyc_output":
			return name, TestOutput
		}
		if name == "node_modules" || environmentName(name) {
			return name, Dependency
		}
	}
	return name, i.Kind
}

func (i *Item) ChecksRootFiles() bool {
	_, kind := i.contentIdentity()
	return kind == Dependency || kind == Build
}

// RootFileReason only examines direct children. Keep the existing recursive
// build checks in EntryReasonAt, including for recovered staging folders.
func (i *Item) RootFileReason(d os.DirEntry) string {
	if !i.ChecksRootFiles() || !d.Type().IsRegular() {
		return ""
	}
	name, kind := i.contentIdentity()
	if kind == Dependency {
		if reason := check.Entry(d.Name(), true); reason != "" {
			// The final root-only check must agree with the full tree walk.
			if publicCertificate != nil && strings.EqualFold(filepath.Ext(d.Name()), ".pem") && publicCertificate(filepath.Join(i.Path, d.Name()), d.Name()) {
				return ""
			}
			return reason
		}
	}
	db := check.DatabaseName(d.Name())
	if db == "" {
		return ""
	}
	if kind == Build && name == ".build" && db == "build.db" {
		return ""
	}
	if r, ok := lookupRule(name); kind == Dependency || ok && r.kind == Dependency {
		return "依赖目录最外层含数据库或旁文件"
	}
	return "构建目录最外层含数据库或旁文件"
}
