package safety

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"golang.org/x/sys/unix"
)

func init() { unlinkBrew = cleanBrew }

// Open each directory without following its last component. Pin its identity
// before doing anything with the contents. No unlink accepts directories.
func pinnedBrewDir(parent int, name string, want os.FileInfo) (*os.File, error) {
	fd, err := unix.Openat(parent, name, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), name)
	info, err := f.Stat()
	if err != nil || !os.SameFile(info, want) {
		f.Close()
		return nil, scan.ErrBrewChanged
	}
	return f, nil
}

func brewEntryMatches(dir *os.File, entry scan.BrewEntry) bool {
	if dir == nil {
		return false
	}
	name := entry.Info.Name()
	if name == "." || name == ".." || name != filepath.Base(name) {
		return false
	}
	var now unix.Stat_t
	if unix.Fstatat(int(dir.Fd()), name, &now, unix.AT_SYMLINK_NOFOLLOW) != nil {
		return false
	}
	old := entry.Info.Sys().(*syscall.Stat_t)
	return old.Dev == now.Dev && old.Ino == now.Ino && old.Size == now.Size && old.Mode == now.Mode &&
		old.Mtimespec.Sec == now.Mtim.Sec && old.Mtimespec.Nsec == now.Mtim.Nsec &&
		old.Ctimespec.Sec == now.Ctim.Sec && old.Ctimespec.Nsec == now.Ctim.Nsec
}

func cleanBrew(ctx context.Context, p Policy, item scan.Item, before func(Result) error) Result {
	r := Result{Tool: item.Tool, Mode: item.DeleteMode}
	removed := 0
	stop := func(err error) Result {
		r.Skipped = removed == 0
		r.Error = err.Error()
		if removed > 0 {
			r.Error = "部分 Homebrew 下载件已移除，剩余项目请重新扫描"
		}
		return r
	}
	// Journal the intent before the final live checks. Nothing is open
	// under downloads yet, so the occupancy snapshot cannot see our own fd.
	if err := before(r); err != nil {
		return stop(err)
	}
	// Check the exact list (including aliases) again, even if the folder
	// timestamp is unchanged. Never accept a path from a persisted snapshot.
	list, err := item.RecheckBrew(ctx, p.Home)
	if err != nil {
		return stop(err)
	}
	paths, err := appdir.Resolve()
	if err != nil {
		return stop(err)
	}
	cfg, err := paths.ReadConfig()
	if err != nil {
		return stop(err)
	}
	if scan.Protected(cfg.Protect, item) || scan.Protected(appdir.Protection{Paths: []string{paths.Config, paths.State}}, item) {
		return stop(errors.New("白名单"))
	}
	ins := NewInspector(ctx, p)
	r.Warning = ins.Warning
	if why := ins.Inspect(ctx, item); why != "" {
		return stop(errors.New(why))
	}
	root, err := pinnedBrewDir(unix.AT_FDCWD, filepath.Dir(item.Path), list.Root)
	if err != nil {
		return stop(err)
	}
	defer root.Close()
	dirs := map[string]*os.File{".": root}
	for _, d := range []struct {
		name string
		info os.FileInfo
	}{{"downloads", list.Downloads}, {"Cask", list.Cask}} {
		if d.info == nil {
			continue
		}
		file, err := pinnedBrewDir(int(root.Fd()), d.name, d.info)
		if err != nil {
			return stop(err)
		}
		defer file.Close()
		dirs[d.name] = file
	}
	// First verify the entire batch, then recheck each individual entry just
	// before unlink. A new file is never reached, even during a concurrent fetch.
	for _, entry := range list.Entries {
		if !brewEntryMatches(dirs[entry.Dir], entry) {
			return stop(scan.ErrBrewChanged)
		}
	}
	if err := toolJob(ctx, item); err != nil {
		return stop(err)
	}
	for _, entry := range list.Entries {
		if err := ctx.Err(); err != nil {
			return stop(err)
		}
		dir := dirs[entry.Dir]
		if !brewEntryMatches(dir, entry) {
			return stop(scan.ErrBrewChanged)
		}
		if err := unix.Unlinkat(int(dir.Fd()), entry.Info.Name(), 0); err != nil {
			return stop(err)
		}
		removed++
	}
	r.Bytes = item.Size.Estimate()
	return r
}
