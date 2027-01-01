package scan

import (
	"os"
	"path/filepath"
)

func init() { platformCheckInputs = windowsCheckInputs }

// A newly added lockfile can leave a Windows directory's timestamp unchanged.
// The common identity check covers known files; re-list the searched folders
// to catch additions, including locks that would not change the chosen tool.
func windowsCheckInputs(group evidenceGroup, input func(string) bool) string {
	const changed = "无法核对恢复依据：清单或锁文件在读取期间发生变化"
	known := make(map[string]bool, len(group))
	for _, entry := range group {
		if !entry.info.IsDir() {
			known[entry.path] = true
		}
	}
	for _, dir := range group {
		if !dir.info.IsDir() {
			continue
		}
		entries, err := os.ReadDir(dir.path)
		if err != nil {
			return "无法核对恢复依据：目录不可读或范围异常"
		}
		for _, entry := range entries {
			if !input(entry.Name()) {
				continue
			}
			info, err := entry.Info()
			if err != nil {
				return "无法核对恢复依据：无法读取 " + entry.Name()
			}
			if !info.Mode().IsRegular() {
				continue
			}
			path := filepath.Join(dir.path, entry.Name())
			if !known[path] {
				return changed
			}
			delete(known, path)
		}
	}
	if len(known) > 0 {
		return changed
	}
	return ""
}
