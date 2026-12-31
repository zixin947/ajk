package gui

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"maps"
	"net/http"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/clean"
	"github.com/zixin947/ajk/internal/history"
	"github.com/zixin947/ajk/internal/scan"
)

// fromLast lets the user clean what the last scan found before a new one is
// done. What was chosen is then looked up and judged again.
var fromLast = runtime.GOOS == "darwin"

// wholeProjects has that look at all of a project, for how lately it was
// worked on. A sibling package may have changed since the last scan.
var wholeProjects = runtime.GOOS == "darwin"

type operation struct {
	cancel   context.CancelFunc
	done     chan struct{}
	progress object
}
type change struct {
	scan.Item
	Reason string `json:"reason"`
}
type reviewed struct {
	plan    *clean.Plan
	result  scan.Result
	changed []change
}

func reason(old, i scan.Item) string {
	switch {
	case i.Tool == "bun" && i.BunLinked && !old.BunLinked:
		return "项目开始直接使用 Bun 缓存，需要重新确认"
	case !old.NoRecord && i.NoRecord:
		return "没有 Agent 使用记录了"
	case i.Kind != scan.Dependency && i.Notice != "":
		return i.Notice
	case i.Kind == scan.Dependency && (old.Restore == "locked" && i.Restore != "locked" || i.Restore == "none"):
		return "没有恢复依据了"
	case i.LastActivity.After(old.LastActivity):
		return "上次扫描后重新生成过"
	case i.Project.Root != old.Project.Root:
		return "项目范围在上次扫描后有变化"
	case i.ProjectActivity != old.ProjectActivity || i.ProjectActivity == "":
		return "项目在上次扫描后有改动"
	default:
		return "项目正在使用"
	}
}

