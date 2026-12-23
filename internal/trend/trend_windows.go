package trend

import (
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"time"
)

func init() {
	recorded = true
	sameScope = sameParts
}

func createdAfter(path string, baseline time.Time) bool {
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() {
		return false
	}
	data, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return ok && time.Unix(0, data.CreationTime.Nanoseconds()).After(baseline)
}

// sameParts compares what two scans saw of a project. The sessions of the
// agents say where to look, so a project leaves the scan when its sessions
// are deleted or its drive is unplugged, and comes into it bit by bit. None of
// that is room gained or lost.
func sameParts(project string, old, now []string) bool {
	seen := parts(project, now)
	if len(seen) == 0 {
		// Nothing looked there any more. Only a deleted folder is a change.
		return gone(project)
	}
	return slices.Equal(parts(project, old), seen)
}

// parts lists which folders of a project were looked at, or the project itself
// when all of it was.
func parts(project string, roots []string) []string {
	var found []string
	for _, root := range roots {
		if within(root, project) {
			return []string{project}
		}
		if within(project, root) {
			found = append(found, root)
		}
	}
	slices.Sort(found)
	return slices.Compact(found)
}

func within(parent, path string) bool {
	rel, err := filepath.Rel(parent, path)
	return err == nil && filepath.IsLocal(rel)
}

func gone(path string) bool {
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		return false
	}
	_, err := os.Stat(filepath.VolumeName(path) + `\`)
	return err == nil
}
