package safety

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"

	"github.com/zixin947/ajk/internal/scan"
	"golang.org/x/sys/unix"
)

func init() { isolateTree = stageCheckout }

func stageCheckout(ctx context.Context, p Policy, item scan.Item, result *Result, before func(Result) error, remove func(*os.Root, string) error) (err error) {
	l, e := scan.NewTreeLock(ctx, item)
	if e != nil {
		return e
	}
	stage := filepath.Join(filepath.Dir(item.Path), ".ajk-deleting-"+rand.Text())
	pending := *result
	pending.StagingPath = stage
	pending.TreeLock = l
	if e = before(pending); e != nil {
		return e
	}
	if e = l.Acquire(ctx); e != nil {
		return e
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, l.Release(context.WithoutCancel(ctx)))
		}
	}()
	rename := func(src, dst string) error { return unix.RenamexNp(src, dst, unix.RENAME_EXCL) }
	if e = rename(item.Path, stage); e != nil {
		return e
	}
	result.StagingPath = stage
	staged := item
	staged.Path = stage
	rollback := stage
	defer func() {
		if err != nil && rollback != "" {
			if e := rename(rollback, item.Path); e != nil {
				result.StagingPath = rollback
				err = errors.Join(err, e)
			} else if rollback == stage {
				result.StagingPath = ""
			}
		}
	}()
	if e = verifyRoot(staged, true); e != nil {
		return e
	}
	if e = inspectTree(ctx, staged); e != nil {
		return e
	}
	if e = l.CheckIsolated(ctx, staged); e != nil {
		return e
	}
	root, e := os.OpenRoot(filepath.Dir(stage))
	if e != nil {
		return e
	}
	defer root.Close()
	// Keep a same-volume snapshot for rollback even after a partial unlink.
	backup := stage + ".rollback"
	if e = unix.Clonefile(stage, backup, unix.CLONE_NOFOLLOW); e != nil {
		return e
	}
	defer func() {
		if rollback != backup {
			if e := os.RemoveAll(backup); e != nil {
				result.StagingPath = backup
				result.Warning = e.Error()
			}
		}
	}()
	if e = l.CheckIsolated(ctx, staged); e != nil {
		return e
	}
	if e = inspectTree(ctx, staged); e != nil {
		return e
	}
	ins := NewInspector(ctx, p)
	if ins.Incomplete() || ins.Occupied(stage) || ins.Occupied(item.Path) {
		return errors.New("隔离工作区占用或未知")
	}
	if _, e = os.Lstat(item.Path); !os.IsNotExist(e) {
		return errors.New("原路径被重新占用")
	}
	if e = verifyRoot(staged, true); e != nil {
		return e
	}
	// Repeat the content check after the process snapshot, immediately before retirement.
	if e = l.CheckIsolated(ctx, staged); e != nil {
		return e
	}
	if e = inspectTree(ctx, staged); e != nil {
		return e
	}
	if e = ctx.Err(); e != nil {
		return e
	}
	retired := filepath.Join(l.Main, ".git", filepath.Base(stage))
	if e = rename(l.Meta, retired); e != nil {
		return e
	}
	if e = remove(root, filepath.Base(stage)); e != nil {
		rollback = backup
		return errors.Join(e, rename(retired, l.Meta))
	}
	rollback = ""
	result.StagingPath = ""
	if e = os.RemoveAll(retired); e != nil {
		result.Warning = "工作树已移除，登记残留：" + retired
		result.StagingPath = retired
	}
	return nil
}
