package gui

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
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
)

type object = map[string]any
type cleaningFlag struct{ atomic.Bool }

func (f *cleaningFlag) Load() bool { return f.Bool.Load() || reminder.AutoRunning() }

type api struct {
	projects       []scan.LiveProject
	stale          bool
	scannedAt      string
	scopeKey       string
	mu             sync.Mutex
	opts           Options
	token          string
	rev            int
	scan, run      object
	result         *scan.Result
	found          []scan.Root
	scanID, planID string
	plan           *clean.Plan
	expires        time.Time
	cleaning       cleaningFlag
}
type request struct {
	ScanID, PlanID, RunID, Action, Path, ID, Language, Theme string
	IDs, Branches                                            []string
	Agents                                                   []struct {
		ID      string
		Enabled bool
	}
	AutoClean json.RawMessage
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
				recent = append(recent, object{"seq": i + 1, "id": v["id"], "kind": v["kind"], "bytes": v["bytes"], "error": v["error"]})
			}
			run["recent"] = recent
		}
		reply(w, 200, object{"rev": a.rev, "scan": sc, "run": run})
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
		a.state(w, paths, cfg, home)
		return
	}
	// Reading a past run, pinning a folder or changing how the page looks does
	// not touch what a scan or a clean-up is working on.
	quiet := path == "/api/history/detail" || path == "/api/reveal" || path == "/api/protect" && q.Action == "add" || path == "/api/settings" && len(q.Agents) == 0
	if !quiet && (a.scan["status"] == "running" || a.run["status"] == "running") {
		problem(w, 409, "busy", "正在扫描或清理，请等它完成")
		return
	}
	switch path {
	case "/api/auto-clean":
		if q.Action != "cancel" || reminder.Cancel(paths) != nil {
			problem(w, 409, "cancel", "无法取消预告")
			return
		}
	case "/api/scan":
		a.begin(paths, cfg, home)
	case "/api/plan":
		if a.stale || a.result == nil || q.ScanID != a.scanID || len(q.IDs)+len(q.Branches) == 0 {
			problem(w, 409, "scan_expired", "请重新扫描并选择项目")
			return
		}
		ids := map[string]bool{}
		for _, id := range q.IDs {
			ids[id] = true
		}
		p := &clean.Plan{Summary: history.Summary{RunID: rand.Text(), Time: time.Now()}, Schema: 1, Items: []clean.Choice{}, Protected: []scan.Item{}}
		result := *a.result
		result.Items = slices.Clone(result.Items)
		for i, item := range result.Items {
			if scan.Protected(cfg.Protect, item) {
				result.Items[i].Protected = "白名单"
			}
		}
		if len(q.IDs) > 0 && p.Prepare(r.Context(), paths, home, result, ids, false) != nil {
			problem(w, 400, "id", "选择项不存在或仅供查看")
			return
		}
		wanted := map[string]bool{}
		for _, id := range q.Branches {
			wanted[id] = true
		}
		p.Branches = []scan.Branch{}
		for _, b := range result.Branches {
			if !wanted[b.ID] || b.Protected != "" || scan.Protected(cfg.Protect, scan.Item{Path: b.Repo}) {
				continue
			}
			delete(wanted, b.ID)
			p.Branches = append(p.Branches, b)
			p.Items = append(p.Items, clean.Choice{Selected: true, Item: scan.Item{Kind: "branch", DeleteMode: scan.BranchDelete, Path: b.Repo, Project: scan.Project{Root: b.Repo}, Branch: b.Name, Head: b.Head, ID: b.ID}})
		}
		if len(wanted) > 0 {
			problem(w, 400, "branch", "分支不存在或受保护")
			return
		}
		p.Total()
		a.plan = p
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
		reply(w, 200, object{"branches": p.Branches, "planId": a.planID, "planned": p.Planned, "plannedBytes": p.PlannedBytes, "permanentBytes": p.PlannedBytes - trash, "trashBytes": trash, "items": items, "protected": p.Protected, "included": included, "warnings": p.Warnings})
		return
	case "/api/clean":
		if a.plan == nil || q.PlanID != a.planID || time.Now().After(a.expires) {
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
		a.run = object{"status": "running", "runId": p.RunID, "done": 0, "total": p.Planned, "bytes": int64(0), "success": 0, "failed": 0, "skipped": p.Skipped, "current": "", "error": "", "items": []object{}}
		_ = os.Remove(paths.LastScan())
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
			problem(w, 409, "undo", strings.Join(lines, "；")+err.Error())
			return
		}
	case "/api/reveal":
		if a.result != nil {
			for _, i := range a.result.Items {
				if i.ID == q.ID {
					cmd := exec.Command("xdg-open", filepath.Dir(i.Path))
					if runtime.GOOS == "darwin" {
						cmd = exec.Command("open", "-R", i.Path)
					} else if runtime.GOOS == "windows" {
						cmd = exec.Command("explorer.exe", "/select,", i.Path)
					}
					if err := cmd.Start(); err != nil {
						problem(w, 500, "reveal", "无法打开目录")
						return
					}
					go cmd.Wait()
					a.state(w, paths, cfg, home)
					return
				}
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
	a.state(w, paths, cfg, home)
}

// begin starts a scan unless something is already running. Call it locked.
func (a *api) begin(paths appdir.Paths, cfg appdir.Config, home string) {
	if a.scan["status"] == "running" || a.run["status"] == "running" {
		return
	}
	release, e := clean.Lock(paths)
	if e != nil {
		a.scan = object{"status": "error", "error": "正在扫描或清理"}
		return
	}
	a.stale = a.result != nil
	a.plan = nil
	a.projects = nil
	a.scan = object{"status": "running", "startedAt": now(), "finishedAt": "", "current": "", "found": 0, "done": 0, "total": 0, "error": ""}
	a.rev++
	go func() { defer release(); a.start(paths, cfg, home) }()
}

func (a *api) start(paths appdir.Paths, cfg appdir.Config, home string) {
	step := func(p scan.Progress) {
		a.mu.Lock()
		defer a.mu.Unlock()
		a.projects = p.Projects
		a.scan["found"], a.scan["done"], a.scan["total"], a.scan["current"] = p.Found, p.Done, p.Total, p.Current
		a.rev++
	}
	r := scan.RunWatched(home, cfg, step)
	found, _ := scan.ListRoots(home, cfg)
	ctx := context.Background()
	ins := safety.NewInspector(ctx, safety.Policy{Home: home, Roots: r.Roots})
	ins.Items = r.Items
	if ins.Warning != "" {
		r.Warnings = append(r.Warnings, ins.Warning)
	}
	r.ReclaimableBytes = 0
	reasons := ins.InspectAll(ctx, r.Items)
	for n, i := range r.Items {
		if ins.ProjectBusy(i) {
			i.DefaultSelected = false
			r.Items[n].DefaultSelected = false
		}
		reason := reasons[n]
		if scan.Protected(appdir.Protection{Paths: []string{paths.Config, paths.State}}, i) {
			reason = "AJK 配置或历史"
		}
		r.Items[n].Protected = reason
		if reason != "" {
			r.Items[n].DefaultSelected = false
		} else if i.DefaultSelected {
			r.ReclaimableBytes += i.Size.Estimate()
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	r.HideProtectedTemps()
	a.stale = false
	a.scannedAt = now()
	a.scopeKey = scope(cfg)
	a.result = &r
	a.found = found
	if fresh, err := paths.ReadConfig(); err == nil && scope(fresh) == a.scopeKey {
		a.protect(fresh)
		a.save(paths, fresh)
	}
	a.scanID = rand.Text()
	a.scan["status"] = "done"
	a.scan["finishedAt"] = now()
	a.scan["current"] = ""
	a.rev++
}
func (a *api) execute(paths appdir.Paths, policy safety.Policy, p *clean.Plan) {
	defer a.cleaning.Store(false)
	err := p.ExecuteLocked(context.Background(), paths, policy, func(c clean.Choice) {
		a.mu.Lock()
		defer a.mu.Unlock()
		a.run["done"] = p.Success + p.Failed
		a.run["current"] = c.Path
		a.run["bytes"] = p.Bytes
		a.run["success"] = p.Success
		a.run["failed"] = p.Failed
		a.run["items"] = append(a.run["items"].([]object), object{"repo": c.Project.Root, "head": c.Head, "branch": c.Branch, "id": c.ID, "path": c.Path, "kind": c.Kind, "bytes": c.Result.Bytes, "error": c.Result.Error, "trashPath": c.Result.TrashPath, "warning": c.Result.Warning})
		a.rev++
	})
	a.mu.Lock()
	defer a.mu.Unlock()
	a.run["status"] = "done"
	a.run["current"] = ""
	if err != nil {
		a.run["status"] = "error"
		a.run["error"] = "清理中途停止: " + err.Error()
	}
	a.forget(p)
	if cfg, err := paths.ReadConfig(); err == nil && scope(cfg) == a.scopeKey {
		a.save(paths, cfg)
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
		if c.Result != nil && c.Result.Error == "" {
			gone[c.ID] = true
			if c.Kind == scan.Worktree {
				trees = append(trees, c.Path)
			}
		}
	}
	next := *a.result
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
				if !gone[child.ID] || (child.Kind != scan.Build && child.Kind != scan.Dependency) {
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
	if path == "/api/settings" && len(q.Agents) == 0 {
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
			if i.Protected == "" && scan.Protected(cfg.Protect, i) {
				next.Items[n].Protected = "白名单"
				next.Items[n].DefaultSelected = false
			}
			if next.Items[n].DefaultSelected {
				next.ReclaimableBytes += i.Size.Estimate()
			}
		}
		a.result = &next
		return
	}
	a.result = nil
	a.scan["status"] = "idle"
}
func (a *api) state(w http.ResponseWriter, paths appdir.Paths, c appdir.Config, home string) {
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
		result = object{"branches": r.Branches, "stale": a.stale, "scannedAt": a.scannedAt, "scanId": a.scanID, "items": r.Items, "totalBytes": r.TotalBytes, "reclaimableBytes": r.ReclaimableBytes, "warnings": r.Warnings, "roots": r.Roots}
	}
	roots := []object{}
	agents := []object{}
	for _, p := range agent.All() {
		enabled, ok := c.Preferences.Agents[p.ID]
		agents = append(agents, object{"id": p.ID, "name": p.ID, "enabled": !ok || enabled})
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
	reply(w, 200, object{"historyError": historyError, "schema": 1, "rev": a.rev, "version": a.opts.Version, "platform": runtime.GOOS, "scan": a.scan, "run": a.run, "result": result, "history": runs, "settings": object{"language": prefs.Language, "theme": prefs.Theme, "roots": roots, "protect": object{"paths": append([]string{}, c.Protect.Paths...), "projects": append([]string{}, c.Protect.Projects...)}, "agents": agents, "autoClean": reminder.Status(paths, c), "reminder": prefs.Reminder}})
}
func settings(route string, q request, home string, c *appdir.Config) bool {
	if route == "/api/settings" {
		p := &c.Preferences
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
