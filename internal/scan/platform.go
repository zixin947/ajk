package scan

import (
	"context"
	"path/filepath"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/crew"
)

// ResolvePath returns the filesystem's canonical spelling for path. Windows
// also resolves junctions here, so process paths and scanned roots use the
// same identity. An error means callers must not treat the original spelling
// as a reliable canonical path.
func ResolvePath(path string) (string, error) {
	if platformReal != nil {
		return platformReal(path)
	}
	return filepath.EvalSymlinks(path)
}

// A platform may set these in its own files. nil keeps the shared behaviour.
var (
	platformDefaults func(*scanner, appdir.Config, bool, bool, *crew.Crew) func()
	extraRoots       func(*scanner, string, appdir.Config, map[string][]string, func(string, string, bool))
	skipSDK          = func(string) bool { return false }
	// platformGit adds the options git needs here for a command run in dir.
	platformGit func(ctx context.Context, dir string, args []string) []string
	// platformWrites finds the files agents wrote, by path.
	platformWrites func(*scanner) map[string]Item
	// outsideRepo says that git is sure to find no repository from dir.
	outsideRepo func(dir string) bool
	// platformRoots decides where to look, instead of scanner.roots.
	platformRoots func(s *scanner, home string, c appdir.Config, explicit []string, discover bool) []Root
	// platformRoot decides whether a folder may be scanned, as ValidateRoot.
	platformRoot func(home, path string) (string, error)
	// platformReal follows links that filepath.EvalSymlinks does not.
	platformReal func(path string) (string, error)
	// platformJunction reports paths that may refer to another location through
	// a Windows junction or another irregular reparse point.
	platformJunction func(path string) bool
	// platformProject names the project of a folder outside of any repository.
	platformProject func(s *scanner, dir string) string
	// platformActivity adds what else shows that a project is in use.
	platformActivity func(s *scanner, root string, a *activity)
	// platformItem adds a folder the shared rules do not recognise.
	platformItem func(s *scanner, dir, path string) bool
	// platformValid repeats the check of platformItem. It does not know other items.
	platformValid func(i Item) (valid, known bool)
	// platformOwnership answers Ownership for the folders it knows.
	platformOwnership func(ctx context.Context, i Item) (notice, block string, known bool)
	// platformEntry says why a file inside an item is not to be deleted, where
	// EntryReason has nothing against it.
	platformEntry func(i *Item, path string) string
	// platformIgnored decides whether a path git ignores in a worktree is
	// rebuildable, instead of ignoredArtifact.
	platformIgnored func(ctx context.Context, root, name string) bool
	// platformRemove is given the folder of a worktree and what has git remove it.
	platformRemove func(ctx context.Context, root string, remove func() error) error
)

// PathUsesJunction reports whether path traverses a platform-specific
// junction-like reparse point. Other platforms have no additional links to
// check here.
func PathUsesJunction(path string) bool {
	return platformJunction != nil && platformJunction(path)
}
