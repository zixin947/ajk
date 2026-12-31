package scan

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/zixin947/ajk/internal/agent"
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/crew"
	"github.com/zixin947/ajk/internal/safety/check"
)

type rule struct {
	markers     []string
	kind        Kind
	rebuildable bool
	inside      bool
}

var node = rule{[]string{"package.json"}, Build, true, false}
var python = rule{[]string{"pyproject.toml", "setup.py"}, Build, true, false}
var rules = map[string]rule{
	"node_modules": {node.markers, Dependency, true, false},
	".next":        node,
	".turbo":       node,
	"dist":         node,
	"build":        {[]string{"package.json", "build.gradle"}, Build, true, false},
	"target":       {[]string{"Cargo.toml", "pom.xml"}, Build, true, false},
	".venv":        {[]string{"pyvenv.cfg"}, Dependency, true, true},
	"__pycache__":  python,
	".gradle":      {[]string{"build.gradle"}, Build, true, false},
	".dart_tool":   {[]string{"pubspec.yaml"}, Build, true, false},
}

type scanner struct {
	background              bool
	personalEnabled         bool
	reports, inventoryRoots []string
	preview                 func(Result)
	bunRoots                []string
	usageOnly               bool
	actions                 []action
	temps                   []Item
	tempCalls               []tempCall
	newSource               func(string) bool
	sessionContainers       map[string]bool

	linkedDirs     map[string]string
	routes, expand map[string]bool
	ctx            context.Context
	repos          []string
	times          map[string]activity
	mu             sync.Mutex
	pool           *crew.Crew
	snapshot       []Item
	sizes          map[int]int64
	watch          func(Progress)
	told           time.Time
	home           string
	projects       map[string][]string
	result         Result
	agents         map[string]string
	plugins        []agent.Plugin
	visited        map[string]bool
	// outsides holds when the project behind a folder was last worked on.
	// Only platformRoots fills it.
	outsides map[string]time.Time
}

func (s *scanner) warn(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.result.Warnings = append(s.result.Warnings, err.Error())
}
func (s *scanner) add(item Item) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.result.Items = append(s.result.Items, item)
}

var environmentName = func(string) bool { return false }
var environment = func(string) bool { return false }

func lookupRule(name string) (rule, bool) {
	if environmentName(name) {
		return rules[".venv"], true
	}
	r, ok := rules[name]
	return r, ok
}
func (s *scanner) matches(path string, r rule) bool {
	if r.inside && environmentName(filepath.Base(path)) {
		return environment(path)
	}
	base := filepath.Dir(path)
	if r.inside {
		base = path
	}
	for _, marker := range r.markers {
		info, err := os.Lstat(filepath.Join(base, marker))
		if err == nil && info.Mode().IsRegular() {
			return true
		}
		if err != nil && !os.IsNotExist(err) {
			s.warn(err)
		}
	}
	return false
}

// Only parse the gitdir pointer. Never invoke Git or traverse its target.
func project(dir string) (string, error) {
	for {
		p := filepath.Join(dir, ".git")
		info, err := os.Lstat(p)
		if err == nil {
			if info.IsDir() {
				return dir, nil
			}
			if !info.Mode().IsRegular() {
				return "", fmt.Errorf("invalid git metadata: %s", p)
			}
			f, err := os.Open(p)
			if err != nil {
				return "", err
			}
			b, err := io.ReadAll(io.LimitReader(f, 8192))
			f.Close()
			if err != nil {
				return "", err
			}
			target, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir: ")
			if !ok || target == "" || len(b) == 8192 {
				return "", fmt.Errorf("invalid gitdir: %s", p)
			}
			if !filepath.IsAbs(target) {
				target = filepath.Join(dir, target)
			}
			parent := filepath.Dir(target)
			if filepath.Base(parent) == "worktrees" && filepath.Base(filepath.Dir(parent)) == ".git" {
				return filepath.Dir(filepath.Dir(parent)), nil
			}
			return dir, nil
		}
		if !os.IsNotExist(err) {
			return "", err
		}
		if filepath.Dir(dir) == dir {
			return "", nil
		}
		dir = filepath.Dir(dir)
	}
}

func (s *scanner) owner(path string) string {
	for dir := path; dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if id := s.agents[dir]; id != "" {
			return id
		}
		for _, p := range s.plugins {
			if p.RepoRelative != "" && strings.HasSuffix(dir, string(filepath.Separator)+filepath.FromSlash(p.RepoRelative)) {
				return p.ID
			}
		}
	}
	return ""
}

