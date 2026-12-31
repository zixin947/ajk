package scan

import (
	"os"
	"strings"
)

func init() { goModuleReason = GoModuleFileReason }

// GoModuleFileReason checks one entry from a walk of GOMODCACHE. The Go
// extractor creates regular files with mode 0444 even with -modcacherw.
// Directories, download metadata and VCS checkouts can be writable.
func GoModuleFileReason(root, path string, d os.DirEntry) string {
	if !d.Type().IsRegular() || finderFile(d) {
		return ""
	}
	rel, ok := strings.CutPrefix(path, root+"/")
	if !ok || strings.HasPrefix(rel, "cache/") {
		return ""
	}
	_, version, ok := strings.Cut(rel, "@v")
	if !ok || len(version) == 0 || version[0] < '0' || version[0] > '9' || !strings.Contains(version, "/") {
		return "包检出有未提交改动或额外文件"
	}
	st, err := d.Info()
	if err != nil {
		return "无法核实 Go 模块文件权限"
	}
	if st.Mode().Perm()&0222 != 0 {
		return "Go 模块内含可写文件，可能是后来添加或改过的"
	}
	return ""
}
