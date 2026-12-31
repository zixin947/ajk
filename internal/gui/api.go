package gui

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"

	"io"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/zixin947/ajk/internal/agent"
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/clean"
	"github.com/zixin947/ajk/internal/history"
	"github.com/zixin947/ajk/internal/reminder"
	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/trend"
	"github.com/zixin947/ajk/internal/usage"
)

type object = map[string]any
type cleaningFlag struct{ atomic.Bool }

func (f *cleaningFlag) Load() bool { return f.Bool.Load() || reminder.AutoRunning() }

type api struct {
	index              *usage.Index
	indexOf            *scan.Result
	starClient         *starClient
	starring           *starJob
	onGrowth           func([]trend.AgentGrowth)
	askedID, askedScan string
	holding            bool
	asked              map[holderKey]time.Time
	up                 *updater
	trend              *trend.Trend
	space              *diskSpace
	spaces             []*diskSpace
	spacesOf           *scan.Result
	diskAt             time.Time
	check, scanning    *operation
	planSerial         uint64
	projects           []scan.LiveProject
	stale              bool
	scannedAt          string
	scopeKey           string
	mu                 sync.Mutex
	opts               Options
	token              string
	rev                int
	scan, run          object
	result             *scan.Result
	found              []scan.Root
	scanID, planID     string
	plan               *clean.Plan
	expires            time.Time
	planScope          string
	cleaning           cleaningFlag
}
type holderKey struct {
	PID     int    `json:"pid"`
	Started string `json:"started"`
}
type request struct {
	ManualTool *struct {
		Tool   string
		Manual bool
	}
	PersonalFolders                                          *bool
	Holders                                                  []holderKey
	Force                                                    bool
	Full                                                     bool
	ScanID, PlanID, RunID, Action, Path, ID, Language, Theme string
	IDs, Branches                                            []string
	Agents                                                   []struct {
		ID      string
		Enabled bool
	}
	AutoClean json.RawMessage
	Updates   json.RawMessage
	Reminder  json.RawMessage
}

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
func problem(w http.ResponseWriter, status int, code, msg string) {
	reply(w, status, object{"error": msg, "code": code})
}
func now() string { return time.Now().Format(time.RFC3339) }

// answer keeps a reply until the lock is free again. In the desktop app the
// webview takes a reply on the main thread, and the main thread may itself be
// waiting for the lock, so writing while holding it can stop the whole app.
type answer struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (b *answer) Header() http.Header         { return b.header }
func (b *answer) WriteHeader(status int)      { b.status = status }
func (b *answer) Write(p []byte) (int, error) { return b.body.Write(p) }

func (a *api) serve(w http.ResponseWriter, r *http.Request) {
	b := &answer{header: http.Header{}, status: 200}
	a.handle(b, r)
	for name, values := range b.header {
		w.Header()[name] = values
	}
	w.WriteHeader(b.status)
	w.Write(b.body.Bytes())
}

