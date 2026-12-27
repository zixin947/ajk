package safety

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"

	"github.com/zixin947/ajk/internal/safety/check"
)

// openPaths lists where programs run from. Those of the system and of other users
// cannot be asked, and are no reason to stop: files that are open elsewhere make
// the rename fail, and inUse looks at the rest right before it.
func openPaths(ctx context.Context) (map[string]bool, int, error) {
	ids := make([]uint32, 1024)
	for {
		var size uint32
		if err := windows.EnumProcesses(ids, &size); err != nil {
			return nil, 0, err
		}
		if n := int(size) / 4; n < len(ids) {
			ids = ids[:n]
			break
		}
		ids = make([]uint32, 2*len(ids))
	}
	paths, own, seen := map[string]bool{}, map[string]bool{}, map[string]bool{}
	defer includeSelf(paths, own)
	for _, id := range ids {
		if ctx.Err() != nil {
			return nil, 0, ctx.Err()
		}
		path := image(id)
		self := id == uint32(os.Getpid())
		if path == "" || seen[path] && !self {
			continue
		}
		seen[path] = true
		// The scan has every name as the disk spells it.
		if real, err := filepath.EvalSymlinks(path); err == nil {
			path = real
		}
		if self {
			mark(own, path)
		} else {
			mark(paths, path)
		}
	}
	return paths, 0, nil
}

// image is the file a process was started from, or "" if nobody may know.
func image(id uint32) string {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, id)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	name := make([]uint16, windows.MAX_LONG_PATH)
	size := uint32(len(name))
	if windows.QueryFullProcessImageName(h, 0, &name[0], &size) != nil {
		return ""
	}
	return windows.UTF16ToString(name[:size])
}

func init() {
	inUse = func(ctx context.Context, dir string) error {
		file, err := check.Running(ctx, dir)
		if err != nil || file == "" {
			return err
		}
		if rel, err := filepath.Rel(dir, file); err == nil {
			file = rel
		}
		return fmt.Errorf("正被占用 \"%s\"", file)
	}
}
