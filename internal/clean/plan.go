package clean

import (
	"context"
	"errors"

	"fmt"
	"io"

	"path/filepath"
	"runtime"
	"slices"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/history"
	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/scan"
)

type Choice struct {
	scan.Item
	Included string         `json:"included,omitempty"`
	Selected bool           `json:"selected"`
	Result   *safety.Result `json:"result,omitempty"`
}

type Plan struct {
	PreviewBusy         bool           `json:"-"` // interactive CLI picker only, never an execution exemption
	PackageProgress     func(int, int) `json:"-"`
	OccupancyIncomplete bool           `json:"-"`
	history.Summary
	Branches     []scan.Branch `json:"branches"`
	Schema       int           `json:"schema"`
	DryRun       bool          `json:"dryRun"`
	Items        []Choice      `json:"items"`
	Protected    []scan.Item   `json:"protected"`
	Skipped      int           `json:"skipped"`
	PlannedBytes int64         `json:"plannedBytes"`
	Planned      int           `json:"planned"`
	Warnings     []string      `json:"warnings"`
	Error        string        `json:"error,omitempty"`
}

func (p *Plan) warn(w string) {
	if w != "" && !slices.Contains(p.Warnings, w) {
		p.Warnings = append(p.Warnings, w)
	}
}

func (p *Plan) Total() {
	p.Planned = 0
	p.PlannedBytes = 0
	separate := map[string]int64{}
	for _, c := range p.Items {
		if c.Selected && c.Temporary() && c.DeleteMode == scan.Permanent {
			separate[c.ActivityRoot] += c.Size.Estimate()
		}
	}
	for i := range p.Items {
		c := &p.Items[i]
		c.Included = ""
		if !c.Selected {
			continue
		}
		for _, w := range p.Items {
			if w.Selected && w.Kind == scan.Worktree && w.Path != c.Path {
				if rel, err := filepath.Rel(w.Path, c.Path); err == nil && filepath.IsLocal(rel) {
					c.Included = "随 worktree 一起删除"
					break
				}
			}
		}
		if c.TempRemainder() {
			n := max(0, c.MovedBytes()-separate[c.Path])
			c.Size.Bytes = n
			c.Size.Freeable = &n
		}
		if c.Included == "" {
			p.Planned++
			p.PlannedBytes += c.Size.Estimate()
		}
	}
	p.Skipped = len(p.Protected) + len(p.Items) - p.Planned
}

// SafeDefault is shared by unattended plans and the low-disk estimate.
// Call only after the same occupancy, protection and recovery checks.
func SafeDefault(item scan.Item) bool {
	if !item.DefaultSelected || item.Protected != "" || item.Kind == scan.Worktree {
		return false
	}
	if runtime.GOOS != "darwin" {
		return true
	}
	return !item.NoRecord && !item.InteractiveOnly && (item.Kind.BuildLike() || item.Kind == scan.Dependency && item.Restore != "none")
}

