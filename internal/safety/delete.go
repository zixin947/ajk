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
	"strings"
	"time"

	"github.com/zixin947/ajk/internal/safety/check"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/trash"
)

// Windows can rename a folder containing a running program. Only Windows
// installs this additional check before and after staging.
var inUse func(ctx context.Context, dir string) error

const RecoveryChanged = "恢复依据已变化或不可读，请重新扫描并重新确认"

var isolateTree func(context.Context, Policy, scan.Item, *Result, func(Result) error, func(*os.Root, string) error) error

type Result struct {
	TreeLock    *scan.TreeLock  `json:"treeLock,omitempty"`
	Tool        string          `json:"tool,omitempty"`
	Unresolved  bool            `json:"-"`
	Skipped     bool            `json:"skipped,omitempty"`
	Warning     string          `json:"warning,omitempty"`
	Bytes       int64           `json:"bytes"`
	Mode        scan.DeleteMode `json:"mode"`
	TrashPath   string          `json:"trashPath,omitempty"`
	StagingPath string          `json:"stagingPath,omitempty"`
	Error       string          `json:"error,omitempty"`
}

func (p Policy) Delete(ctx context.Context, item scan.Item) Result {
	// Immediate callers have no confirmation plan. Bind their evidence now.
	if item.Kind == scan.Dependency && item.RestoreProof == "" {
		item.RestoreProof = item.RecoveryProof()
	}
	return p.apply(ctx, item, (*os.Root).RemoveAll)
}

func (p Policy) apply(ctx context.Context, item scan.Item, remove func(*os.Root, string) error) Result {
	return p.applyBatch(ctx, item, remove, nil, func(Result) error { return nil })
}

// Only the macOS implementation may unlink the entries of a verified
// Homebrew download list. Never pass them to recursive directory deletion.
var unlinkBrew func(context.Context, Policy, scan.Item, func(Result) error) Result