// Progress is what a scan is doing now. Total is 0 while it is still looking.
type Progress struct {
	Phase              string
	Projects           []LiveProject
	Found, Done, Total int
	Current            string
}

func (s *scanner) tell(p Progress) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.publish(p, false)
}
func (s *scanner) publish(p Progress, force bool) {
	last := p.Total > 0 && p.Done == p.Total
	if s.watch == nil || time.Since(s.told) < 80*time.Millisecond && !last && !force {
		return
	}
	s.told = time.Now()
	p.Found = len(s.result.Items)
	items := s.snapshot
	if items == nil {
		items = s.result.Items
	}
	p.Projects = liveProjects(items, s.sizes)
	s.watch(p)
}

// Folders are read side by side. Whatever they add to is behind the lock, and
// the result is sorted at the end, so the order they finish in does not show.
func (s *scanner) visitPath(dir string, depth int, expand bool) {
	if s.ctx.Err() != nil || agent.Private(s.home, dir) && !s.inLinked(dir) {
		return
	}
	var a activity
	defer func() {
		s.mu.Lock()
		if s.times != nil {
			if _, ok := s.times[dir]; !ok || a.bad || !a.latest.IsZero() {
				s.times[dir] = a
			}
		}
		s.mu.Unlock()
	}()
	if depth > 16 {
		a.bad = true
		s.warn(fmt.Errorf("depth limit: %s", dir))
		return
	}
	s.mu.Lock()
	seen := s.visited[dir]
	s.visited[dir] = true
	s.mu.Unlock()
	if seen {
		return
	}
	s.tell(Progress{Current: dir})
	if err := localDirectory(dir); err != nil {
		a.bad = true
		s.warn(err)
		return
	}
	expand = expand || s.expand[dir]
	if info, err := os.Lstat(filepath.Join(dir, ".git")); err == nil && info.Mode().IsRegular() {
		expand = true
		if !s.unavailableMain(dir) {
			s.worktree(dir)
		}
	} else if err == nil && info.IsDir() {
		s.mu.Lock()
		expand = true
		s.repos = append(s.repos, dir)
		s.mu.Unlock()
	}
	entries, err := sourceContext(s.ctx, dir)
	if s.newSource != nil && (skipSDK(dir) || slices.ContainsFunc(entries, func(e os.DirEntry) bool { return e.IsDir() && e.Name() == "conda-meta" })) && s.newSource(dir) {
		return
	}
	if depth == 0 && err == nil {
		s.mu.Lock()
		s.result.ReadableRoot = true
		s.mu.Unlock()
	}
	a.bad = err != nil
	if err != nil {
		s.warn(err)
		return
	}
	for _, e := range entries {
		if s.ctx.Err() != nil {
			return
		}
		name := e.Name()
		if runtime.GOOS == "darwin" && name == "node_modules" && (e.IsDir() || e.Type()&os.ModeSymlink != 0) {
			s.mu.Lock()
			s.bunRoots = append(s.bunRoots, filepath.Join(dir, name))
			s.mu.Unlock()
		}
		if e.Type().IsRegular() && name != ".git" {
			if f, err := e.Info(); err == nil {
				a.visible = a.visible || !strings.HasPrefix(name, ".")
				switch name {
				case "package.json", "pyproject.toml", "setup.py", "go.mod", "Cargo.toml", "pom.xml", "build.gradle", "pubspec.yaml":
					a.projectMarker = true
				}
				if runtime.GOOS == "darwin" && finderFile(e) {
					work := time.Now()
					if st, err := os.Lstat(dir); err == nil && st.IsDir() {
						work, _ = folderActivity(entries, st.ModTime(), time.Time{}, true)
					}
					a.include(f.ModTime(), work)
				} else {
					a.add(f.ModTime())
				}
			} else {
				a.bad = true
			}
		}
		if !e.IsDir() || check.Synced(name) || name == "vendor" || name == "Pods" {
			continue
		}
		path := filepath.Join(dir, name)
		s.collectReport(path)
		if !expand && !s.routes[path] {
			continue
		}
		r, known := lookupRule(name)
		if staged(name) {
			r = rule{kind: Build, rebuildable: true}
			known = true
		} else if known {
			known = s.matches(path, r)
		}
		if !known {
			if k, ok := outputContext(s.ctx, path); ok {
				r = rule{kind: k, rebuildable: true}
				known = true
			}
		}
		if known {
			root, err := project(dir)
			if err != nil {
				s.warn(err)
			}
			if root == "" {
				root = dir
				if platformProject != nil {
					root = platformProject(s, dir)
				}
			}
			item := Item{
				ID:   fmt.Sprintf("%x", sha256.Sum256([]byte(path))),
				Path: path, Project: Project{Root: root, Name: filepath.Base(root), Agents: append([]string{}, s.projects[root]...)},
				Agent: s.owner(path), Kind: r.kind,
				Rebuildable: r.rebuildable, DeleteMode: Permanent,
			}
			if err != nil {
				item.Protected = "unknown project"
			}
			s.add(item)
			continue
		}
		if platformItem != nil && platformItem(s, dir, path) {
			continue
		}
		if strings.HasPrefix(name, ".") && name != ".angular" {
			for _, p := range s.plugins {
				if p.RepoRelative != "" && filepath.Dir(filepath.FromSlash(p.RepoRelative)) == name {
					wt := filepath.Join(dir, p.RepoRelative)
					info, err := os.Lstat(wt)
					if err == nil && info.IsDir() {
						s.mu.Lock()
						s.result.Roots = append(s.result.Roots, wt)
						s.mu.Unlock()
						s.pool.Add(func() { s.visitPath(wt, depth+2, expand) })
					} else if err != nil && !os.IsNotExist(err) {
						s.warn(err)
					}
				}
			}
			continue
		}
		s.pool.Add(func() { s.visitPath(path, depth+1, expand) })
	}
}

