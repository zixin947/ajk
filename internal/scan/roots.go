package scan

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/zixin947/ajk/internal/agent"
	"github.com/zixin947/ajk/internal/appdir"
)

type Root struct {
	Path    string
	Sources []string
}

func contains(parent, path string) bool {
	rel, err := filepath.Rel(parent, path)
	return err == nil && (rel == "." || filepath.IsLocal(rel))
}

func unsafeRoot(home, path string) bool {
	if contains(path, home) || filepath.Dir(path) == path || excluded(path) {
		return true
	}
	for _, name := range []string{".ssh", ".gnupg", "Library", ".config", ".aws", "AppData"} {
		if contains(filepath.Join(home, name), path) {
			return true
		}
	}
	if contains(home, path) {
		return false
	}
	name := strings.ToLower(filepath.ToSlash(strings.TrimPrefix(path, filepath.VolumeName(path))))
	for _, dir := range []string{"/system", "/library", "/applications", "/bin", "/sbin", "/usr", "/etc", "/var", "/private", "/tmp", "/dev", "/proc", "/sys", "/boot", "/run", "/windows", "/program files", "/program files (x86)", "/programdata", "/root"} {
		if name == dir || strings.HasPrefix(name, dir+"/") {
			return true
		}
	}
	return name == "/users" || name == "/home" || name == "/volumes" || name == "/opt" || name == "/mnt"
}

// Spelled returns path with the names the disk itself uses. Where case is
// ignored, ~/code and ~/Code are one folder, and comparing the two as text
// would find everything inside it twice.
func Spelled(path string) string {
	parent, name := filepath.Dir(path), filepath.Base(path)
	if parent == path {
		return path
	}
	parent = Spelled(parent)
	path = filepath.Join(parent, name)
	entries, err := os.ReadDir(parent)
	if err != nil || slices.ContainsFunc(entries, func(e os.DirEntry) bool { return e.Name() == name }) {
		return path
	}
	for _, e := range entries {
		if strings.EqualFold(e.Name(), name) {
			return filepath.Join(parent, e.Name())
		}
	}
	return path
}

var errProtected = errors.New("protected scan root")

// A session path can also reach grouping and attribution without becoming a
// scan root. Check it at both entry points, before any call follows links.
var excludedSession func(string) bool

func ValidateRoot(home, path string) (string, error) {
	if platformRoot != nil {
		return platformRoot(home, path)
	}
	realHome, err := filepath.EvalSymlinks(home)
	if err != nil {
		return "", err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if excludedSession != nil && excludedSession(abs) {
		return "", errProtected
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", err
	}
	if excluded(abs) || unsafeRoot(realHome, real) {
		return "", errProtected
	}
	info, err := os.Stat(real)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", errors.New("scan root must be a directory")
	}
	for parent := realHome; ; parent = filepath.Dir(parent) {
		ancestor, e := os.Stat(parent)
		if e != nil {
			return "", e
		}
		if os.SameFile(ancestor, info) {
			return "", errProtected
		}
		if parent == filepath.Dir(parent) {
			break
		}
	}
	return real, nil
}

func newScanner() *scanner {
	return &scanner{ctx: context.Background(), result: Result{Schema: 1, Items: []Item{}, Warnings: []string{}}, agents: map[string]string{}, plugins: agent.All(), visited: map[string]bool{}, projects: map[string][]string{}}
}

func ListRoots(home string, c appdir.Config) ([]Root, []string) {
	s := newScanner()
	roots := s.roots(home, c, nil, true)
	return roots, s.result.Warnings
}

func addSource(values []string, value string) []string {
	if !slices.Contains(values, value) {
		values = append(values, value)
		slices.Sort(values)
	}
	return values
}

