package clean

import (
	"errors"
	"github.com/zixin947/ajk/internal/appdir"
	"os"
	"path/filepath"
)

func Lock(p appdir.Paths) (func(), error) {
	return acquire(p, "clean.lock")
}
func ScheduleLock(p appdir.Paths) (func(), error) { return acquire(p, "schedule.lock") }
func acquire(p appdir.Paths, name string) (func(), error) {
	if e := os.MkdirAll(p.State, 0700); e != nil {
		return nil, e
	}
	f, e := os.OpenFile(filepath.Join(p.State, name), os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return nil, e
	}
	if tryLock(f) != nil {
		f.Close()
		return nil, errors.New("正在扫描或清理")
	}
	return func() { f.Close() }, nil
}

// UsageLock is independent of the cleanup and scheduling locks.
func UsageLock(p appdir.Paths) (func(), error) { return acquire(p, "usage.lock") }

func GrowthLock(p appdir.Paths) (func(), error) { return acquire(p, "agent-notices.lock") }
