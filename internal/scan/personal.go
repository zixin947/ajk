package scan

import (
	"context"
	"os"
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

// ContentReason is shared by measurement and every deletion inspection.
// A platform checker can defer package-specific decisions until Finish.
func (i *Item) ContentReason(path string, d os.DirEntry, personal PersonalFiles) string {
	reason := i.EntryReasonAt(path, d.Name())
	if personal != nil && path != i.Path {
		return personal.Entry(path, d, reason)
	}
	return reason
}
