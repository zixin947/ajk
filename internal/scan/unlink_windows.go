package scan

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

func init() { platformUnlink = unlinkJunctions }

// unlinkJunctions takes the junctions npm and pnpm made out of the rebuildable
// folders of a worktree, and never touches what they lead to. git leaves them
// behind and still reports success. Any other link is left for git to judge.
func unlinkJunctions(ctx context.Context, root string) error {
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err == nil {
			err = ctx.Err()
		}
		if err != nil || d.Type()&os.ModeIrregular == 0 {
			return err
		}
		if _, err := os.Readlink(path); err != nil {
			return nil // a cloud file, not a link
		}
		rel, err := filepath.Rel(root, path)
		if err != nil || !ignoredArtifact(ctx, root, rel) {
			return err
		}
		// Remove takes away the link alone, and fails for a folder with files.
		if err := os.Remove(path); err != nil {
			return fmt.Errorf("无法移除联接 %q: %w", path, err)
		}
		return nil
	})
}
