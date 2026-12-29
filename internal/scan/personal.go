package scan

import (
	"context"
	"os"
	"runtime"
)

// PersonalFiles is scoped to one fresh traversal. Entry may run concurrently;
// Finish runs after all directories have been read. Never cache the result
// across a rename, confirmation or change of the enclosing worktree.
type PersonalFiles interface {
	Entry(path string, entry os.DirEntry, reason string) string
	Finish(ctx context.Context) string
}

var personalFiles func(Item) PersonalFiles
var goModuleReason func(string, string, os.DirEntry) string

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
	if reason == "" && i.Kind == ToolCache && i.Tool == "go-mod" && goModuleReason != nil {
		reason = goModuleReason(i.Path, path, d)
	}
	if personal != nil && path != i.Path {
		return personal.Entry(path, d, reason)
	}
	return reason
}