func excluded(root string) bool {
	for p := root; filepath.Dir(p) != p; p = filepath.Dir(p) {
		name := filepath.Base(p)
		if name == "vendor" || name == "Pods" || check.Synced(name) {
			return true
		}
	}
	return false
}

// Explicit roots may be aliases. Below the resolved root we never follow links.
func (s *scanner) resolveRoot(root string) (string, error) {
	if excluded(root) {
		return "", nil
	}
	real, err := filepath.EvalSymlinks(root)
	if err != nil || excluded(real) {
		return "", err
	}
	for p := real; filepath.Dir(p) != p; p = filepath.Dir(p) {
		if _, ok := outputContext(s.ctx, p); ok {
			return "", nil
		}
		if r, ok := lookupRule(filepath.Base(p)); ok && s.matches(p, r) {
			return "", nil
		}
	}
	return real, nil
}

func Run(home string, config appdir.Config, roots []string) Result {
	return RunWithDiscovery(home, config, roots, true)
}

func RunWithDiscovery(home string, config appdir.Config, roots []string, discover bool) Result {
	return newScanner().run(context.Background(), home, config, roots, discover, nil, nil, nil)
}

// RunWatched scans the usual places and reports how far it is.
func RunWatched(home string, config appdir.Config, watch func(Progress)) Result {
	return newScanner().run(context.Background(), home, config, nil, true, watch, nil, nil)
}

// Selection contains identities only. Paths never become search roots.
type Selection struct {
	Since    time.Time
	Paths    []string
	Projects []string // looked at in full
	IDs      map[string]bool
	Repos    map[string]bool
	Progress func(done, total int)
}

func RunContext(ctx context.Context, home string, config appdir.Config, watch func(Progress), sel *Selection) Result {
	return newScanner().run(ctx, home, config, nil, true, watch, sel, nil)
}

// RunDisplay permits reuse only for an automatic UI refresh.
func RunDisplay(ctx context.Context, home string, config appdir.Config, watch func(Progress), prior map[string]Item) Result {
	return newScanner().run(ctx, home, config, nil, true, watch, nil, prior)
}

var collectStorage func(*scanner)
var allocatedSize func(string) (int64, error)

