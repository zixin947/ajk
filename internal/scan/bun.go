package scan

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/zixin947/ajk/internal/safety/check"
)

var ErrBunChanged = errors.New("项目开始直接使用 Bun 缓存，需要重新确认")
var errBunRead = errors.New("无法检查项目是否链接到 Bun 缓存")

func (i *Item) checkBun(ctx context.Context) error {
	linked, err := i.bunLinks(ctx)
	if err != nil {
		return errBunRead
	}
	i.BunLinked = linked
	i.Notice = "已安装的包仍可用，离线时可能无法重装"
	if linked {
		i.Notice = "项目直接链接到 Bun 缓存，清理后需重新安装依赖才能运行"
	}
	return nil
}

// RecheckBun also covers links created after confirmation. The GUI always
// rebuilds the private list of roots before preparing its execution plan.
func (i *Item) RecheckBun(ctx context.Context) error {
	if runtime.GOOS != "darwin" || i.Kind != ToolCache || i.Tool != "bun" {
		return nil
	}
	if i.bunRoots == nil {
		return errBunRead
	}
	linked, err := i.bunLinks(ctx)
	if err != nil {
		return errBunRead
	}
	if linked && !i.BunLinked {
		return ErrBunChanged
	}
	return nil
}

// Look for actual symlinks in projects, including node_modules/.bun and
// --backend=symlink file links. A local isolated store is not a cache link.
// Only read link text. Never descend through a symlink into another tree.
func (i *Item) bunLinks(ctx context.Context) (bool, error) {
	normalize := func(path string) string {
		path = strings.ToLower(filepath.Clean(path))
		if strings.HasPrefix(path, "/private/tmp/") || strings.HasPrefix(path, "/private/var/") {
			return strings.TrimPrefix(path, "/private")
		}
		return path
	}
	cache := normalize(i.Path)
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	for _, dir := range i.bunRoots {
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		if !realDir(filepath.Dir(dir)) {
			if _, err := os.Lstat(filepath.Dir(dir)); os.IsNotExist(err) {
				continue
			}
			return false, errBunRead
		}
		found := false
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				if os.IsNotExist(err) {
					return nil
				}
				return err
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if d.IsDir() && check.Synced(d.Name()) {
				return fs.SkipDir
			}
			if d.Type()&os.ModeSymlink == 0 {
				return nil
			}
			target, e := os.Readlink(path)
			if e != nil {
				return e
			}
			if !filepath.IsAbs(target) {
				target = filepath.Join(filepath.Dir(path), target)
			}
			if contains(cache, normalize(target)) {
				found = true
				return fs.SkipAll
			}
			return nil
		})
		if err != nil || found {
			return found, err
		}
	}
	return false, nil
}
