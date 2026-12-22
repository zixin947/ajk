package safety

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/trash"
)

type Result struct {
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
	result := Result{Mode: item.DeleteMode}
	fail := func(err error) Result { result.Error = err.Error(); return result }
	if item.Kind == scan.Worktree {
		if err := p.Validate(item.Path); err != nil {
			return fail(err)
		}
		if err := verify(item); err != nil {
			return fail(err)
		}
		if err := inspectTree(ctx, item); err != nil {
			return fail(err)
		}
		if reason := NewInspector(ctx, p).Inspect(ctx, item); reason != "" {
			return fail(errors.New(reason))
		}
		if err := scan.RemoveWorktree(ctx, p.Home, item); err != nil {
			return fail(err)
		}
		result.Bytes = item.Size.Bytes
		return result
	}
	switch item.DeleteMode {
	case scan.Permanent:
		if !item.Rebuildable || (item.Kind != scan.Build && item.Kind != scan.Dependency) {
			return fail(errors.New("禁止直接删除"))
		}
	case scan.Trash:
		if item.Kind != scan.AgentLog && item.Kind != scan.AgentSession && item.Kind != scan.Build && item.Kind != scan.Dependency {
			return fail(errors.New("不允许移入回收站"))
		}
	default:
		return fail(errors.New("不支持的清理方式"))
	}
	if err := p.Validate(item.Path); err != nil {
		return fail(err)
	}
	if err := verify(item); err != nil {
		return fail(err)
	}
	if err := inspectTree(ctx, item); err != nil {
		return fail(err)
	}
	inspector := NewInspector(ctx, p)
	result.Warning = inspector.Warning
	if reason := inspector.Inspect(ctx, item); reason != "" {
		return fail(errors.New(reason))
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	if err := verify(item); err != nil {
		return fail(err)
	}
	if item.DeleteMode == scan.Trash {
		dest, err := trash.Move(item.Path)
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
	result.Bytes = item.Size.Bytes
	return result
}