func (p *Plan) Prepare(ctx context.Context, paths appdir.Paths, home string, result scan.Result, ids map[string]bool, safe bool) error {
	p.Warnings = append([]string{}, result.Warnings...)
	policy := safety.Policy{Home: home, Roots: result.Roots}

	explicit := len(ids) > 0
	wanted := []scan.Item{}
	for _, item := range result.Items {
		if scan.IsRecord(item) {
			if ids[item.ID] {
				return fmt.Errorf("会话和日志只显示占用")
			}
			continue
		}
		if !explicit || ids[item.ID] {
			wanted = append(wanted, item)
			delete(ids, item.ID)
		}
	}
	inspector := safety.NewProjectInspector(ctx, policy, wanted)
	inspector.Items = result.Items
	p.warn(inspector.Warning)
	p.OccupancyIncomplete = inspector.Incomplete()
	if runtime.GOOS == "windows" && slices.ContainsFunc(result.Items, func(i scan.Item) bool { return i.Kind == scan.Worktree }) {
		p.warn("工作树删除时再检测占用")
	}
	reasons := inspector.InspectAll(ctx, wanted)
	for n, item := range wanted {
		if inspector.ProjectBusy(item) {
			item.DefaultSelected = false
		}
		item.ToolBusy = safety.BusyTool(item, reasons[n])
		item.Protected = reasons[n]
		if item.ToolBusy && p.PreviewBusy && !safe {
			item.Protected = ""
		}
		if scan.Protected(appdir.Protection{Paths: []string{paths.Config, paths.State}}, item) {
			item.ToolBusy = false
			item.Protected = "AJK 配置或历史"
		}
		if item.Kind == scan.Dependency && item.Protected == "" {
			if item.Restore == "none" {
				item.DefaultSelected = false
			}
			if !safe || item.DefaultSelected {
				item.RestoreProof, item.Protected = item.RecoveryEvidence()
			}
		}
		inspector.Attach(&item)
		if item.Protected != "" {
			item.DefaultSelected = false
			p.Protected = append(p.Protected, item)
			continue
		}
		if safe && !SafeDefault(item) {
			continue
		}
		item.Unattended = safe || item.Unattended
		p.Items = append(p.Items, Choice{Item: item, Selected: explicit || (item.Kind != scan.Worktree && item.DefaultSelected)})
	}
	if len(ids) > 0 {
		return fmt.Errorf("指定 ID 不在本次扫描结果中")
	}
	p.CheckSelectedPackages(ctx)
	p.Total()
	return nil
}

// GuardDefaults arms only project products the picker selected by default.
// An explicit ID, --safe and unattended plans don't use this opt-in.
func (p *Plan) GuardDefaults(since time.Time) {
	if runtime.GOOS != "darwin" {
		return
	}
	for n := range p.Items {
		c := &p.Items[n]
		if !c.Temporary() && c.Selected && c.DefaultSelected && (c.Kind.BuildLike() || c.Kind == scan.Dependency) {
			c.ReviewedAt = since
		}
	}
}

func (p *Plan) Execute(ctx context.Context, paths appdir.Paths, policy safety.Policy, out io.Writer, progress func(Choice)) error {
	unlock, e := Lock(paths)
	if e != nil {
		return e
	}
	defer unlock()
	return p.execute(ctx, paths, policy, out, progress, "")
}

// ExecuteLocked requires the caller to hold Lock for the entire run.
func (p *Plan) ExecuteLocked(ctx context.Context, paths appdir.Paths, policy safety.Policy, progress func(Choice)) error {
	return p.execute(ctx, paths, policy, io.Discard, progress, "")
}

// ExecuteAutoLocked shares execution with manual plans. Caller holds Lock throughout the rescan.
func (p *Plan) ExecuteAutoLocked(ctx context.Context, paths appdir.Paths, policy safety.Policy, scope string) error {
	if scope == "" {
		return fmt.Errorf("自动清理范围未知")
	}
	return p.execute(ctx, paths, policy, io.Discard, nil, scope)
}
func (p *Plan) orderOutputs() {
	// Temporary Node installations need both local and temporary npm archives
	// through the post-rename check. Keep all other rows in their prior order.
	slices.SortStableFunc(p.Items, func(a, b Choice) int {
		if a.TempRemainder() != b.TempRemainder() {
			if a.TempRemainder() {
				return 1
			}
			return -1
		}
		first := func(c Choice) bool {
			return c.Selected && c.Temporary() && c.TempKind == "node" && c.DeleteMode == scan.Permanent
		}
		if first(a) == first(b) {
			return 0
		}
		if first(a) {
			return -1
		}
		return 1
	})
	// The source checks need the matching .crate until staging is complete.
	cache := -1
	for n, c := range p.Items {
		if !c.Selected {
			continue
		}
		switch c.Tool {
		case "cargo-registry-cache":
			cache = n
		case "cargo-registry-src":
			if cache >= 0 {
				p.Items[cache], p.Items[n] = p.Items[n], p.Items[cache]
			}
		}
	}
	// Preserve MSBuild evidence until the sibling bin has been checked.
	objects := map[string]int{}
	for n, c := range p.Items {
		if c.Kind != scan.Build {
			continue
		}
		parent := filepath.Dir(c.Path)
		switch filepath.Base(c.Path) {
		case "obj":
			objects[parent] = n
		case "bin":
			if k, ok := objects[parent]; ok {
				p.Items[k], p.Items[n] = p.Items[n], p.Items[k]
			}
		}
	}
}