func review(ctx context.Context, p appdir.Paths, c appdir.Config, home string, old scan.Result, q request, refresh bool, since time.Time, progress func(int, int)) (*reviewed, string) {
	next := old
	next.Items = slices.Clone(old.Items)
	next.Branches = slices.Clone(old.Branches)
	ids := map[string]bool{}
	branches := map[string]bool{}
	for _, id := range q.IDs {
		ids[id] = true
	}
	scan.ExpandTemps(old.Items, ids)
	for _, id := range q.Branches {
		branches[id] = true
	}
	previous := map[string]scan.Item{}
	repos := map[string]bool{}
	known := map[string]scan.Branch{}
	refresh = refresh || slices.ContainsFunc(old.Items, func(i scan.Item) bool {
		return (i.Temporary() || i.Kind == scan.ToolCache || i.Unlockable || i.AgentCleanup()) && ids[i.ID]
	})
	for _, v := range old.Items {
		if ids[v.ID] {
			if v.WorkspaceState != "" && !v.Unlockable || scan.IsRecord(v) || v.DeleteMode == scan.ReportOnly {
				return nil, "id"
			}
			if refresh && v.ID != v.PathID() {
				return nil, "scan_expired"
			}
			previous[v.ID] = v
		}
	}
	for _, b := range old.Branches {
		if branches[b.ID] {
			if refresh && b.ID != fmt.Sprintf("%x", sha256.Sum256([]byte(b.Repo+"\x00"+b.Name))) {
				return nil, "scan_expired"
			}
			known[b.ID] = b
			repos[b.Repo] = true
		}
	}
	if len(previous) != len(ids) || len(known) != len(branches) {
		return nil, "id"
	}
	reviewStarted := time.Now()
	disk := next
	if refresh {
		var hints, projects []string
		for _, v := range previous {
			hints = append(hints, v.Path, v.Project.Root)
			if wholeProjects && v.Kind != scan.ToolCache && !v.AgentCleanup() {
				projects = append(projects, v.Project.Root)
			}
		}
		for repo := range repos {
			hints = append(hints, repo)
		}
		disk = scan.RunContext(ctx, home, c, nil, &scan.Selection{Since: since, Paths: hints, Projects: projects, IDs: ids, Repos: repos, Progress: progress})
		if ctx.Err() != nil {
			return nil, "superseded"
		}
		disk.InteractiveDefaults(c.Preferences.ManualTools)
		next.Roots = disk.Roots
	}
	plan := &clean.Plan{PackageProgress: progress, Summary: history.Summary{RunID: rand.Text(), Time: time.Now()}, Schema: 1, Items: []clean.Choice{}, Protected: []scan.Item{}, Branches: []scan.Branch{}}
	changed := []change{}
	valid := map[string]bool{}
	changedRoot := map[string]bool{}
	reports := map[string]bool{}
	for _, v := range old.Items {
		if strings.Contains(v.Protected, "包含仅报告文件") {
			reports[v.ID] = true
		}
	}
	for j, v := range disk.Items {
		if reports[v.ID] {
			v.Protected = "包含仅报告文件"
		}
		if scan.Protected(c.Protect, v) {
			v.Protected = "白名单"
		}
		if before, ok := previous[v.ID]; ok {
			if (before.Temporary() || v.Temporary()) && !before.SameTemp(v) {
				changedRoot[v.ID] = before.HasTempSnapshot()
				continue
			}
			if before.StorageKind == "blob" && !before.SameBlob(v) {
				return nil, "scan_expired"
			}
			if before.Path != v.Path || before.Kind != v.Kind {
				return nil, "scan_expired"
			}
			if v.Kind == scan.Worktree && (v.WorkspaceState != before.WorkspaceState || v.LockReason != before.LockReason) {
				return nil, "scan_expired"
			}
			if v.Kind == scan.Worktree && (v.Head != before.Head || v.Branch != before.Branch) {
				v.Protected = "扫描后 HEAD 或分支变化"
			}
			valid[v.ID] = true
		}
		disk.Items[j] = v
	}
	for id, v := range previous {
		if v.StorageKind == "blob" && !valid[id] {
			return nil, "scan_expired"
		}
	}
	if len(valid) > 0 && plan.Prepare(ctx, p, home, disk, maps.Clone(valid), false) != nil {
		return nil, "id"
	}
	checked := map[string]scan.Item{}
	for _, v := range plan.Protected {
		// A temporary skip belongs to this plan. Keep the user's choice
		// available on the home page for another check when the job ends.
		if v.ToolBusy {
			v.Protected = ""
			v.DefaultSelected = previous[v.ID].DefaultSelected && !v.BunLinked
		}
		checked[v.ID] = v
	}
	plan.Items = slices.DeleteFunc(plan.Items, func(choice clean.Choice) bool {
		v := choice.Item
		before := previous[v.ID]
		checked[v.ID] = v
		if v.BunLinked && !before.BunLinked || before.DefaultSelected && (before.Project.Root != v.Project.Root || !v.DefaultSelected || refresh && before.Restore == "locked" && v.Restore != "locked") {
			v.DefaultSelected = false
			checked[v.ID] = v
			changed = append(changed, change{v, reason(before, v)})
			return true
		}
		return false
	})
	plan.GuardDefaults(reviewStarted)
	next.Items = slices.DeleteFunc(next.Items, func(v scan.Item) bool {
		if ids[v.ID] && !valid[v.ID] {
			why := "已经不在了"
			if v.TempRemainder() {
				v.Protected = "整目录已变化、不存在或无法重新核对"
				if changedRoot[v.ID] {
					v.Protected = "扫描后目录内容有变化"
				}
				v.DefaultSelected = false
				plan.Protected = append(plan.Protected, v)
				return true
			}
			if v.Temporary() {
				why = "临时分块已变化或无法复核"
			}
			changed = append(changed, change{v, why})
			return true
		}
		return false
	})
	for j, v := range next.Items {
		if i, ok := checked[v.ID]; ok {
			next.Items[j] = i
		}
	}
	fresh := map[string]scan.Branch{}
	for _, b := range disk.Branches {
		fresh[b.ID] = b
	}
	for j, b := range next.Branches {
		if !branches[b.ID] {
			continue
		}
		current, ok := fresh[b.ID]
		item := scan.Item{Kind: "branch", DeleteMode: scan.BranchDelete, Path: b.Repo, Project: scan.Project{Root: b.Repo}, Branch: b.Name, Head: b.Head, ID: b.ID}
		if ok {
			next.Branches[j] = current
		}
		if !ok || current.Head != b.Head || current.Name != b.Name || current.Repo != b.Repo {
			changed = append(changed, change{item, "分支在上次扫描后有变化"})
			continue
		}
		item.Protected = current.Protected
		if scan.Protected(c.Protect, item) {
			item.Protected = "白名单"
		}
		if item.Protected != "" {
			plan.Protected = append(plan.Protected, item)
			continue
		}
		plan.Branches = append(plan.Branches, current)
		plan.Items = append(plan.Items, clean.Choice{Selected: true, Item: item})
	}
	next.Branches = slices.DeleteFunc(next.Branches, func(b scan.Branch) bool { _, ok := fresh[b.ID]; return branches[b.ID] && !ok })
	next.Recount()
	// Keep display sizes disjoint. The move also includes verified
	// blocks that will not be deleted separately in this plan.
	separate := map[string]bool{}
	for _, choice := range plan.Items {
		if choice.Selected {
			separate[choice.ID] = true
		}
	}
	extra := map[string]int64{}
	for _, v := range disk.Items {
		if v.Temporary() && v.DeleteMode == scan.Permanent && !separate[v.ID] {
			extra[v.ActivityRoot] += v.Size.Estimate()
		}
	}
	for j := range plan.Items {
		row := &plan.Items[j]
		if row.TempRemainder() {
			total := row.Size.Estimate() + extra[row.Path]
			row.Size.Bytes = total
			row.Size.Freeable = &total
		}
	}
	plan.Total()
	return &reviewed{plan, next, changed}, ""
}

