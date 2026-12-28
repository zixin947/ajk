package scan

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// Only unmatched paths need filesystem metadata. Cache by spelling during
// this scan, never follow a record to discover or enumerate a new project.
type activityAliases struct {
	home              string
	roots, containers map[string][]*Item
	projects, parents map[key][]*Item
	seen              map[string][]*Item
}

func directoryID(path string) (key, bool) {
	st, err := os.Stat(path)
	if err != nil || !st.IsDir() {
		return key{}, false
	}
	info, ok := st.Sys().(*syscall.Stat_t)
	if !ok {
		return key{}, false
	}
	return key{uint64(info.Dev), info.Ino}, true
}

func (a *activityAliases) veto(path string, at time.Time) {
	if v, ok := a.seen[path]; ok {
		veto(v, at)
		return
	}
	if a.home == "" || !contains(strings.ToLower(a.home), strings.ToLower(strings.TrimPrefix(path, "/System/Volumes/Data"))) {
		return
	}
	if a.seen == nil {
		a.seen = map[string][]*Item{}
		a.projects = map[key][]*Item{}
		a.parents = map[key][]*Item{}
		for _, items := range a.roots {
			for _, item := range items {
				root := item.ActivityRoot
				if id, ok := directoryID(root); ok {
					a.projects[id] = append(a.projects[id], item)
				}
				for d := filepath.Dir(root); len(a.containers) > 0 && filepath.Dir(d) != d; d = filepath.Dir(d) {
					if len(a.containers[strings.ToLower(d)]) > 0 {
						if id, ok := directoryID(d); ok {
							a.parents[id] = append(a.parents[id], item)
						}
					}
				}
			}
		}
	}
	// Most unmatched paths are old projects that no longer exist.
	id, exists := directoryID(path)
	if !exists {
		a.seen[path] = nil
		return
	}
	var matched []*Item
	real, err := filepath.EvalSymlinks(path)
	if err == nil && contains(strings.ToLower(a.home), strings.ToLower(strings.TrimPrefix(real, "/System/Volumes/Data"))) {
		for d := real; filepath.Dir(d) != d; d = filepath.Dir(d) {
			if d == real {
				matched = append(matched, a.parents[id]...)
			} else if id, exists = directoryID(d); !exists {
				break
			}
			matched = append(matched, a.projects[id]...)
			if strings.EqualFold(strings.TrimPrefix(d, "/System/Volumes/Data"), a.home) {
				break
			}
		}
	}
	a.seen[path] = matched
	veto(matched, at)
}
