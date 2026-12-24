package safety

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"github.com/zixin947/ajk/internal/appdir"
	"os"
	"path/filepath"
	"runtime"

	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/trash"
)

type Result struct {
	Skipped     bool            `json:"skipped,omitempty"`
	Warning     string          `json:"warning,omitempty"`
	Bytes       int64           `json:"bytes"`
	Mode        scan.DeleteMode `json:"mode"`
	TrashPath   string          `json:"trashPath,omitempty"`
	StagingPath string          `json:"stagingPath,omitempty"`
	Error       string          `json:"error,omitempty"`
}

func (p Policy) Delete(ctx context.Context, item scan.Item) Result {
	return p.apply(ctx, item, (*os.Root).RemoveAll)
}

func (p Policy) apply(ctx context.Context, item scan.Item, remove func(*os.Root, string) error) Result {
	return p.applyBatch(ctx, item, remove, nil, func(Result) error { return nil })
}
func (p Policy) applyBatch(ctx context.Context, item scan.Item, remove func(*os.Root, string) error, b *Batch, before func(Result) error) Result {
	result := Result{Mode: item.DeleteMode}
	fail := func(err error) Result { result.Error = err.Error(); return result }
	if item.Kind == scan.ToolCache {
		ins := NewInspector(ctx, p)
		result.Warning = ins.Warning
		if reason := ins.Inspect(ctx, item); reason != "" {
			return fail(errors.New(reason))
		}
		if err := inspectTree(ctx, item); err != nil {
			return fail(err)
		}
		if e := before(result); e != nil {
			return fail(e)
		}
		n, err := owner(ctx, p.Home, item)
		if err != nil {
			return fail(err)
		}
		result.Bytes = n
		return result
	}
	if scan.IsRecord(item) || item.Kind == scan.AgentFile {
		return fail(errors.New("仅报告项不可删除"))
	}
	if item.Kind == scan.Worktree {
		if err := p.validateItem(item); err != nil {
			return fail(err)
		}
		if err := verify(item); err != nil {
			return fail(err)
		}
		if err := inspectTree(ctx, item); err != nil {
			return fail(err)
		}
		paths, err := appdir.Resolve()
		if err != nil {
			return fail(err)
		}
		cfg, err := paths.ReadConfig()
		if err != nil {
			return fail(err)
		}
		if scan.Protected(cfg.Protect, item) {
			return fail(errors.New("白名单"))
		}
		current := scan.RunWithDiscovery(p.Home, cfg, []string{item.Path}, false)
		inspector := NewInspector(ctx, p)
		result.Warning = inspector.Warning
		found := false
		for _, child := range current.Items {
			if child.Path == item.Path && child.Kind == scan.Worktree {
				found = true
			}
			if reason := inspector.Inspect(ctx, child); reason != "" {
				return fail(errors.New(reason))
			}
		}
		if !found || len(current.Warnings) > 0 {
			return fail(errors.New("工作树复查不完整"))
		}
		if reason := inspector.Inspect(ctx, item); reason != "" {
			return fail(errors.New(reason))
		}
		if runtime.GOOS == "windows" {
			var err error
			result.StagingPath, err = probeRename(item.Path, func(src, dst string) error {
				if src == item.Path {
					pending := result
					pending.StagingPath = dst
					if e := before(pending); e != nil {
						return e
					}
				}
				return os.Rename(src, dst)
			})
			if err != nil {
				return fail(err)
			}
		}
		if runtime.GOOS != "windows" {
			if e := before(result); e != nil {
				return fail(e)
			}
		}
		if err := scan.RemoveWorktree(ctx, p.Home, item); err != nil {
			return fail(err)
		}
		result.Bytes = item.Size.Estimate()
		return result
	}
	switch item.DeleteMode {
	case scan.Permanent:
		if !item.Rebuildable || (!item.Kind.BuildLike() && item.Kind != scan.Dependency) {
			return fail(errors.New("禁止直接删除"))
		}
	case scan.Trash:
		if !item.Kind.BuildLike() && item.Kind != scan.Dependency {
			return fail(errors.New("不允许移入回收站"))
		}
	default:
		return fail(errors.New("不支持的清理方式"))
	}
	if err := p.validateItem(item); err != nil {
		return fail(err)
	}
	if err := verify(item); err != nil {
		return fail(err)
	}
	if err := inspectTree(ctx, item); err != nil {
		return fail(err)
	}
	// Only cross-item reuse has a deadline. A slow fresh read is valid
	// for this item, but cannot be carried over to the next one.
	checkCurrent := func() error {
		for {
			inspector, reused := b.occupancy(ctx, p)
			result.Warning = inspector.Warning
			reason := inspector.Inspect(ctx, item)
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := verify(item); err != nil {
				return err
			}
			if reused && b.expired() {
				continue
			}
			if reason != "" {
				return errors.New(reason)
			}
			return nil
		}
	}
	if item.DeleteMode == scan.Trash {
		if err := checkCurrent(); err != nil {
			return fail(err)
		}
		dest, err := trash.MoveRecorded(item.Path, func(dest string) error {
			pending := result
			pending.TrashPath = dest
			if e := before(pending); e != nil {
				return e
			}
			return checkCurrent()
		})
		if err != nil {
			return fail(err)
		}
		result.TrashPath = dest
	} else {
		parent := filepath.Dir(item.Path)
		root, err := os.OpenRoot(parent)
		if err != nil {
			return fail(err)
		}
		defer root.Close()
		name := filepath.Base(item.Path)
		stage := "." + name + ".ajk-deleting-" + rand.Text()
		if err := ctx.Err(); err != nil {
			return fail(err)
		}
		pending := result
		pending.StagingPath = filepath.Join(parent, stage)
		if e := before(pending); e != nil {
			return fail(e)
		}
		if err := checkCurrent(); err != nil {
			return fail(err)
		}
		if err := root.Rename(name, stage); err != nil {
			return fail(fmt.Errorf("暂存失败，可能被占用: %w", err))
		}
		result.StagingPath = filepath.Join(parent, stage)
		staged := item
		staged.Path = result.StagingPath
		if err := verify(staged); err != nil {
			return fail(err)
		}
		if err := remove(root, stage); err != nil {
			return fail(fmt.Errorf("暂存目录清理不完整: %w", err))
		}
		result.StagingPath = ""
	}
	result.Bytes = item.Size.Estimate()
	return result
}

func probeRename(path string, rename func(string, string) error) (string, error) {
	tmp := filepath.Join(filepath.Dir(path), ".ajk-probe-"+rand.Text())
	if err := rename(path, tmp); err != nil {
		return "", fmt.Errorf("可能被占用: %w", err)
	}
	if err := rename(tmp, path); err != nil {
		return tmp, fmt.Errorf("改回失败，工作树位于 %q: %w", tmp, err)
	}
	return "", nil
}