func (a *api) handle(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/usage/") {
		a.usagePage(w, r)
		return
	}
	compact := runtime.GOOS == "darwin" && r.URL.Query().Get("usage") == "compact"
	var q request
	if r.Method == "POST" {
		var body json.RawMessage
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
		if dec.Decode(&body) != nil || dec.Decode(new(any)) != io.EOF || len(body) == 0 || body[0] != '{' || json.Unmarshal(body, &q) != nil {
			problem(w, 400, "json", "请求格式错误")
			return
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	path := r.URL.Path
	if r.Method == "GET" && path == "/api/progress" {
		var run object
		if a.run != nil {
			run = object{}
			for k, v := range a.run {
				if k != "items" {
					run[k] = v
				}
			}
		}
		sc := maps.Clone(a.scan)
		if sc["status"] == "running" {
			sc["projects"] = append([]scan.LiveProject{}, a.projects...)
		}
		if run["status"] == "running" {
			items, _ := a.run["items"].([]object)
			recent := []object{}
			for i := max(0, len(items)-12); i < len(items); i++ {
				v := items[i]
				recent = append(recent, object{"seq": i + 1, "id": v["id"], "rowId": v["rowId"], "deleteMode": v["deleteMode"], "kind": v["kind"], "tool": v["tool"], "bytes": v["bytes"], "error": v["error"], "skipped": v["skipped"] == true})
			}
			run["recent"] = recent
		}
		progress := object{"update": a.updateView(), "rev": a.rev, "scan": sc, "run": run}
		if run["status"] == "running" {
			home, _ := os.UserHomeDir()
			progress["disk"] = a.disk(home, false)
			a.addDisks(progress, "disks")
		}
		if a.check != nil {
			progress["check"] = a.check.progress
		}
		reply(w, 200, progress)
		return
	}
	paths, e := appdir.Resolve()
	if e != nil {
		problem(w, 500, "paths", "目录不可用")
		return
	}
	cfg, e := paths.ReadConfig()
	home, herr := os.UserHomeDir()
	if e != nil || herr != nil {
		problem(w, 500, "config", "配置不可读")
		return
	}
	if r.Method == "GET" {
		if path != "/api/state" {
			problem(w, 405, "method", "请用 POST")
			return
		}
		a.state(w, paths, cfg, home, compact)
		return
	}
	if path == "/api/star" {
		a.starAction(w, r, paths, cfg, q.Action)
		return
	}
	// Reading a past run, pinning a folder or changing how the page looks does
	// not touch what a scan or a clean-up is working on.
	isHolder := path == "/api/holders" || path == "/api/stop"
	if a.holding && path != "/api/history/detail" && path != "/api/reveal" && path != "/api/update" {
		problem(w, 409, "busy", "正在核对占用")
		return
	}
	quiet := path == "/api/update" || path == "/api/history/detail" || path == "/api/reveal" || path == "/api/protect" && q.Action == "add" || path == "/api/settings" && q.PersonalFolders == nil && len(q.Agents) == 0
	if a.check != nil && path != "/api/plan" && !quiet {
		problem(w, 409, "busy", "正在核对")
		return
	}
	if path == "/api/plan" {
		a.planSerial++
	}
	serial := a.planSerial
	if fromLast && a.scan["status"] == "running" && a.scanning != nil && (isHolder || path == "/api/clean" || path == "/api/plan") {
		job := a.scanning
		job.cancel()
		a.mu.Unlock()
		select {
		case <-job.done:
		case <-time.After(scanStopTimeout(isHolder)):
		case <-r.Context().Done():
		}
		a.mu.Lock()
		if path == "/api/plan" && serial != a.planSerial {
			problem(w, 409, "superseded", "核对已取消")
			return
		}
		if a.scanning != nil || r.Context().Err() != nil || path == "/api/clean" && a.check != nil {
			problem(w, 409, "busy", "正在停止扫描")
			return
		}
		cfg, e = paths.ReadConfig()
		if e != nil {
			problem(w, 500, "config", "配置不可读")
			return
		}
	}
	if !quiet && (a.scan["status"] == "running" || a.run["status"] == "running") {
		problem(w, 409, "busy", "正在扫描或清理，请等它完成")
		return
	}
	switch path {
	case "/api/holders", "/api/stop":
		a.holders(w, q, path == "/api/stop", paths, cfg, home)
		return
	case "/api/update":
		if status := a.beginUpdate(q.Action, false); status != 200 {
			problem(w, status, "update", "当前无法更新")
			return
		}
		a.state(w, paths, cfg, home, compact)
		return
	case "/api/auto-clean":
		if q.Action != "cancel" || reminder.Cancel(paths) != nil {
			problem(w, 409, "cancel", "无法取消预告")
			return
		}
	case "/api/scan":
		a.beginScan(paths, cfg, home, !q.Full)
	case "/api/plan":
		if q.Path != "" {
			problem(w, 400, "id", "请使用扫描结果中的 ID")
			return
		}
		reviewed := a.checkPlan(w, r, q, paths, cfg, home)
		if reviewed == nil {
			return
		}
		p := reviewed.plan
		a.plan = p
		a.planScope = cfg.Scope()
		a.planID = rand.Text()
		a.expires = time.Now().Add(5 * time.Minute)
		included := []clean.Choice{}
		items := []clean.Choice{}
		var trash int64
		for _, c := range p.Items {
			if c.Kind == "branch" {
				continue
			}
			if c.Included != "" {
				included = append(included, c)
				continue
			}
			items = append(items, c)
			if c.DeleteMode == scan.Trash {
				trash += c.Size.Estimate()
			}
		}
		items, _ = clean.DisplayChoices(items)
		included, _ = clean.DisplayChoices(included)
		protected, _ := scan.TempRows(p.Protected)
		// Discovery hides unavailable whole roots. A confirmation must
		// still explain why a previously selected row cannot proceed.
		for _, v := range p.Protected {
			if v.TempRemainder() && v.Protected != "" {
				protected = append(protected, v)
			}
		}
		reply(w, 200, object{"changed": reviewed.changed, "branches": p.Branches, "planId": a.planID, "planned": len(items) + len(p.Branches), "plannedBytes": p.PlannedBytes, "permanentBytes": p.PlannedBytes - trash, "trashBytes": trash, "items": items, "protected": protected, "included": included, "warnings": p.Warnings})
		return
	case "/api/clean":
		if a.up != nil && (a.up.switching.Load() || a.up.exiting) {
			problem(w, 409, "busy", "正在更新")
			return
		}
		if a.planScope != "" && a.planScope != cfg.Scope() || a.plan == nil || q.PlanID != a.planID || time.Now().After(a.expires) {
			problem(w, 409, "plan_expired", "请重新确认计划")
			return
		}
		release, err := clean.Lock(paths)
		if err != nil {
			problem(w, 409, "busy", "正在扫描或清理，请等它完成")
			return
		}
		p := a.plan
		a.plan = nil
		if p.Planned == 0 {
			release()
			problem(w, 400, "empty", "没有可清理项")
			return
		}
		policy := safety.Policy{Home: home, Roots: a.result.Roots}
		if err := os.Remove(paths.LastScan()); err != nil && !os.IsNotExist(err) {
			release()

			a.plan = p
			problem(w, 500, "snapshot", "无法作废上次扫描，已停止清理")
			return
		}
		var strain float64
		var before uint64
		if d := a.disk(home, true); d != nil {
			before = d.Free
			if before != 0 {
				strain = d.Strain
			}
		}
		a.run = object{"status": "running", "strainBefore": strain, "freeBefore": before, "runId": p.RunID, "done": 0, "total": p.Planned, "bytes": int64(0), "trashBytes": int64(0), "success": 0, "failed": 0, "skipped": p.Skipped, "current": "", "error": "", "items": []object{}}
		a.addDisks(a.run, "disksBefore")
		a.cleaning.Store(true)
		go func() { defer release(); a.execute(paths, policy, p) }()
	case "/api/history/detail":
		events, err := history.Detail(paths.HistoryFile(), q.RunID)
		if err != nil || len(events) == 0 {
			problem(w, 404, "history", "找不到运行记录")
			return
		}
		reply(w, 200, object{"items": events})
		return
	case "/api/undo":
		if q.RunID == "" {
			problem(w, 400, "id", "请指定运行记录")
			return
		}
		lines, err := history.Undo(paths.HistoryFile(), q.RunID)
		a.plan = nil
		if err != nil {
			problem(w, 409, "undo", strings.Join(append(lines, err.Error()), "；"))
			return
		}
	case "/api/reveal":
		if a.result != nil {
			target := ""
			if a.indexOf == a.result && a.index != nil {
				target = a.index.RevealFolder(q.ID)
				if target != "" {
					// Never follow a link created after this folder was measured.
					resolved, err := filepath.EvalSymlinks(target)
					if err != nil || resolved != target {
						problem(w, 404, "absent", "已经不在了")
						return
					}
				}
			}
			if target == "" {
				rows, _ := scan.TempRows(a.result.Items)
				for _, i := range rows {
					if i.ID == q.ID && i.WorkspaceState != "registration-only" {
						target = i.Path
						break
					}
				}
			}
			if target != "" {
				if showFile != nil {
					a.mu.Unlock() // the first one takes a while
					_, absent := os.Lstat(target)
					var err error
					if absent == nil {
						err = showFile(target)
					}
					a.mu.Lock()
					switch {
					case absent != nil:
						problem(w, 404, "absent", "已经不在了")
					case err != nil:
						problem(w, 500, "reveal", "无法打开资源管理器")
					default:
						a.state(w, paths, cfg, home, compact)
					}
					return
				}
				cmd := exec.Command("xdg-open", filepath.Dir(target))
				if runtime.GOOS == "darwin" {
					cmd = exec.Command("open", "-R", target)
				}
				if err := cmd.Start(); err != nil {
					problem(w, 500, "reveal", "无法打开目录")
					return
				}
				go cmd.Wait()
				a.state(w, paths, cfg, home, compact)
				return
			}
		}

		problem(w, 404, "id", "项目不存在")
		return
	case "/api/roots", "/api/protect", "/api/settings":
		if !settings(path, q, home, &cfg) {
			problem(w, 400, "settings", "设置或路径无效")
			return
		}
		if paths.SaveConfig(cfg) != nil {
			problem(w, 500, "config", "配置保存失败")
			return
		}
		a.settled(path, q, cfg)
		if a.result == nil {
			_ = os.Remove(paths.LastScan())
		}
	default:
		problem(w, 404, "missing", "接口不存在")
		return
	}
	a.rev++
	a.state(w, paths, cfg, home, compact)
}

// begin starts a scan unless something is already running. Call it locked.
func (a *api) begin(paths appdir.Paths, cfg appdir.Config, home string) {
	a.beginScan(paths, cfg, home, false)
}
func (a *api) beginScan(paths appdir.Paths, cfg appdir.Config, home string, reuse bool) {
	if a.holding || a.scanning != nil || a.check != nil || a.scan["status"] == "running" || a.run["status"] == "running" {
		return
	}
	release, e := clean.Lock(paths)
	if e != nil {
		a.scan = object{"status": "error", "phase": "", "error": "正在扫描或清理"}
		return
	}
	a.stale = a.result != nil
	if !fromLast {
		a.plan = nil
	}
	a.projects = nil
	a.scan = object{"status": "running", "phase": "", "startedAt": now(), "finishedAt": "", "current": "", "found": 0, "done": 0, "total": 0, "error": ""}
	a.rev++
	ctx, cancel := context.WithCancel(context.Background())
	job := &operation{cancel: cancel, done: make(chan struct{})}
	a.scanning = job
	var prior map[string]scan.Item
	if reuse && a.result != nil && a.scopeKey == scope(cfg) {
		prior = map[string]scan.Item{}
		for _, i := range a.result.Items {
			if i.Kind == scan.ToolCache {
				prior[i.Path] = i
			}
		}
	}
	go func() {
		defer cancel()
		defer func() {
			a.mu.Lock()
			defer a.mu.Unlock()
			if ctx.Err() != nil {
				a.scan = object{"status": "idle", "phase": "", "error": "", "current": "", "done": 0, "total": 0, "found": 0}
				a.rev++
			}
			release()
			a.scanning = nil
			close(job.done)
		}()
		a.start(ctx, paths, cfg, home, prior)
	}()
}

func (a *api) start(ctx context.Context, paths appdir.Paths, cfg appdir.Config, home string, prior map[string]scan.Item) {
	step := func(p scan.Progress) {
		a.mu.Lock()
		defer a.mu.Unlock()
		if ctx.Err() != nil {
			return
		}
		a.projects = p.Projects
		a.scan["phase"] = p.Phase
		a.scan["found"], a.scan["done"], a.scan["total"], a.scan["current"] = p.Found, p.Done, p.Total, p.Current
		a.rev++
	}
	if len(prior) > 0 {
		if err := history.Visit(paths.HistoryFile(), func(e history.Event) {
			if i, ok := prior[e.Path]; ok && !e.Time.Before(i.MeasuredAt) {
				delete(prior, e.Path)
			}
		}); err != nil {
			prior = nil
		}
	}
	prepare := func(r *scan.Result) {
		r.InteractiveDefaults(cfg.Preferences.ManualTools)
		if ctx.Err() != nil {
			return
		}
		ins := safety.NewProjectInspector(ctx, safety.Policy{Home: home, Roots: r.Roots}, r.Items)
		ins.Items = r.Items
		if ins.Warning != "" {
			r.Warnings = append(r.Warnings, ins.Warning)
		}
		r.ReclaimableBytes = 0
		reasons := ins.InspectDisplay(ctx, r.Items)
		for n, i := range r.Items {
			if ins.ProjectBusy(i) {
				i.DefaultSelected = false
				r.Items[n].DefaultSelected = false
			}
			reason := reasons[n]
			if runtime.GOOS == "darwin" && reason == "" && i.Kind == scan.Dependency && clean.SafeDefault(i) {
				_, reason = i.RecoveryEvidence()
			}
			if reason == "" && i.DefaultSelected && i.AgentCleanup() {
				if err := i.CheckPackages(ctx); err != nil {
					reason = err.Error()
				}
			}
			if scan.Protected(appdir.Protection{Paths: []string{paths.Config, paths.State}}, i) {
				reason = "AJK 配置或历史"
			}
			if safety.BusyTool(i, reason) {
				r.Items[n].ToolBusy = true
				reason = ""
			}
			r.Items[n].Protected = reason
			ins.Attach(&r.Items[n])
			if reason != "" {
				r.Items[n].DefaultSelected = false
			} else if i.DefaultSelected {
				r.ReclaimableBytes += i.Size.Estimate()
			}
		}
	}
	r := scan.RunPhased(ctx, home, cfg, step, prior, func(part scan.Result) {
		prepare(&part)
		a.mu.Lock()
		defer a.mu.Unlock()
		if ctx.Err() != nil {
			return
		}
		a.result = &part
		a.found = part.Found
		a.stale = false
		a.scopeKey = scope(cfg)
		a.scanID = rand.Text()
		a.scannedAt = scanStamp(runtime.GOOS, time.Now())
		a.scan["phase"] = "temporary"
		a.scan["partial"] = true
		a.scan["current"] = "正在核验临时目录"
		a.rev++
	})
	prepare(&r)
	found := r.Found
	a.mu.Lock()
	defer a.mu.Unlock()

	if ctx.Err() != nil {
		return
	}
	a.plan = nil
	a.stale = false
	r.Remember()
	a.scannedAt = scanStamp(runtime.GOOS, time.Now())
	a.scopeKey = scope(cfg)
	a.result = &r
	a.found = found
	if fresh, err := paths.ReadConfig(); err == nil && scope(fresh) == a.scopeKey {
		a.protect(fresh)
		a.result.ApplyToolPreferences(fresh.Preferences.ManualTools, true)
		a.trend = trend.Record(paths, r, time.Now(), true)
		if a.onGrowth != nil && a.trend != nil && len(a.trend.Agents) > 0 {
			go a.onGrowth(a.trend.Agents)
		}
		a.save(paths, fresh)
		reminder.Remember(paths, fresh, time.Now(), safeEstimate(r), r.Items...)
	}
	a.scanID = rand.Text()
	delete(a.scan, "partial")
	a.scan["status"] = "done"
	a.scan["finishedAt"] = now()
	a.scan["phase"] = ""
	a.scan["current"] = ""
	a.rev++
}
func progressRows(result *scan.Result) map[string]string {
	if result == nil {
		return nil
	}
	_, groups := scan.TempRows(result.Items)
	rows := make(map[string]string)
	for row, ids := range groups {
		for _, id := range ids {
			rows[id] = row
		}
	}
	return rows
}

func (a *api) execute(paths appdir.Paths, policy safety.Policy, p *clean.Plan) {
	defer a.cleaning.Store(false)
	// Freeze the original list identities before execution can reorder
	// choices or remove members whose checks fail.
	a.mu.Lock()
	rowIDs := progressRows(a.result)
	a.mu.Unlock()
	err := p.ExecuteLocked(context.Background(), paths, policy, func(c clean.Choice) {
		a.mu.Lock()
		defer a.mu.Unlock()
		if c.TempRemainder() && c.Result.Error == "" && c.Result.TrashPath != "" {
			errorsByID := map[string]string{}
			for _, part := range p.Items {
				if part.ActivityRoot == c.Path && part.Result != nil && part.Result.Error != "" {
					errorsByID[part.ID] = part.Result.Error
				}
			}
			for _, item := range a.run["items"].([]object) {
				if msg := errorsByID[item["id"].(string)]; msg != "" {
					item["error"] = msg
				}
			}
		}
		a.run["done"] = len(a.run["items"].([]object)) + 1
		a.run["skipped"] = p.Skipped
		a.run["current"] = c.Path
		a.run["bytes"] = p.Bytes
		if p.TrashBytes != nil {
			a.run["trashBytes"] = *p.TrashBytes
		}
		rowID := rowIDs[c.ID]
		if rowID == "" {
			rowID = c.ID
		}
		a.run["success"] = p.Success
		a.run["failed"] = p.Failed
		a.run["items"] = append(a.run["items"].([]object), object{"repo": c.Project.Root, "head": c.Head, "branch": c.Branch, "id": c.ID, "rowId": rowID, "deleteMode": c.DeleteMode, "path": c.Path, "kind": c.Kind, "tool": c.Tool, "bytes": c.Result.Bytes, "error": c.Result.Error, "skipped": c.Result.Skipped, "stagingPath": c.Result.StagingPath, "trashPath": c.Result.TrashPath, "warning": c.Result.Warning})
		a.rev++
	})
	var remaining *scan.Result
	for _, choice := range p.Items {
		if choice.Selected && choice.StorageKind == "blob" {
			cfg, _ := paths.ReadConfig()
			ctx := context.Background()
			r := scan.CursorRemainder(ctx, policy.Home, cfg)
			safety.InspectBlobs(ctx, policy.Home, &r)
			remaining = &r
			break
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.run["status"] = "done"
	a.run["current"] = ""
	if err != nil {
		a.run["status"] = "error"
		a.run["error"] = "清理中途停止: " + err.Error()
	}
	a.forget(p)
	if a.result != nil {
		if remaining != nil {
			a.replaceCursorBlob(*remaining)
		}
		var prior []trend.AgentGrowth
		if a.trend != nil {
			prior = slices.Clone(a.trend.Agents)
		}
		if remaining != nil {
			prior = slices.DeleteFunc(prior, func(g trend.AgentGrowth) bool { return g.Agent == "cursor" })
		}
		a.trend = trend.Restore(paths, *a.result, time.Now(), prior)
	}
	if cfg, err := paths.ReadConfig(); err == nil && scope(cfg) == a.scopeKey {
		a.save(paths, cfg)
		if a.result != nil {
			stamp, _ := time.Parse(time.RFC3339, a.scannedAt)
			reminder.Remember(paths, cfg, stamp, safeEstimate(*a.result), a.result.Items...)
		}
	}
	a.rev++
}

// forget drops what a run removed, so the rest of the list stays usable
// without a new scan. Every later plan checks its items again anyway.
func (a *api) forget(p *clean.Plan) {
	if a.result == nil {
		return
	}
	gone := map[string]bool{}
	var trees []string
	for _, c := range p.Items {
		if c.Result != nil && (c.Result.Error == "" || c.Result.StagingPath != "" || c.Result.Unresolved) {
			gone[c.ID] = true
			if c.Kind == scan.Worktree || c.TempRemainder() && c.Result.Error == "" && !c.Result.Skipped && c.Result.TrashPath != "" {
				trees = append(trees, c.Path)
			}
		}
	}
	next := *a.result
	if len(trees) > 0 {
		next.Inventory = slices.Clone(next.Inventory)
		for j := range next.Inventory {
			g := &next.Inventory[j]
			if len(g.Members) == 0 {
				continue
			}
			old := len(g.Members)
			g.Members = slices.DeleteFunc(slices.Clone(g.Members), func(m scan.Occupancy) bool {
				if slices.Contains(trees, m.Path) {
					g.Bytes = max(0, g.Bytes-m.Bytes)
					return true
				}
				return false
			})
			if len(g.Members) != old {
				g.Project = strings.Replace(g.Project, fmt.Sprintf("，%d 个", old), fmt.Sprintf("，%d 个", len(g.Members)), 1)
			}
		}
		next.Inventory = slices.DeleteFunc(next.Inventory, func(g scan.Occupancy) bool {
			return g.Path == "" && len(g.Members) == 0 || slices.ContainsFunc(trees, func(tree string) bool {
				rel, err := filepath.Rel(tree, g.Path)
				return err == nil && filepath.IsLocal(rel)
			})
		})
	}
	next.Branches = slices.DeleteFunc(slices.Clone(next.Branches), func(b scan.Branch) bool { return gone[b.ID] })
	next.Items = []scan.Item{}
	next.ReclaimableBytes = 0
	for _, i := range a.result.Items {
		inside := slices.ContainsFunc(trees, func(tree string) bool {
			rel, err := filepath.Rel(tree, i.Path)
			return err == nil && filepath.IsLocal(rel)
		})
		if gone[i.ID] || inside {
			continue
		}
		if i.Kind == scan.Worktree {
			for _, child := range a.result.Items {
				if !gone[child.ID] || (!child.Kind.BuildLike() && child.Kind != scan.Dependency) {
					continue
				}
				if rel, e := filepath.Rel(i.Path, child.Path); e == nil && filepath.IsLocal(rel) && rel != "." {
					left := max(0, i.Size.Estimate()-child.Size.Estimate())
					i.Size.Bytes = max(0, i.Size.Bytes-child.Size.Bytes)
					i.Size.Freeable = nil
					if left != i.Size.Bytes {
						i.Size.Freeable = &left
					}
				}
			}
		}
		next.Items = append(next.Items, i)
	}
	next.Recount()
	a.result = &next
}

// settled keeps the scan when a saved setting cannot change what it found.
func (a *api) settled(path string, q request, cfg appdir.Config) {
	if path == "/api/settings" && q.PersonalFolders == nil && len(q.Agents) == 0 {
		if q.ManualTool != nil {
			a.plan = nil
			if a.result != nil {
				next := *a.result
				next.Items = slices.Clone(next.Items)
				next.ApplyToolPreferences(cfg.Preferences.ManualTools, !a.stale)
				a.result = &next
			}
		}
		return
	}
	a.plan = nil
	if a.result == nil {
		return
	}
	if path == "/api/protect" && q.Action == "add" {
		next := *a.result
		next.Items = slices.Clone(next.Items)
		next.ReclaimableBytes = 0
		for n, i := range next.Items {
			if (i.Protected == "" || i.Protected == "正被占用") && scan.Protected(cfg.Protect, i) {
				next.Items[n].Holders = nil
				next.Items[n].Protected = "白名单"
				next.Items[n].DefaultSelected = false
				next.Items[n].ProtectBlob()
			}
			if next.Items[n].DefaultSelected {
				next.ReclaimableBytes += i.Size.Estimate()
			}
		}
		a.result = &next
		return
	}
	a.trend = nil
	a.result = nil
	a.index, a.indexOf = nil, nil
	a.scan["status"] = "idle"
}
func (a *api) state(w http.ResponseWriter, paths appdir.Paths, c appdir.Config, home string, compact bool) {
	// A damaged history must not lock the user out of the app.
	runs, e := history.Read(paths.HistoryFile())
	historyError := ""
	if e != nil {
		runs = []history.Summary{}
		historyError = "历史记录读不出来: " + e.Error()
	}
	runs = runs[:min(len(runs), 50)]
	var result object
	if r := a.result; r != nil {
		rows, _ := scan.TempRows(r.Items)
		result = object{"inventory": r.Inventory, "branches": r.Branches, "stale": a.stale, "scannedAt": a.scannedAt, "scanId": a.scanID, "items": rows, "totalBytes": r.TotalBytes, "reclaimableBytes": r.ReclaimableBytes, "warnings": r.Warnings, "roots": r.Roots}
		if compact {
			if a.scopeKey != "" && a.scopeKey != scope(c) {
				result = nil
			} else {
				a.compactResult(result)
			}
		}
	}
	roots := []object{}
	agents := []object{}
	for _, p := range agent.All() {
		enabled, ok := c.Preferences.Agents[p.ID]
		found := p.Found(home)
		if !found && (!ok || enabled) && runtime.GOOS != "linux" {
			continue
		}
		agents = append(agents, object{"found": found, "id": p.ID, "name": p.ID, "enabled": !ok || enabled})
	}
	for _, path := range append(appdir.ScanRoots(home), c.Roots...) {
		manual := slices.Contains(c.Roots, path)
		source := "默认"
		if manual {
			source = "用户添加"
		} else {
			path = scan.Spelled(path)
			if _, e := os.Stat(path); e != nil || slices.ContainsFunc(roots, func(o object) bool { return o["path"] == path }) {
				continue
			}
		}
		roots = append(roots, object{"path": path, "sources": []string{source}, "removable": manual})
	}
	for _, r := range a.found {
		if !slices.ContainsFunc(roots, func(o object) bool { return o["path"] == r.Path }) {
			roots = append(roots, object{"path": r.Path, "sources": r.Sources, "removable": false})
		}
	}
	prefs := c.Preferences
	state := object{"update": a.updateView(), "trend": a.trend, "disk": a.disk(home, false), "historyError": historyError, "schema": 1, "rev": a.rev, "version": a.opts.Version, "platform": runtime.GOOS, "scan": a.scan, "run": a.run, "result": result, "history": runs, "settings": object{"language": prefs.Language, "theme": prefs.Theme, "roots": roots, "protect": object{"paths": append([]string{}, c.Protect.Paths...), "projects": append([]string{}, c.Protect.Projects...)}, "agents": agents, "autoClean": reminder.Status(paths, c), "updates": prefs.Updates, "reminder": prefs.Reminder}}
	if runtime.GOOS == "darwin" {
		if star, ok := c.StarStatus(); ok {
			state["star"] = star
		}
		skipped := 0
		denied := []string{}
		if a.result != nil {
			skipped = a.result.Skipped
			denied = append(denied, a.result.Denied...)
		}
		state["settings"].(object)["manualTools"] = append([]string{}, prefs.ManualTools...)
		state["settings"].(object)["personalFolders"] = object{"enabled": prefs.PersonalFolders, "skipped": skipped, "denied": denied}
	}
	a.addDisks(state, "disks")
	reply(w, 200, state)
}
func settings(route string, q request, home string, c *appdir.Config) bool {
	if route == "/api/settings" {
		p := &c.Preferences
		if pref := q.ManualTool; pref != nil {
			if runtime.GOOS != "darwin" || !scan.DefaultTool(pref.Tool) {
				return false
			}
			p.ManualTools = slices.DeleteFunc(p.ManualTools, func(v string) bool { return v == pref.Tool })
			if pref.Manual {
				p.ManualTools = append(p.ManualTools, pref.Tool)
			}
			slices.Sort(p.ManualTools)
		}
		if runtime.GOOS == "darwin" && q.PersonalFolders != nil {
			p.PersonalFolders = *q.PersonalFolders
		}
		if q.Language != "" {
			p.Language = q.Language
		}
		if q.Theme != "" {
			p.Theme = q.Theme
		}
		if p.Agents == nil {
			p.Agents = map[string]bool{}
		}
		for _, v := range q.Agents {
			if !slices.ContainsFunc(agent.All(), func(a agent.Plugin) bool { return a.ID == v.ID }) {
				return false
			}
			p.Agents[v.ID] = v.Enabled
		}
		if q.AutoClean != nil {
			d := json.NewDecoder(bytes.NewReader(q.AutoClean))
			d.DisallowUnknownFields()
			if string(q.AutoClean) == "null" || d.Decode(&p.AutoClean) != nil || !p.AutoClean.Valid() {
				return false
			}
		}
		if q.Updates != nil && json.Unmarshal(q.Updates, &p.Updates) != nil {
			return false
		}
		if q.Reminder != nil && json.Unmarshal(q.Reminder, &p.Reminder) != nil {
			return false
		}
		return slices.Contains([]string{"zh", "en", "system"}, p.Language) && slices.Contains([]string{"system", "dark", "light"}, p.Theme) && p.Reminder.Interval > 0 && p.Reminder.Interval <= 8760 && p.Reminder.Threshold >= 0
	}
	if !filepath.IsAbs(q.Path) || filepath.Clean(q.Path) != q.Path {
		return false
	}
	list := &c.Roots
	if route == "/api/protect" {
		list = &c.Protect.Paths
	}
	if q.Action == "remove" {
		real, _ := filepath.EvalSymlinks(q.Path)
		match := func(s string) bool { return s == q.Path || s == real }
		*list = slices.DeleteFunc(*list, match)
		if route == "/api/protect" {
			c.Protect.Projects = slices.DeleteFunc(c.Protect.Projects, match)
		}
		return true
	}
	if q.Action != "add" {
		return false
	}
	if route == "/api/roots" {
		if _, err := scan.ValidateRoot(home, q.Path); err != nil {
			return false
		}
	} else {
		real, e := filepath.EvalSymlinks(q.Path)
		if e != nil {
			return false
		}
		q.Path = real
		root, e := scan.ProjectRoot(real)
		if e != nil {
			return false
		}
		if root != "" {
			list = &c.Protect.Projects
			q.Path = root
		}
	}
	if !slices.Contains(*list, q.Path) {
		*list = append(*list, q.Path)
	}
	return true
}

func scanStopTimeout(holders bool) time.Duration {
	if holders {
		return 30 * time.Second
	}
	return time.Second
}

// Session windows exclude files newer than the snapshot. Rounding down
// would treat files written in the same second as future records on macOS.
func scanStamp(platform string, at time.Time) string {
	if platform == "darwin" {
		return at.Format(time.RFC3339Nano)
	}
	return at.Format(time.RFC3339)
}

func safeEstimate(r scan.Result) int64 {
	if runtime.GOOS != "darwin" {
		return r.ReclaimableBytes
	}
	var n int64
	for _, i := range r.Items {
		if clean.SafeDefault(i) {
			n += i.Size.Estimate()
		}
	}
	return n
}
