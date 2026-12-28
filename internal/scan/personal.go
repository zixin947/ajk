package scan

import (
	"context"
	"os"
	"runtime"
	"strings"
)

// PersonalFiles is scoped to one fresh traversal. Entry may run concurrently;
// Finish runs after all directories have been read. Never cache the result
// across a rename, confirmation or change of the enclosing worktree.
type PersonalFiles interface {
	Entry(path string, entry os.DirEntry, reason string) string
	Finish(ctx context.Context) string
}

var personalFiles func(Item) PersonalFiles

func (i Item) PersonalFiles() PersonalFiles {
	if personalFiles == nil {
		return nil
	}
	return personalFiles(i)
}

// Finder creates both names. Never grant this exception to links or
// directories, or exempt tracked files from package integrity checks.
func finderFile(d os.DirEntry) bool {
	return d.Type().IsRegular() && (d.Name() == ".DS_Store" || runtime.GOOS == "darwin" && d.Name() == ".localized")
}

// ContentReason is shared by measurement and every deletion inspection.
// A platform checker can defer package-specific decisions until Finish.
func (i *Item) ContentReason(path string, d os.DirEntry, personal PersonalFiles) string {
	reason := i.EntryReasonAt(path, d.Name())
	if personal != nil && path != i.Path {
		if strings.EqualFold(d.Name(), ".env") {
			if pkg, ok := personal.(interface{ packageEnv(string) bool }); ok && d.Type().IsRegular() && pkg.packageEnv(path) {
				return ""
			}
			return "密钥或环境文件"
		}
		return personal.Entry(path, d, reason)
	}
	return reason
}
