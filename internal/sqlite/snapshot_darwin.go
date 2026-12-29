// Package sqlite reads only project paths and activity metadata.
package sqlite

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

var (
	ErrRecentWAL = errors.New("近期 SQLite WAL 无法核实")
	unavailable  = errors.New("项目元数据不可读")
	cloneFile    = unix.Clonefile
)

func tempRoot() string {
	return filepath.Join(os.TempDir(), fmt.Sprintf("ajk-sqlite-%d", os.Getuid()))
}

func private(dir string) bool {
	f, e := os.Lstat(dir)
	return e == nil && f.IsDir() && f.Mode().Perm() == 0700 && int(f.Sys().(*syscall.Stat_t).Uid) == os.Getuid()
}

// Only touch known files in an abandoned private workspace. An exclusive
// directory lock lives until the reader closes or its process exits.
func lock(dir string) *os.File {
	if !private(dir) {
		return nil
	}
	f, e := os.OpenFile(dir, os.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW, 0)
	if e != nil {
		return nil
	}
	if unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB) != nil {
		f.Close()
		return nil
	}
	return f
}
func discard(dir *os.File) {
	defer dir.Close()
	for _, name := range []string{"state", "state-wal", "state-shm", "state-journal"} {
		_ = unix.Unlinkat(int(dir.Fd()), name, 0)
	}
	_ = os.Remove(dir.Name())
}

func Cleanup() {
	root := tempRoot()
	if !private(root) {
		return
	}
	entries, _ := os.ReadDir(root)
	for _, d := range entries {
		if d.IsDir() && strings.HasPrefix(d.Name(), "read-") {
			if f := lock(filepath.Join(root, d.Name())); f != nil {
				discard(f)
			}
		}
	}
}

type stamp struct {
	device            int32
	inode             uint64
	size              int64
	modified, changed syscall.Timespec
}
type files struct{ db, wal, journal stamp }

func statFile(path string) (stamp, error) {
	st, e := os.Lstat(path)
	if os.IsNotExist(e) {
		return stamp{}, nil
	}
	if e != nil || !st.Mode().IsRegular() {
		return stamp{}, unavailable
	}
	s := st.Sys().(*syscall.Stat_t)
	return stamp{s.Dev, s.Ino, s.Size, s.Mtimespec, s.Ctimespec}, nil
}
func inspect(path string) (files, error) {
	wal, e := statFile(path + "-wal")
	f := files{wal: wal}
	if e != nil {
		return f, ErrRecentWAL
	}
	if f.db, e = statFile(path); e != nil {
		return f, e
	}
	if f.journal, e = statFile(path + "-journal"); e != nil || f.journal.size > 0 {
		return f, unavailable
	}
	return f, nil
}
func (f files) recent() bool {
	return f.wal.size > 0 && time.Since(time.Unix(f.wal.modified.Sec, f.wal.modified.Nsec)) <= 7*24*time.Hour
}

func clone(path string, before files) (*os.File, error) {
	root := tempRoot()
	if e := os.Mkdir(root, 0700); e != nil && !os.IsExist(e) || !private(root) {
		return nil, unavailable
	}
	dir, e := os.MkdirTemp(root, "read-")
	if e != nil {
		return nil, e
	}
	f := lock(dir)
	if f == nil {
		_ = os.Remove(dir)
		return nil, unavailable
	}
	for _, suffix := range []string{"", "-wal"} {
		if suffix != "" && before.wal.size == 0 {
			continue
		}
		dst := filepath.Join(dir, "state"+suffix)
		if e := cloneFile(path+suffix, dst, unix.CLONE_NOFOLLOW); e != nil {
			discard(f)
			return nil, e
		}
		if s, e := os.Lstat(dst); e != nil || !s.Mode().IsRegular() {
			discard(f)
			return nil, unavailable
		}
	}
	return f, nil
}

// Opening the live DB, even read-only, can create or modify -shm. Instead
// let SQLite reconstruct its index in a disposable APFS clone. Validate both
// names, identities, sizes, mtimes and ctimes across the two clone operations.
func (s *Source) read(ctx context.Context, path string, activity bool) (rows []row, err error) {
	dir := filepath.Dir(path)
	if real, e := filepath.EvalSymlinks(dir); os.IsNotExist(e) {
		return nil, nil
	} else if e != nil || real != dir {
		return nil, unavailable
	}
	recent := false
	defer func() {
		if err != nil && recent && !(errors.Is(err, ErrSchema) && len(rows) > 0) {
			if errors.Is(err, ErrSchema) || errors.Is(err, ErrLimit) {
				err = errors.Join(err, ErrRecentWAL)
			} else {
				err = ErrRecentWAL
			}
		}
	}()
	for range 3 {
		before, e := inspect(path)
		recent = recent || before.recent()
		if e != nil {
			return nil, e
		}
		if before.db.inode == 0 {
			if before.wal.size > 0 || recent {
				return nil, unavailable
			}
			return nil, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		tmp, cloneErr := clone(path, before)
		after, e := inspect(path)
		recent = recent || after.recent()
		if e != nil || before != after {
			if tmp != nil {
				discard(tmp)
			}
			continue
		}
		if cloneErr != nil {
			if recent {
				return nil, ErrRecentWAL
			}
			// Older WALs do not imply recent work. Keep the immutable fallback
			// for volumes without cloning support, never open live sidecars.
			rows, err = s.query(ctx, path, activity, true)
			again, e := inspect(path)
			recent = recent || again.recent()
			if e == nil && again == before {
				return rows, err
			}
			continue
		}
		local := filepath.Join(tmp.Name(), "state")
		rows, err = s.query(ctx, local, activity, before.wal.size == 0)
		if before.wal.size > 0 && (err == nil || errors.Is(err, ErrLimit) || errors.Is(err, ErrSchema)) && !indexed(local) {
			err = unavailable
		}
		if err != nil && !errors.Is(err, ErrLimit) && before.wal.size > 0 && !recent {
			rows, err = s.query(ctx, local, activity, true)
		}
		discard(tmp)
		return rows, err
	}
	return nil, unavailable
}

// SQLite can silently ignore a malformed WAL. The clone started without
// shared memory, so a populated wal-index is evidence of recovered frames.
func indexed(path string) bool {
	f, e := os.Open(path + "-shm")
	if e != nil {
		return false
	}
	defer f.Close()
	var header [20]byte
	_, err := f.ReadAt(header[:], 0)
	return err == nil && header[12] == 1 && (header[16] != 0 || header[17] != 0 || header[18] != 0 || header[19] != 0)
}
