package scan

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
)

// Operations on history-derived paths are observable independently of normal
// project discovery. Neither operation follows the final component.
var aliasLstat = os.Lstat
var aliasReadlink = os.Readlink

// home is the spelling supplied by the caller, scope.Home its resolved path.
// Only existing scan items can receive a veto. Aliases never add scan roots.
type activityAliases struct {
	home              string
	scope             sources
	roots, containers map[string][]*Item
	projects, parents map[key][]*Item
	seen              map[string][]*Item
	normalized        map[string]string
	spellings         map[string]string
	conversions       int
}

// Resolve one component at a time. Restart from the trusted home on each
// link, checking the whole proposed target before touching any part of it.
func (a *activityAliases) chain(path string) []key {
	home := a.scope.Home
	if home == "" || !filepath.IsAbs(path) {
		return nil
	}
	for range 40 {
		path = filepath.Clean(path)
		if strings.HasPrefix(path, "/System/Volumes/Data/") {
			path = strings.TrimPrefix(path, "/System/Volumes/Data")
		}
		if a.home != home && strings.HasPrefix(path, a.home+"/") {
			path = home + path[len(a.home):]
		}
		if !a.scope.permits(path) {
			path = a.scannedPath(path)
			if path == "" {
				return nil
			}
		}
		rel, _ := filepath.Rel(home, path)
		parts := strings.Split(rel, "/")
		ids := make([]key, 0, len(parts))
		dir := home
		for j, part := range parts {
			next := filepath.Join(dir, part)
			st, err := aliasLstat(next)
			if err != nil {
				return nil
			}
			if st.Mode()&os.ModeSymlink != 0 {
				target, err := aliasReadlink(next)
				if err != nil {
					return nil
				}
				if !filepath.IsAbs(target) {
					target = filepath.Join(dir, target)
				}
				path = filepath.Join(target, filepath.Join(parts[j+1:]...))
				break
			}
			info, ok := st.Sys().(*syscall.Stat_t)
			if !ok || !st.IsDir() {
				return nil
			}
			ids = append(ids, key{uint64(info.Dev), info.Ino})
			dir = next
		}
		if len(ids) == len(parts) {
			return ids
		}
	}
	return nil
}

func (a *activityAliases) veto(path string, at time.Time) {
	if v, ok := a.seen[path]; ok {
		veto(v, at)
		return
	}
	ids := a.chain(path)
	if len(ids) == 0 {
		return
	}
	if a.seen == nil {
		a.seen = map[string][]*Item{}
		a.projects = map[key][]*Item{}
		a.parents = map[key][]*Item{}
		for _, items := range a.roots {
			for _, item := range items {
				chain := a.chain(item.ActivityRoot)
				if len(chain) > 0 {
					id := chain[len(chain)-1]
					a.projects[id] = append(a.projects[id], item)
				}
			}
		}
		for name, items := range a.containers {
			if len(items) == 0 {
				continue
			}
			// A lowercased map key need not exist on case-sensitive volumes.
			// Use the actual parent spelling from a scanned root.
			root := items[0].ActivityRoot
			for d := filepath.Dir(root); filepath.Dir(d) != d; d = filepath.Dir(d) {
				if strings.ToLower(d) != name {
					continue
				}
				if parents := a.chain(d); len(parents) > 0 {
					id := parents[len(parents)-1]
					a.parents[id] = append(a.parents[id], items...)
				}
				break
			}
		}
	}
	var matched []*Item
	matched = append(matched, a.parents[ids[len(ids)-1]]...)
	for _, id := range ids {
		matched = append(matched, a.projects[id]...)
	}
	a.seen[path] = matched
	veto(matched, at)
}

// A user-selected project may itself be in a folder omitted from automatic
// discovery. Only reuse a root we actually surveyed. An alias inside it must
// pass the same check again after each hop, even when pointing to a sibling.
func (a *activityAliases) scannedPath(path string) string {
	if excluded(path) || !strings.HasPrefix(path, a.scope.Home+"/") {
		return ""
	}
	for dir := path; dir != a.scope.Home; dir = filepath.Dir(dir) {
		if items := a.roots[strings.ToLower(dir)]; len(items) > 0 {
			return items[0].ActivityRoot + path[len(dir):]
		}
	}
	if !nonASCII(path) {
		return ""
	}
	if a.spellings == nil {
		a.spellings = map[string]string{}
		for _, items := range a.roots {
			root := items[0].ActivityRoot
			if nonASCII(root) && !a.scope.permits(root) {
				if key := a.decomposed(root); key != "" {
					a.spellings[key] = root
				}
			}
		}
	}
	if len(a.spellings) > 0 {
		for dir := path; dir != a.scope.Home && nonASCII(dir); dir = filepath.Dir(dir) {
			if root := a.spellings[a.decomposed(dir)]; root != "" {
				return root + path[len(dir):]
			}
		}
	}
	return ""
}

func nonASCII(path string) bool {
	return strings.IndexFunc(path, func(r rune) bool { return r >= utf8.RuneSelf }) >= 0
}

// macOS compares canonically equivalent spellings. Normalize in memory via
// the system converter's standard input, never probe a guessed sibling.
// Bound the uncommon fallback independently of untrusted history size.
func (a *activityAliases) decomposed(path string) string {
	if v, ok := a.normalized[path]; ok {
		return v
	}
	if a.conversions >= 64 || len(path) > 4096 || !utf8.ValidString(path) {
		return ""
	}
	a.conversions++
	if a.normalized == nil {
		a.normalized = map[string]string{}
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/bin/iconv", "-f", "UTF-8", "-t", "UTF-8-MAC")
	cmd.Stdin = strings.NewReader(path)
	b, err := cmd.Output()
	if err != nil {
		return ""
	}
	a.normalized[path] = strings.ToLower(string(b))
	return a.normalized[path]
}
