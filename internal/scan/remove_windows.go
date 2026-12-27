package scan

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/zixin947/ajk/internal/safety/check"
)

func init() { platformIgnored, platformRemove = rebuildable, removeTree }

// rebuildable is stricter than ignoredArtifact. The folder also has to be one
// the scan finds and passes, because only the scan looks for the user's own
// files inside. Nothing on the way to it may be a link.
func rebuildable(ctx context.Context, root, name string) bool {
	rel := filepath.FromSlash(strings.TrimSuffix(name, "/"))
	if !filepath.IsLocal(rel) {
		return false
	}
	found := false
	for path := filepath.Join(root, rel); path != root; path = filepath.Dir(path) {
		info, err := os.Lstat(path)
		if err != nil || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			return false
		}
		if !info.IsDir() {
			continue
		}
		base := filepath.Base(path)
		kind, ok := outputContext(ctx, path)
		if r, known := rules[base]; !ok && known && (&scanner{}).matches(path, r) {
			kind, ok = r.kind, true
		}
		if ok {
			if notice, block := (Item{Path: path, Kind: kind}).Ownership(ctx); notice != "" || block != "" {
				return false
			}
			found = true
		} else if found && (strings.HasPrefix(base, ".") && base != ".angular" || base == "vendor" || base == "Pods" || check.Synced(base)) {
			return false
		}
	}
	return found
}

// removeTree has git remove a worktree without its junctions. npm and pnpm put
// them into node_modules. git before 2.54 deletes what a junction leads to, and
// later versions leave it behind and still report success.
func removeTree(ctx context.Context, root string, remove func() error) error {
	// git deletes file by file, and would stop half way.
	if file, err := check.Running(ctx, root); err != nil {
		return err
	} else if file != "" {
		return fmt.Errorf("正被占用 \"%s\"", file)
	}
	var links []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err == nil {
			err = ctx.Err()
		}
		if err != nil || d.Type()&os.ModeIrregular == 0 {
			return err
		}
		if _, err := os.Readlink(path); err != nil {
			return nil // a cloud file, not a link
		}
		rel, err := filepath.Rel(root, filepath.Dir(path))
		if err != nil {
			return err
		}
		if !rebuildable(ctx, root, rel) {
			return fmt.Errorf("工作树里有目录联接 %q", path)
		}
		links = append(links, path)
		return nil
	})
	if err != nil {
		return err
	}
	for _, path := range links {
		// Remove takes away the link alone, and fails for a folder with files.
		if err := os.Remove(path); err != nil {
			return fmt.Errorf("无法移除联接 %q: %w", path, err)
		}
	}
	if err := remove(); err != nil {
		return err
	}
	if _, err := os.Lstat(root); !os.IsNotExist(err) {
		return errors.New("git 没有删干净")
	}
	return nil
}
