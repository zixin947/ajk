package scan

import (
	"context"
	"os"
)

// PersonalFiles is scoped to one fresh traversal. Entry may run concurrently;
// Finish runs after all directories have been read. Never cache the result
// across a rename, confirmation or change of the enclosing worktree.
type PersonalFiles interface {
	Entry(path string, entry os.DirEntry) string
	Finish(ctx context.Context) string
}

var personalFiles func(Item) PersonalFiles

func (i Item) PersonalFiles() PersonalFiles {
	if personalFiles == nil {
		return nil
	}
	return personalFiles(i)
}
