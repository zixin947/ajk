package safety

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/zixin947/ajk/internal/safety/check"
)

// Policy.Roots must be the trusted, resolved scan and registered directories.
type Policy struct {
	Home  string
	Roots []string
}

var systemRoots = map[string][]string{
	"darwin":  {"System", "Library", "Applications", "bin", "sbin", "usr", "etc", "var", "private", "opt", "Users", "Volumes"},
	"linux":   {"bin", "boot", "dev", "etc", "home", "proc", "root", "run", "sbin", "srv", "sys", "usr", "var", "opt", "mnt", "media"},
	"windows": {"Windows", "Program Files", "Program Files (x86)", "ProgramData", "Users"},
}

func below(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != "." && filepath.IsLocal(rel)
}

func clean(path string) bool {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || strings.ContainsRune(path, 0) {
		return false
	}
	if runtime.GOOS == "windows" {
		if len(filepath.VolumeName(path)) != 2 || strings.ContainsAny(path[2:], ":*?") {
			return false
		}
		for _, part := range strings.Split(path, `\`) {
			if strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") {
				return false
			}
		}
	}
	return true
}

func protected(home, path string) bool {
	if !clean(path) || !clean(home) || filepath.Dir(path) == path {
		return true
	}
	volume := filepath.VolumeName(path) + string(filepath.Separator)
	for _, dir := range systemRoots[runtime.GOOS] {
		if strings.EqualFold(path, filepath.Join(volume, dir)) {
			return true
		}
	}
	if runtime.GOOS == "linux" && filepath.Dir(path) == volume && strings.HasPrefix(filepath.Base(path), "lib") {
		return true
	}
	for dir := path; filepath.Dir(dir) != dir; dir = filepath.Dir(dir) {
		if check.Synced(filepath.Base(dir)) {
			return true
		}
	}
	h, p := strings.ToLower(home), strings.ToLower(path)
	if h == p || below(p, h) {
		return true
	}
	for _, name := range []string{"Documents", "Desktop", "Downloads", "Developer"} {
		if strings.EqualFold(path, filepath.Join(home, name)) {
			return true
		}
	}
	for _, name := range []string{"library", ".ssh", ".gnupg", ".aws", ".config", "appdata"} {
		dir := filepath.Join(h, name)
		if dir == p || below(dir, p) {
			return true
		}
	}
	return false
}

func (p Policy) Validate(path string) error { return p.validate(path, false) }
func (p Policy) validate(path string, linked bool) error {
	denied := errors.New("路径受保护或不在允许的根目录内")
	if protected(p.Home, path) {
		return denied
	}
	// Losing an unrelated project after confirmation does not invalidate
	// the other roots. Never ignore an ancestor, descendant or broken link.
	unrelatedMissing := func(root string, err error) bool {
		if runtime.GOOS != "darwin" || !os.IsNotExist(err) || root == path || below(root, path) || below(path, root) {
			return false
		}
		_, e := os.Lstat(root)
		return os.IsNotExist(e)
	}
	// Reject unrelated paths before touching the filesystem.
	inScope := false
	for _, root := range p.Roots {
		if !clean(root) {
			return denied
		}
		if below(root, path) || linked && (root == path || below(path, root)) {
			inScope = true
		}
	}
	if !inScope {
		for _, root := range p.Roots {
			resolved, err := filepath.EvalSymlinks(root)
			if unrelatedMissing(root, err) {
				continue
			}
			if err != nil {
				return denied
			}
			if below(resolved, path) {
				inScope = true
				break
			}
		}
	}
	if !inScope {
		if linked {
			return errors.New("不在 AJK 扫描的文件夹里")
		}
		return denied
	}
	home, err := filepath.EvalSymlinks(p.Home)
	if err != nil {
		return err
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	if protected(home, real) {
		return denied
	}
	target, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if (!target.IsDir() && !target.Mode().IsRegular()) || target.Mode()&os.ModeSymlink != 0 {
		return errors.New("拒绝符号链接或非目录")
	}
	for ancestor := home; ; ancestor = filepath.Dir(ancestor) {
		info, e := os.Stat(ancestor)
		if e != nil {
			return e
		}
		if os.SameFile(target, info) {
			return denied
		}
		if ancestor == filepath.Dir(ancestor) {
			break
		}
	}
	allowed := false
	for _, root := range p.Roots {
		if !clean(root) {
			return denied
		}
		resolved, err := filepath.EvalSymlinks(root)
		if unrelatedMissing(root, err) {
			continue
		}
		if err != nil {
			return fmt.Errorf("根目录未知: %w", err)
		}
		info, err := os.Stat(resolved)
		if err != nil || !info.IsDir() {
			return denied
		}
		if linked && (root == path || below(path, root)) && (os.SameFile(info, target) || below(real, resolved)) {
			allowed = true
			continue
		}
		if os.SameFile(info, target) || below(real, resolved) || below(path, root) {
			return denied
		}
		if below(resolved, real) && (below(root, path) || below(resolved, path)) {
			allowed = true
		}
	}
	if !allowed {
		return denied
	}
	return nil
}