func (s *scanner) run(ctx context.Context, home string, config appdir.Config, roots []string, discover bool, watch func(Progress), sel *Selection, prior map[string]Item) Result {
	s.ctx = ctx
	s.personalEnabled = config.Preferences.PersonalFolders
	s.times = map[string]activity{}
	s.home = home
	s.watch = watch
	s.pool = crew.New()
	s.linkedDirs = map[string]string{}
	s.result.Found = s.roots(home, config, roots, discover)
	// A Bun cache is shared across projects. Checking only its own path
	// would miss links from unselected projects. Rediscover the same roots
	// but keep the normal selection filter before measuring.
	allRoots := sel == nil
	if runtime.GOOS == "darwin" && sel != nil {
		if h, err := filepath.EvalSymlinks(home); err == nil {
			allRoots = sel.IDs[fmt.Sprintf("%x", sha256.Sum256([]byte(appdir.ToolCaches(h)["bun"])))]
		}
	}
	if sel != nil {
		// Hints may prune a walk but never authorize an access. Only enter
		// directories reached from current roots through normal discovery.
		s.routes = map[string]bool{}
		s.expand = map[string]bool{}
		for _, path := range sel.Paths {
			if !filepath.IsAbs(path) {
				continue
			}
			s.expand[filepath.Dir(path)] = true
			for d := path; d != filepath.Dir(d); d = filepath.Dir(d) {
				s.routes[d] = true
			}
		}
		for _, dir := range sel.Projects {
			s.expand[dir] = true
		}
	}
	for _, r := range s.result.Found {
		if allRoots || s.routes[r.Path] {
			s.pool.Add(func() { s.visitPath(r.Path, 0, allRoots) })
		}
	}
	s.pool.RunContext(ctx, crew.Size())
	if ctx.Err() == nil {
		s.linked()
	}
	if ctx.Err() != nil {
		return Result{}
	}
	slices.Sort(s.result.Roots)
	slices.Sort(s.result.Warnings)
	var tempScan *scanner
	var tempDone sync.WaitGroup
	if len(roots) == 0 {
		s.records(false)
		if s.usageOnly {
			return s.measureUsage(config)
		}
		if sel != nil {
			// New records get a separate budget so old sessions cannot crowd them
			// out. Also recheck older evidence: the saved timestamp is not trusted.
			s.recentEvidence(sel.Since)
		}
		s.evidence()
		// Only manual temporary choices need command evidence. Overlap
		// independent filesystem work with normal project and cache measurement.
		if !s.background && s.preview == nil && addTemps != nil && discover && inventoryBases != nil && ctx.Err() == nil {
			tempScan = &scanner{ctx: ctx, home: home, tempCalls: s.tempCalls, inventoryRoots: inventoryBases(home)}
			tempDone.Add(1)
			defer tempDone.Wait()
			go func() { defer tempDone.Done(); addTemps(tempScan, sel) }()
		}
		s.tools(allRoots, sel)
		s.agentCleanup()
		for k := range s.result.Items {
			i := &s.result.Items[k]
			if i.Kind != ToolCache || i.DirectCleanup() {
				continue
			}
			if why := i.CheckScope(home, config.Protect); why != "" {
				i.Protected = why
			}
			old := prior[i.Path]
			age := time.Since(old.MeasuredAt)
			if !(runtime.GOOS == "darwin" && (i.Tool == "go-mod" || i.Tool == "bun" || i.Tool == "brew")) && old.Kind == ToolCache && old.Tool == i.Tool && old.Path == i.Path && old.Size.Status == "complete" && age >= 0 && age < 6*time.Hour {
				i.Size, i.LastActivity, i.MeasuredAt = old.Size, old.LastActivity, old.MeasuredAt
			}
		}
	}
	if ctx.Err() != nil {
		return Result{}
	}
	if runtime.GOOS == "darwin" {
		count := len(s.result.Items)
		if len(roots) > 0 && discover {
			s.records(true)
			s.records(false)
		}
		s.groupLoose()
		// Explicit roots use session activity without returning session files.
		for _, v := range s.result.Items[count:] {
			if v.Kind == AgentSession && s.visited[v.Project.Root] {
				a := s.times[v.Project.Root]
				if f, e := os.Lstat(v.Path); e == nil {
					a.add(f.ModTime())
				} else {
					a.bad = true
				}
				s.times[v.Project.Root] = a
			}
		}
		s.result.Items = s.result.Items[:count]
	}
	if sel != nil {
		// Re-read session metadata rather than relying on timestamps in an untrusted snapshot.
		var trees []string
		for _, v := range s.result.Items {
			if v.Kind == Worktree && sel.IDs[v.ID] {
				trees = append(trees, v.Path)
			}
		}
		s.result.Items = slices.DeleteFunc(s.result.Items, func(v Item) bool {
			if sel.IDs[v.ID] || v.Kind == AgentSession {
				return false
			}
			for _, tree := range trees {
				if contains(tree, v.Path) {
					return false
				}
			}
			return true
		})
		s.repos = slices.DeleteFunc(s.repos, func(repo string) bool { return !sel.Repos[repo] })
	}
	if collectStorage != nil && sel == nil && discover && len(roots) == 0 {
		collectStorage(s)
	}
	items := s.result.Items
	sort.Slice(items, func(i, j int) bool {
		if items[i].Project.Root != items[j].Project.Root {
			return items[i].Project.Root < items[j].Project.Root
		}
		return items[i].Path < items[j].Path
	})
	for i := range items {
		if Protected(config.Protect, items[i]) {
			items[i].Protected = "白名单"
		}
	}
	// Git and size checks read the same checkout, but must never write
	// the same Item concurrently. Join before publishing the final result.
	slices.Sort(s.repos)
	groups := make([][]Branch, len(s.repos))
	gitItems := make(map[int]*Item)
	ignored := make(map[int]map[string]Item)
	jobs := crew.New()
	for n, r := range s.repos {
		jobs.Add(func() { groups[n] = s.oldBranches(ctx, r, config) })
	}
	for n, v := range items {
		if v.Kind == Worktree && v.WorkspaceState == "" {
			gitItems[n] = &v
			found := map[string]Item{}
			ignored[n] = found
			jobs.Add(func() { v.Protected = checkWorktree(ctx, home, &v, found) })
		}
	}
	// Read supplemental activity alongside existing Git and size jobs, but
	// only apply it after both have finished computing the original defaults.
	var restrict func()
	if platformDefaults != nil {
		restrict = platformDefaults(s, config, discover, len(roots) > 0, jobs)
	}
	var gitDone sync.WaitGroup
	gitDone.Go(func() { jobs.RunContext(ctx, crew.Size()) })
	if watch == nil {
		var mu sync.Mutex
		count := 0
		measureContext(ctx, &s.result, func(i, _ int) {
			if sel != nil && sel.Progress != nil && sel.IDs[items[i].ID] {
				mu.Lock()
				count++
				sel.Progress(count, len(sel.IDs))
				mu.Unlock()
			}
		})
	} else {
		// Keep immutable discovery data separate from concurrent measurement.
		s.snapshot = slices.Clone(items)
		s.sizes = map[int]int64{}
		s.publish(Progress{Total: len(items)}, true)
		measureContext(ctx, &s.result, func(i, _ int) {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.sizes[i] = items[i].Size.Estimate()
			s.publish(Progress{Done: len(s.sizes), Total: len(items)}, false)
		})
		if ctx.Err() != nil {
			gitDone.Wait()
			return Result{}
		}
		// Hard links have now been assigned in stable order.
		for i, v := range items {
			s.sizes[i] = v.Size.Estimate()
		}
		s.publish(Progress{Done: len(items), Total: len(items)}, true)
	}
	if ctx.Err() == nil {
		for dir, a := range s.times {
			if a.bad {
				s.result.Unread = append(s.result.Unread, dir)
			}
		}
		s.activity()
	}
	gitDone.Wait()
	if ctx.Err() != nil {
		return Result{}
	}
	for n, v := range gitItems {
		if strings.Contains(v.Protected, "Git 状态查询超时") && ctx.Err() == nil {
			retry := items[n]
			ignored[n] = map[string]Item{}
			retry.Protected = checkWorktree(context.WithValue(ctx, statusRetry{}, true), home, &retry, ignored[n])
			gitItems[n] = &retry
		}
	}
	if restrict != nil {
		restrict()
	}
	if len(ignored) > 0 {
		measured := make(map[string]Item, len(items))
		for _, child := range items {
			if child.Kind == Dependency || child.Kind.BuildLike() {
				measured[child.Path] = child
			}
		}
		for n, roots := range ignored {
			if reason := checkIgnoredContents(ctx, roots, measured, &s.result); reason != "" && gitItems[n].Protected == "" {
				gitItems[n].Protected = reason
			}
		}
	}
	for i := range items {
		item := &items[i]
		if item.Kind == Worktree {
			for _, child := range items {
				if child.Kind != Worktree && child.Protected != "" && contains(item.Path, child.Path) && !strings.Contains(item.Protected, child.Protected) && !TrackedBuild(ctx, *item, child) {
					item.Protected = strings.Trim(item.Protected+"；内部产物："+child.Protected, "；")
				}
			}
			v := gitItems[i]
			if v == nil {
				continue
			}
			item.DirtyFiles, item.Unpushed, item.IgnoredPaths = v.DirtyFiles, v.Unpushed, v.IgnoredPaths
			if v.DeleteMode == GitWorktreeRemove && (v.InteractiveOnly || len(v.npmLocks) > 0) {
				item.InteractiveOnly = true
				item.Notice = v.Notice
			}
			if v.DeleteMode == Trash {
				at, err := time.Parse(time.RFC3339Nano, item.ProjectActivity)
				if err != nil || item.LastActivity.IsZero() || time.Since(at) < 24*time.Hour || time.Since(item.LastActivity) < 24*time.Hour {
					v.Protected = strings.Trim(v.Protected+"；存在未提交或未跟踪改动或忽略的非产物，闲置不足一天或活动未知", "；")
				} else {
					item.DeleteMode, item.InteractiveOnly, item.Notice = Trash, true, v.Notice
				}
			}
			if v.WorkspaceState == "locked" {
				item.WorkspaceState = v.WorkspaceState
				item.LockReason = v.LockReason
				item.ProgramState = v.ProgramState
				item.lockPath, item.lockIdentity = v.lockPath, v.lockIdentity
				if v.Protected != "" || item.Protected != "" || !item.MayUnlock() {
					item.DeleteMode = ReportOnly
				} else {
					item.Notice = "确认后先解除 Claude Code 遗留的锁，再移除工作区"
				}
				item.DefaultSelected = false
			}
			item.Head, item.Branch, item.Merged, item.MergedInto = v.Head, v.Branch, v.Merged, v.MergedInto
			if v.Protected != "" && !strings.Contains(item.Protected, v.Protected) {
				item.Protected = strings.Trim(item.Protected+"；"+v.Protected, "；")
			}
		}
	}
	s.result.Branches = []Branch{}
	for _, group := range groups {
		s.result.Branches = append(s.result.Branches, group...)
	}

	if applyOrigins != nil && sel == nil && len(roots) == 0 && ctx.Err() == nil {
		applyOrigins(s)
	}
	if sel != nil {
		s.result.Items = slices.DeleteFunc(items, IsRecord)
		s.result.Recount()
	}
	if runtime.GOOS == "darwin" {
		for j, v := range s.result.Items {
			if HeldItem(home, v) {
				const kept = "应用数据、验证或恢复目录，保留"
				// Preserve tool-specific probe failures separately from retention policy.
				if v.Kind == ToolCache {
					s.result.Items[j].Notice = kept
				} else {
					s.result.Items[j].Protected = kept
				}
				s.result.Items[j].DefaultSelected = false
				s.result.Items[j].DeleteMode = ReportOnly
			}
		}
		s.result.Recount()
	}
	if s.preview != nil && addTemps != nil && (len(s.tempCalls) > 0 || len(s.inventoryRoots) > 0) && ctx.Err() == nil {
		partial := s.result
		partial.Items = slices.Clone(partial.Items)
		s.preview(partial)
		tempScan = &scanner{ctx: ctx, home: home, tempCalls: s.tempCalls, inventoryRoots: s.inventoryRoots, preview: s.preview}
		addTemps(tempScan, nil)
	}
	if tempScan != nil {
		tempDone.Wait()
		if ctx.Err() != nil {
			return Result{}
		}
		original := s.result.Items
		overlap := map[string]bool{}
		for _, v := range tempScan.result.Items {
			root := v.ActivityRoot
			if _, ok := overlap[root]; !ok {
				overlap[root] = slices.ContainsFunc(original, func(i Item) bool { return contains(root, i.Path) || contains(i.Path, root) })
			}
			if overlap[root] {
				continue
			}
			if Protected(config.Protect, v) {
				v.Protected = "白名单"
			}
			s.result.Items = append(s.result.Items, v)
			s.result.TotalBytes += v.Size.Bytes
		}
	}
	if inventory != nil && len(s.inventoryRoots) > 0 && ctx.Err() == nil {
		inventory(s)
	}
	return s.result
}

func RunBackground(ctx context.Context, home string, c appdir.Config) Result {
	s := newScanner()
	s.background = runtime.GOOS == "darwin"
	return s.run(ctx, home, c, nil, true, nil, nil, nil)
}