func (p Policy) applyBatch(ctx context.Context, item scan.Item, remove func(*os.Root, string) error, b *Batch, before func(Result) error) Result {
	result := Result{Tool: item.Tool, Mode: item.DeleteMode}
	fail := func(err error) Result { result.Error = err.Error(); return result }
	if scan.HeldItem(p.Home, item) {
		return fail(errors.New("应用数据、验证或恢复目录，保留"))
	}
	if item.Tool == "brew" && item.Kind == scan.ToolCache {
		if unlinkBrew == nil || !item.BrewDownloads(p.Home) {
			return fail(errors.New("缓存路径异常"))
		}
		return unlinkBrew(ctx, p, item, before)
	}
	if item.Kind == scan.ToolCache && !item.DirectCleanup() {
		ins := NewInspector(ctx, p)
		result.Warning = ins.Warning
		if reason := ins.Inspect(ctx, item); reason != "" {
			result.Skipped = reason == errToolBusy.Error() || reason == errJobUnknown.Error() || reason == errUVBusy.Error() || strings.HasPrefix(item.Tool, "npx") && (reason == "正被占用" || reason == "占用状态未知")
			return fail(errors.New(reason))
		}
		// go-mod is walked in owner after the path query, immediately
		// before the final job and fingerprint checks.
		if runtime.GOOS != "darwin" || item.Tool != "go-mod" {
			if err := inspectTree(ctx, item); err != nil {
				return fail(err)
			}
		}
		if e := before(result); e != nil {
			return fail(e)
		}
		n, err := owner(ctx, p.Home, item)
		result.Skipped = errors.Is(err, scan.ErrBunChanged) || errors.Is(err, errToolBusy) || errors.Is(err, errJobUnknown) || errors.Is(err, errUVBusy) || errors.Is(err, errNpxBusy)
		if err != nil {
			return fail(err)
		}
		result.Bytes = n
		return result
	}
	if item.WorkspaceState != "" && (!item.Unlockable || !item.MayUnlock()) || scan.IsRecord(item) || item.Kind == scan.AgentFile {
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
				if child.DeleteMode != item.DeleteMode || child.Head != item.Head || child.Branch != item.Branch {
					return fail(errors.New("工作树状态已变化"))
				}
				if item.DeleteMode == scan.Trash {
					item.Size = child.Size
				}
				found = true
			}
			if scan.TrackedBuild(ctx, item, child) {
				continue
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
		if item.DeleteMode == scan.Trash {
			if runtime.GOOS != "darwin" || item.Unattended || !item.InteractiveOnly || item.WorkspaceState != "" {
				return fail(errors.New("只能手动移入废纸篓"))
			}
			lock, e := scan.NewTreeLock(ctx, item)
			if e != nil {
				return fail(e)
			}
			result.TreeLock = lock
			acquired := false
			moved := moveRecorded(item, &result, before, func() error {
				if err := verify(item); err != nil {
					return err
				}
				if err := inspectTree(ctx, item); err != nil {
					return err
				}
				fresh := scan.RunWithDiscovery(p.Home, cfg, []string{item.Path}, false)
				if len(fresh.Warnings) != 0 {
					return errors.New("工作树复查不完整")
				}
				ins := NewInspector(ctx, p)
				ins.Items = fresh.Items
				for _, v := range fresh.Items {
					if v.Path == item.Path && v.Kind == scan.Worktree && v.DeleteMode == scan.Trash && v.Head == item.Head && v.Branch == item.Branch && v.Fingerprint == item.Fingerprint && v.Notice == item.Notice {
						if reason := ins.Inspect(ctx, v); reason != "" {
							return errors.New(reason)
						}
						if e := lock.Acquire(ctx); e != nil {
							return e
						}
						acquired = true
						return lock.Check(ctx, item.Path)
					}
				}
				return errors.New("工作树内容或活动已变化")
			})
			if acquired {
				if moved.Error != "" {
					if e := lock.Release(context.WithoutCancel(ctx)); e != nil {
						moved.Error += "；解锁失败：" + e.Error()
					}
				} else if e := lock.RememberTrash(moved.TrashPath, item.Fingerprint); e != nil {
					moved.Warning = "保留工作树锁，清空后需手动核验：" + e.Error()
				}
			}
			return moved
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
		if runtime.GOOS != "windows" && isolateTree == nil {
			if e := before(result); e != nil {
				return fail(e)
			}
		}
		// The journal callback and lock recovery can run after the first
		// worktree check. An ignored child can change without touching the
		// worktree root, so check its contents again before handing it to Git.
		children := append(current.Items[:len(current.Items):len(current.Items)], current.WorktreeArtifacts...)
		recheckChildren := func() error {
			if runtime.GOOS == "darwin" {
				for _, child := range children {
					if child.PersonalFiles() != nil || child.Kind.BuildLike() {
						if err := verify(child); err != nil {
							return err
						}
						if err := inspectTree(ctx, child); err != nil {
							return err
						}
					}
				}
			}
			return ctx.Err()
		}
		if err := recheckChildren(); err != nil {
			return fail(err)
		}
		if err := scan.RemoveWorktree(ctx, p.Home, item, func() error {
			ins := NewInspector(ctx, p)
			if ins.Incomplete() || ins.Occupied(item.Path) {
				return errors.New("工作区正在使用或占用状态未知")
			}
			return recheckChildren()
		}, func(v scan.Item) error { return isolateTree(ctx, p, v, &result, before, remove) }); err != nil {
			return fail(err)
		}
		result.Bytes = item.Size.Estimate()
		return result
	}
	switch item.DeleteMode {
	case scan.Permanent:
		if !item.Rebuildable || (!item.Kind.BuildLike() && item.Kind != scan.Dependency && !item.DirectCleanup()) {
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
		if runtime.GOOS == "darwin" && errors.Is(err, os.ErrNotExist) {
			result.Skipped = true
			return fail(errors.New("已经不在了"))
		}
		return fail(err)
	}
	if err := verify(item); err != nil {
		if !item.ReviewedAt.IsZero() {
			result.Skipped = true
		}
		return fail(err)
	}
	if err := inspectTree(ctx, item); err != nil {
		if !item.ReviewedAt.IsZero() {
			result.Skipped = true
		}
		return fail(err)
	}
	if inUse != nil {
		if err := inUse(ctx, item.Path); err != nil {
			return fail(err)
		}
	}
	if item.Kind == scan.AgentVersion && item.Agent == "codex" && lockCodex != nil {
		unlock, e := lockCodex(item.Path)
		if e != nil {
			result.Skipped = true
			return fail(e)
		}
		defer unlock()
	}
	// Only cross-item reuse has a deadline. A slow fresh read is valid
	// for this item, but cannot be carried over to the next one.
	checkCurrent := func() error {
		for {
			var inspector *Inspector
			reused := false
			if item.Temporary() {
				inspector = NewProjectInspector(ctx, p, []scan.Item{item})
			} else if !item.ReviewedAt.IsZero() {
				var removed map[string]time.Time
				if b != nil {
					removed = b.afterRemoval
				}
				if !item.ProjectUnchanged(ctx, removed) {
					result.Skipped = true
					return errors.New(projectChanged)
				}
				inspector = NewProjectInspector(ctx, p, []scan.Item{item})
				if inspector.ProjectBusy(item) {
					result.Skipped = true
					return errors.New("项目正在使用")
				}
			} else {
				inspector, reused = b.occupancy(ctx, p)
			}
			result.Warning = inspector.Warning
			reason := inspector.Inspect(ctx, item)
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := verify(item); err != nil {
				if !item.ReviewedAt.IsZero() {
					result.Skipped = true
				}
				return err
			}
			if reused && b.expired() {
				continue
			}
			if reason != "" {
				if !item.ReviewedAt.IsZero() {
					result.Skipped = true
				}
				return errors.New(reason)
			}
			return nil
		}
	}
	checkMove := func() error {
		err := checkCurrent()
		if item.DirectCleanup() {
			if err == nil {
				err = agentRecheck(ctx, p.Home, item, "")
			}
			if err != nil {
				result.Skipped = true
			}
			return err
		}
		if !item.RecoveryMatches(item.Path) {
			result.Skipped = true
			return errors.New(RecoveryChanged)
		}
		if err != nil {
			return err
		}
		if !item.ReviewedAt.IsZero() || item.DeleteMode == scan.Trash && item.PersonalFiles() != nil {
			if err := inspectTree(ctx, item); err != nil {
				result.Skipped = true
				return err
			}
		}
		if item.TempRemainder() && item.DeleteMode == scan.Trash {
			// The whole-tree check can take minutes. Refresh occupancy immediately
			// before the move. Reports and databases are warnings for this row.
			current := NewProjectInspector(ctx, p, []scan.Item{item})
			if why := current.TempBusy(item); why != "" {
				return errors.New(why)
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return verify(item)
		}
		if item.ChecksRootFiles() {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := inspectRootFiles(ctx, item); err != nil {
				result.Skipped = true
				return err
			}
			return verify(item)
		}
		return nil
	}
	if item.DeleteMode == scan.Trash {
		if err := checkCurrent(); err != nil {
			return fail(err)
		}
		return moveRecorded(item, &result, before, checkMove)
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
		if err := checkMove(); err != nil {
			return fail(err)
		}
		rename := (*os.Root).Rename
		if b != nil && b.rename != nil {
			rename = b.rename
		}
		if err := rename(root, name, stage); err != nil {
			return fail(fmt.Errorf("暂存失败，可能被占用: %w", err))
		}
		result.StagingPath = filepath.Join(parent, stage)
		staged := item
		staged.Path = result.StagingPath
		// Keep the original intent open if its path no longer identifies
		// the staged directory. Never present an unrelated path as recoverable.
		stageFailure := func(cause error) Result {
			if err := sameStage(root, stage, staged); err != nil {
				result.Unresolved = true
				result.StagingPath = ""
				return fail(errors.New("暂存位置无法核实，原路径可能已失效，请检查项目目录是否已移动"))
			}
			return fail(cause)
		}
		if item.DirectCleanup() {
			if err := sameStage(root, stage, staged); err != nil {
				return stageFailure(err)
			}
			if err := agentRecheck(ctx, p.Home, item, staged.Path); err != nil {
				if checkErr := sameStage(root, stage, staged); checkErr != nil {
					return stageFailure(checkErr)
				}
				if restoreErr := restoreStage(root, stage, name); restoreErr != nil {
					return stageFailure(fmt.Errorf("%w；无法恢复原名：%v", err, restoreErr))
				}
				result.StagingPath = ""
				result.Skipped = true
				return fail(err)
			}
		}
		recheckTree := item.Temporary() || !item.ReviewedAt.IsZero() || item.PersonalFiles() != nil
		if item.ChecksRootFiles() || recheckTree {
			if err := sameStage(root, stage, staged); err != nil {
				return stageFailure(err)
			}
			var reason error
			if item.Temporary() {
				reason = item.CheckTemp(ctx, staged.Path)
				if reason == nil {
					current := NewProjectInspector(ctx, p, []scan.Item{item})
					if current.Incomplete() || current.ProjectBusy(item) || current.paths[staged.Path] || current.paths[item.TempSession()] {
						reason = errors.New("临时目录正在使用或占用未知")
					}
				}
			} else if recheckTree {
				reason = inspectTree(ctx, staged)
			} else {
				reason = inspectRootFiles(ctx, staged)
			}
			if reason == nil && !item.RecoveryMatches(staged.Path) {
				reason = errors.New(RecoveryChanged)
			}
			if reason == nil {
				reason = verifyRoot(staged, true)
			}
			if reason != nil {
				if err := sameStage(root, stage, staged); err != nil {
					return stageFailure(err)
				}
				if err := restoreStage(root, stage, name); err != nil {
					return stageFailure(fmt.Errorf("%s，暂存目录无法改回原名：%w", reason, err))
				}
				result.StagingPath = ""
				result.Skipped = true
				return fail(reason)
			}
		} else if err := verifyRoot(staged, true); err != nil {
			return stageFailure(err)
		}
		if inUse != nil {
			// One may have started since. From here on none can.
			if reason := inUse(ctx, staged.Path); reason != nil {
				if err := sameStage(root, stage, staged); err != nil {
					return stageFailure(err)
				}
				if err := restoreStage(root, stage, name); err != nil {
					return stageFailure(fmt.Errorf("%w，暂存目录无法改回原名：%v", reason, err))
				}
				result.StagingPath = ""
				return fail(reason)
			}
			if err := verifyRoot(staged, true); err != nil {
				return stageFailure(err)
			}
		}
		if err := remove(root, stage); err != nil {
			return stageFailure(fmt.Errorf("暂存目录清理不完整: %w", err))
		}
		result.StagingPath = ""
	}
	result.Bytes = item.MovedBytes()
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

// Check identity separately so a changed environment marker can still be
// rolled back. Actual deletion always requires the full verify above.
func sameStage(root *os.Root, name string, item scan.Item) error {
	fp, err := check.Capture(item.Path)
	if err != nil {
		return err
	}
	local, err := root.Lstat(name)
	if err != nil {
		return err
	}
	actual, err := os.Lstat(item.Path)
	if err != nil {
		return err
	}
	if (!local.IsDir() && !(item.Kind == scan.AgentVersion && local.Mode().IsRegular())) || !os.SameFile(local, actual) || fp.Device != item.Fingerprint.Device || fp.Inode != item.Fingerprint.Inode {
		return errors.New("暂存目录身份已变化")
	}
	return nil
}

// Both whole-folder operations journal the destination before the final check.
func moveRecorded(item scan.Item, result *Result, before func(Result) error, checkMove func() error) Result {
	dest, err := trash.MoveRecorded(item.Path, func(dest string) error {
		pending := *result
		pending.TrashPath = dest
		if e := before(pending); e != nil {
			return e
		}
		return checkMove()
	})
	if err != nil {
		result.Error = err.Error()
		return *result
	}
	result.TrashPath = dest
	result.Bytes = item.MovedBytes()
	return *result
}
