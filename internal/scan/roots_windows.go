package scan

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/sys/windows"

	"github.com/zixin947/ajk/internal/agent"
	"github.com/zixin947/ajk/internal/appdir"
)

func init() {
	platformRoots = (*scanner).windowsRoots
	platformRoot = windowsRoot
	platformProject = (*scanner).looseProject
}

// windowsUnsafe refuses drives, the system's folders on any of them, and the
// private folders of the home. The names Unix reserves mean nothing here:
// D:\dev is where many people keep their projects.
func windowsUnsafe(home, path string) bool {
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
	drive := filepath.VolumeName(path) + `\`
	for _, name := range []string{"Windows", "Program Files", "Program Files (x86)", "ProgramData", "$Recycle.Bin", "System Volume Information"} {
		if contains(filepath.Join(drive, name), path) {
			return true
		}
	}
	return strings.EqualFold(path, filepath.Join(drive, "Users"))
}

func windowsRoot(home, path string) (string, error) {
	realHome, err := throughJunctions(home)
	if err != nil {
		return "", err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	real, err := throughJunctions(abs)
	if err != nil {
		return "", err
	}
	if excluded(abs) || windowsUnsafe(realHome, real) {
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
			return real, nil
		}
	}
}

// insideArtifact says that a folder is part of something a scan would list.
func (s *scanner) insideArtifact(path string) bool {
	for p := path; filepath.Dir(p) != p; p = filepath.Dir(p) {
		if _, ok := output(p); ok {
			return true
		}
		if r, ok := rules[filepath.Base(p)]; ok && s.matches(p, r) {
			return true
		}
		if _, ok := windowsArtifact(p); ok {
			return true
		}
	}
	return false
}

// windowsRoots looks where the projects are. A Mac has one disk and a few
// usual folders in the home. Windows has many drives, and a project can be on
// any, so the folders agents were started in say where to look, together with
// those the user added. Only without either are the usual folders tried.
func (s *scanner) windowsRoots(home string, c appdir.Config, explicit []string, discover bool) []Root {
	s.plugins = slices.DeleteFunc(s.plugins, func(p agent.Plugin) bool { v, ok := c.Preferences.Agents[p.ID]; return ok && !v })
	moved := hasJunction(home)
	if real, err := throughJunctions(home); err == nil {
		home = real
		// Sessions and caches are looked up below it.
		s.home = real
	}
	if len(explicit) == 0 {
		s.records(true)
	}
	found := map[string][]string{}
	add := func(path, source string) (string, error) {
		real, err := windowsRoot(home, path)
		if err != nil || agent.Private(home, real) || contains(filepath.Join(home, ".t3/caches/npm"), real) || s.insideArtifact(real) {
			return "", err
		}
		found[real] = addSource(found[real], source)
		return real, nil
	}
	for _, p := range s.plugins {
		if p.HomeRelative == "" {
			continue
		}
		path := filepath.Join(home, p.HomeRelative)
		if real, err := throughJunctions(path); err == nil {
			s.agents[real] = p.ID
			if info, err := os.Stat(real); err == nil && info.IsDir() {
				s.result.Roots = append(s.result.Roots, real)
			}
		}
		if len(explicit) == 0 {
			if _, err := add(path, "默认"); err != nil && !os.IsNotExist(err) {
				s.warn(err)
			}
		}
	}
	var given []string
	for _, path := range explicit {
		abs, err := filepath.Abs(path)
		if err == nil && excluded(abs) {
			continue
		}
		if err == nil {
			abs, err = throughJunctions(abs)
		}
		// A home that was moved is known to the later checks by its old path only.
		if err == nil && moved && windowsUnsafe(home, abs) {
			err = errProtected
		}
		if err != nil {
			s.warn(err)
		} else if !excluded(abs) && !s.insideArtifact(abs) {
			found[abs] = addSource(found[abs], "--root")
			given = append(given, abs)
		}
	}
	if len(given) > 0 && discover {
		var sessions []ran
		for _, p := range s.plugins {
			_, some := s.sessionFolders(home, p)
			sessions = append(sessions, some...)
		}
		s.outside(home, sessions, given, add)
	}
	if len(explicit) == 0 {
		if d := filepath.Join(home, ".t3/scratch"); realDir(d) && slices.ContainsFunc(s.plugins, func(p agent.Plugin) bool { return p.ID == "t3" }) {
			if _, err := add(d, "T3"); err != nil {
				s.warn(err)
			}
		}
		projects := 0
		for _, path := range c.Roots {
			real, err := add(path, "用户添加")
			if err != nil && !os.IsNotExist(err) {
				s.warn(err)
			}
			if real != "" {
				projects++
			}
		}
		if discover {
			var sessions []ran
			for _, p := range s.plugins {
				folders, some := s.sessionFolders(home, p)
				sessions = append(sessions, some...)
				for _, path := range folders {
					if s.addSession(path, p.ID, add) {
						projects++
					}
				}
			}
			projects += s.outside(home, sessions, nil, add)
		}
		if projects == 0 {
			for _, path := range appdir.ScanRoots(home) {
				if _, err := add(path, "默认"); err != nil && !os.IsNotExist(err) {
					s.warn(err)
				}
			}
		}
	}
	paths := make([]string, 0, len(found))
	for path := range found {
		paths = append(paths, path)
	}
	// Shorter first, so that a folder comes before what it contains.
	slices.SortFunc(paths, func(a, b string) int {
		if n := len(a) - len(b); n != 0 {
			return n
		}
		return strings.Compare(a, b)
	})
	var roots []Root
	for _, path := range paths {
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
		if !slices.ContainsFunc(roots, func(r Root) bool { return contains(r.Path, path) }) {
			roots = append(roots, Root{path, found[path]})
		}
	}
	slices.SortFunc(roots, func(a, b Root) int { return strings.Compare(a.Path, b.Path) })
	return roots
}

// addSession adds the folder of a session. Sessions outlive folders and
// drives, so one that is gone is nothing to warn about.
func (s *scanner) addSession(path, source string, add func(path, source string) (string, error)) bool {
	if !filepath.IsAbs(path) || strings.ContainsAny(path, "\r\n\x00") || !localDrive(path) {
		return false
	}
	real, err := add(path, source)
	if err != nil {
		if !os.IsNotExist(err) && !errors.Is(err, errProtected) && !errors.Is(err, windows.ERROR_NOT_READY) {
			s.warn(errors.New("inaccessible session root"))
		}
		return false
	}
	if real == "" {
		return false
	}
	s.know(real, source)
	return true
}

// know keeps the project of a folder agents worked in.
func (s *scanner) know(dir, source string) {
	root, err := project(dir)
	if err != nil {
		s.warn(errors.New("unknown session project"))
		return
	}
	if root == "" {
		root = dir
	}
	s.projects[root] = addSource(s.projects[root], source)
}

// looseProject stands in for the repository where there is none: the nearest
// folder agents worked in. Each folder with something to clean would otherwise
// count as a project of its own, and as idle while the rest is in use.
func (s *scanner) looseProject(dir string) string {
	for d := dir; ; d = filepath.Dir(d) {
		if _, ok := s.projects[d]; ok {
			return d
		}
		if filepath.Dir(d) == d {
			return dir
		}
	}
}

// localDrive leaves out network paths and mapped drives. One that is offline
// holds up a scan for many seconds.
func localDrive(path string) bool {
	drive := filepath.VolumeName(path)
	if len(drive) != 2 {
		return false
	}
	name, err := windows.UTF16PtrFromString(drive + `\`)
	if err != nil {
		return false
	}
	switch windows.GetDriveType(name) {
	case windows.DRIVE_FIXED, windows.DRIVE_REMOVABLE, windows.DRIVE_RAMDISK:
		return true
	}
	return false
}