func (p *Plan) execute(ctx context.Context, paths appdir.Paths, policy safety.Policy, out io.Writer, progress func(Choice), scope string) (retErr error) {
	p.Trigger = "manual"
	if scope != "" {
		p.Trigger = "auto"
	}
	j, err := history.StartWithTrigger(paths.HistoryFile(), p.RunID, p.Trigger)
	if err != nil {
		return err
	}
	defer func() { retErr = errors.Join(retErr, j.Close()) }()
	p.orderOutputs()
	batch := policy.NewBatch()
	done := 0
	for i := range p.Items {
		c := &p.Items[i]
		if !c.Selected || c.Included != "" {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		cfg, err := paths.ReadConfig()
		if err != nil {
			return err
		}
		if scope != "" {
			c.StrictOccupancy = true
			c.Unattended = true
			eligible := c.Kind.BuildLike() || c.Kind == scan.Dependency && (c.Restore == "listed" || c.Restore == "locked")
			if cfg.Scope() != scope || !cfg.Preferences.AutoClean.Enabled || !c.DefaultSelected || c.InteractiveOnly || c.DeleteMode != scan.Permanent || !eligible {
				return fmt.Errorf("自动清理条件已变化")
			}
		}
		r := safety.Result{Mode: c.DeleteMode, Error: "白名单已更新"}
		event := history.Event{Tool: c.Tool, ProjectRoot: c.Project.Root, Kind: c.Kind, RestoreDir: c.RestoreDir, RestoreCommand: c.RestoreCommand, Type: "item", ID: c.ID, Path: c.Path, Result: &r}
		if runtime.GOOS == "darwin" && c.Kind != "branch" {
			planned := c.Size.Estimate()
			event.PlannedBytes = &planned
			event.Unestimated = c.Tool == "uv" || len(c.ExtraPaths) > 0
		}
		if c.Kind == "branch" {
			event.Repo = c.Path
			event.Branch = c.Branch
			event.Head = c.Head
		}
		if c.Kind != "branch" {
			event.Fingerprint = &c.Fingerprint
		}
		if c.Kind == scan.Worktree {
			event.Main = c.Project.Root
			event.Head = c.Head
			event.Branch = c.Branch
		}
		var writeErr error
		before := func(next safety.Result) error {
			intent := event
			intent.Pending = true
			next.Error = "操作未确认完成，请核对原路径和目标位置"
			intent.Result = &next
			writeErr = j.Write(intent)
			return writeErr
		}
		if c.Kind == "branch" {
			r.Error = "分支不在计划中"
			for _, b := range p.Branches {
				if b.ID == c.ID {
					if e := before(safety.Result{Mode: c.DeleteMode}); e != nil {
						return e
					}
					if e := b.Delete(ctx, cfg); e != nil {
						r.Error = e.Error()
					} else {
						r.Error = ""
					}
					break
				}
			}
		} else if why := c.CheckScope(policy.Home, cfg.Protect); why != "" {
			r.Skipped = true
			r.Error = why
		} else if !scan.Protected(cfg.Protect, c.Item) {
			if !c.RecoveryMatches(c.Path) {
				r.Skipped = true
				r.Error = safety.RecoveryChanged
			} else {
				r = batch.DeleteRecorded(ctx, c.Item, before)
				if c.Temporary() && c.DeleteMode == scan.Permanent && r.Error == "" && !r.Skipped {
					for j := i + 1; j < len(p.Items); j++ {
						if p.Items[j].Selected && p.Items[j].TempRemainder() {
							p.Items[j].TempRemoved(c.Item)
						}
					}
				}
				if writeErr != nil {
					return writeErr
				}
			}
		}
		if r.Skipped {
			p.Skipped++
		}
		if c.TempRemainder() && r.TrashPath != "" && r.Error == "" && !r.Skipped {
			for j := range p.Items[:i] {
				part := &p.Items[j]
				if part.Temporary() && part.ActivityRoot == c.Path && part.DeleteMode == scan.Permanent && part.Result != nil && (part.Result.Error != "" || part.Result.Skipped) {
					event.MovedIDs = append(event.MovedIDs, part.ID)
					part.Result.Error += history.MovedWithFolder
				}
			}
		}
		c.Result = &r
		p.Count(r)
		if progress != nil {
			progress(*c)
		}
		p.warn(r.Warning)
		status := "成功 " + formatSize(r.Bytes)
		if event.PlannedBytes != nil {
			estimate := formatSize(*event.PlannedBytes)
			if event.Unestimated {
				estimate = "未知"
			}
			status = fmt.Sprintf("预计 %s，清理后 %s", estimate, formatSize(r.Bytes))
			if r.Bytes == 0 {
				status += "（未量到净减少，可能仍被引用或已重新生成）"
			}
		}
		if r.Skipped {
			status = "跳过 " + r.Error
		} else if r.Error != "" {
			status = "失败 " + r.Error
		}
		if r.StagingPath != "" {
			status += fmt.Sprintf("，暂存路径 %q", r.StagingPath)
		}
		done++
		fmt.Fprintf(out, "(%d/%d) %q %s\n", done, p.Planned, c.Path, status)
		if r.Unresolved {
			// The synced intent retains the last known location for inspection.
			return errors.New(r.Error)
		}
		if err := j.Write(event); err != nil {
			return err
		}
	}
	if err := j.Write(history.Event{Type: "run-end"}); err != nil {
		return err
	}
	p.Complete = true
	return nil
}

func formatSize(n int64) string {
	value := float64(n)
	for _, unit := range []string{"B", "KB", "MB", "GB"} {
		if value < 1000 || unit == "GB" {
			return fmt.Sprintf("%.1f %s", value, unit)
		}
		value /= 1000
	}
	return ""
}

// CheckSelectedPackages also handles choices made by the interactive CLI
// after Prepare. Never hash the unselected caches during a default scan.
func (p *Plan) CheckSelectedPackages(ctx context.Context) {
	p.Items = slices.DeleteFunc(p.Items, func(c Choice) bool {
		if !c.Selected {
			return false
		}
		err := c.CheckPackagesWithProgress(ctx, p.PackageProgress)
		if err == nil {
			return false
		}
		c.Protected = err.Error()
		if errors.Is(err, context.DeadlineExceeded) {
			c.Protected = "包内容核对超时，无法确认安全"
		}
		c.DeleteMode = scan.ReportOnly
		c.ProtectBlob()
		c.DefaultSelected = false
		p.Protected = append(p.Protected, c.Item)
		return true
	})
}

// DisplayChoices keeps execution and journaling per original block.
func DisplayChoices(choices []Choice) ([]Choice, map[string][]int) {
	items := make([]scan.Item, len(choices))
	byID := map[string]int{}
	for n, c := range choices {
		items[n] = c.Item
		if items[n].ID == "" {
			items[n].ID = fmt.Sprintf("display-row-%d", n)
		}
		byID[items[n].ID] = n
	}
	rows, groups := scan.TempRows(items)
	out := make([]Choice, 0, len(rows))
	indices := map[string][]int{}
	for _, row := range rows {
		ids := groups[row.ID]
		if len(ids) == 0 {
			ids = []string{row.ID}
		}
		for _, id := range ids {
			indices[row.ID] = append(indices[row.ID], byID[id])
		}
		c := choices[byID[ids[0]]]
		c.Item = row
		out = append(out, c)
	}
	return out, indices
}
