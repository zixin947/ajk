package safety

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
)

// Tests narrow the process list without mocking cwd or file descriptors.
var procEntries = func() ([]os.DirEntry, error) { return os.ReadDir("/proc") }

func openPaths(ctx context.Context) (map[string]bool, error) {
	entries, err := procEntries()
	if err != nil {
		return nil, err
	}
	paths := map[string]bool{}
	for _, entry := range entries {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if _, err := strconv.Atoi(entry.Name()); err != nil {
			continue
		}
		info, err := entry.Info()
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if info.Sys().(*syscall.Stat_t).Uid != uint32(os.Getuid()) {
			continue
		}
		base := filepath.Join("/proc", entry.Name())
		cwd, err := os.Readlink(filepath.Join(base, "cwd"))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		mark(paths, cwd)
		fds, err := os.ReadDir(filepath.Join(base, "fd"))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, fd := range fds {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			path, err := os.Readlink(filepath.Join(base, "fd", fd.Name()))
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				return nil, err
			}
			mark(paths, path)
		}
	}
	return paths, nil
}