// Called with mu held. A replacement owns publication immediately.
func (a *api) checkPlan(w http.ResponseWriter, r *http.Request, q request, paths appdir.Paths, c appdir.Config, home string) *reviewed {
	if a.result == nil || q.ScanID != a.scanID || len(q.IDs)+len(q.Branches) == 0 || a.stale && !fromLast {
		problem(w, 409, "scan_expired", "请重新扫描并选择项目")
		return nil
	}
	stamp, _ := time.Parse(time.RFC3339, a.scannedAt)
	refresh := fromLast && (a.stale || slices.ContainsFunc(a.result.Items, func(i scan.Item) bool {
		return i.DefaultSelected && (i.Kind.BuildLike() || i.Kind == scan.Dependency) && slices.Contains(q.IDs, i.ID)
	}) || !stamp.IsZero() && time.Since(stamp) > 10*time.Minute)
	old := a.result
	prev := a.check
	if prev != nil {
		prev.cancel()
	}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	job := &operation{cancel, make(chan struct{}), object{"done": 0, "total": 0}}
	a.check = job
	a.plan = nil
	defer func() {
		close(job.done)
		if a.check == job {
			a.check = nil
		}
	}()
	a.mu.Unlock()
	if prev != nil {
		<-prev.done
	}
	result, errCode := review(ctx, paths, c, home, *old, q, refresh, stamp, func(n, total int) {
		a.mu.Lock()
		defer a.mu.Unlock()
		job.progress = object{"done": n, "total": total}
	})
	a.mu.Lock()
	if ctx.Err() != nil || a.check != job {
		problem(w, 409, "superseded", "核对已取消")
		return nil
	}
	cfg, e := paths.ReadConfig()
	if e != nil || c.Scope() != cfg.Scope() || !slices.Equal(c.Preferences.ManualTools, cfg.Preferences.ManualTools) || a.result != old || a.scanID != q.ScanID || errCode == "scan_expired" || a.scopeKey != "" && scope(cfg) != a.scopeKey {
		problem(w, 409, "scan_expired", "扫描范围或项目已变化")
		return nil
	}
	if errCode != "" {
		problem(w, 400, errCode, "选择项不存在或仅供查看")
		return nil
	}
	a.result = &result.result
	a.rev++
	return result
}