func (s *scanner) roots(home string, c appdir.Config, explicit []string, discover bool) []Root {
	if platformRoots != nil {
		return platformRoots(s, home, c, explicit, discover)
	}
	s.plugins = slices.DeleteFunc(s.plugins, func(p agent.Plugin) bool { v, ok := c.Preferences.Agents[p.ID]; return ok && !v })
	if len(explicit) == 0 {
		s.records(true)
	}
	candidates := map[string][]string{}
	add := func(path, source string, session bool) {
		if session && (!filepath.IsAbs(path) || strings.HasPrefix(path, `\\`) || strings.HasPrefix(path, "//") || strings.ContainsAny(path, "\r\n\x00")) {
			return
		}
		abs, err := filepath.Abs(path)
		if err == nil && source != "--root" {
			abs, err = ValidateRoot(home, abs)
		}
		if err == nil {
			abs, err = s.resolveRoot(abs)
		}
		if err != nil {
			if !os.IsNotExist(err) && !errors.Is(err, errProtected) && filepath.IsAbs(path) {
				s.result.Unread = append(s.result.Unread, filepath.Clean(path))
			}
			if session {
				if !os.IsNotExist(err) && !errors.Is(err, errProtected) {
					s.warn(errors.New("inaccessible session root"))
				}
			} else if source == "--root" || !os.IsNotExist(err) {
				s.warn(err)
			}
			return
		}
		if agent.Private(home, abs) {
			if source != "--root" {
				return
			}
			main, e := project(abs)
			if e != nil || !Linked(home, main, abs) {
				return
			}
			s.linkedDirs[abs] = main
		}
		if abs == "" {
			return
		}
		abs = Spelled(abs)
		if h, e := filepath.EvalSymlinks(home); e == nil && (contains(filepath.Join(h, ".t3/caches/npm"), abs)) {
			return
		}
		if session {
			root, err := project(abs)
			if err != nil {
				s.warn(errors.New("unknown session project"))
				return
			}
			if root == "" {
				root = abs
			}
			s.projects[root] = addSource(s.projects[root], source)
		}
		candidates[abs] = addSource(candidates[abs], source)
	}
	for _, p := range s.plugins {
		if p.HomeRelative == "" {
			continue
		}
		path := filepath.Join(home, p.HomeRelative)
		if real, err := filepath.EvalSymlinks(path); err == nil {
			s.agents[real] = p.ID
			if info, err := os.Stat(real); err == nil && info.IsDir() {
				s.result.Roots = append(s.result.Roots, real)
			}
		}
		if len(explicit) == 0 {
			add(path, "默认", false)
		}
	}
	if len(explicit) > 0 {
		for _, path := range explicit {
			add(path, "--root", false)
		}
	} else {
		for _, plugin := range s.plugins {
			if plugin.ID == "t3" {
				if h, e := filepath.EvalSymlinks(home); e == nil {
					if d := filepath.Join(h, ".t3/scratch"); realDir(d) {
						add(d, "T3", false)
					}
				}
			}
		}
		for _, path := range appdir.ScanRoots(home) {
			add(path, "默认", false)
		}
		for _, path := range c.Roots {
			add(path, "用户添加", false)
		}
		if discover {
			for _, p := range s.plugins {
				if s.ctx.Err() != nil {
					return nil
				}
				if p.ProjectRoots == nil && !p.DiscoverRecords {
					continue
				}
				ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
				var paths []string
				var err error
				if p.ProjectRoots != nil {
					paths, err = p.ProjectRoots(ctx, home)
				}
				if p.DiscoverRecords {
					for _, i := range s.result.Items {
						if i.Agent == p.ID && i.Project.Root != "" {
							paths = append(paths, i.Project.Root)
						}
					}
				}
				if err != nil {
					s.warn(fmt.Errorf("%s: %w", p.ID, err))
				}
				seen := map[string]bool{}
				for _, path := range paths {
					if s.ctx.Err() != nil {
						cancel()
						return nil
					}
					if ctx.Err() != nil {
						s.warn(fmt.Errorf("%s: discovery timed out", p.ID))
						break
					}
					if p.DiscoverRecords {
						clean := filepath.Clean(path)
						if excludedSession != nil && excludedSession(clean) {
							continue
						}
						if !contains(home, clean) || contains(filepath.Join(home, "Documents"), clean) || contains(filepath.Join(home, "Downloads"), clean) || contains(filepath.Join(home, "Desktop"), clean) || !realDir(clean) {
							continue
						}
					}
					if !seen[path] {
						seen[path] = true
						add(path, p.ID, true)
					}
				}
				cancel()
			}
		}
	}
	if extraRoots != nil && discover && len(explicit) == 0 {
		extraRoots(s, home, c, candidates, add)
	}
	paths := make([]string, 0, len(candidates))
	for path := range candidates {
		paths = append(paths, path)
	}
	slices.Sort(paths)
	var roots []Root
	var infos []os.FileInfo
	for _, path := range paths {
		if s.ctx.Err() != nil {
			return nil
		}
		info, err := os.Lstat(path)
		if err != nil {
			s.warn(err)
			continue
		}
		if !info.IsDir() {
			s.warn(fmt.Errorf("not a directory: %s", path))
			continue
		}
		s.result.Roots = append(s.result.Roots, path)
		covered := false
		for i, r := range roots {
			if os.SameFile(info, infos[i]) || contains(r.Path, path) {
				if os.SameFile(info, infos[i]) {
					for _, source := range candidates[path] {
						roots[i].Sources = addSource(roots[i].Sources, source)
					}
				}
				covered = true
				break
			}
		}
		if !covered {
			roots = append(roots, Root{path, candidates[path]})
			infos = append(infos, info)
		}
	}
	return roots
}
