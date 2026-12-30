package scan

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/zixin947/ajk/internal/crew"
	"github.com/zixin947/ajk/internal/safety/check"
)

type key struct{ device, inode uint64 }
type footprint struct{ content, delta int64 }
type linkCount struct {
	path string
	footprint
	found, total uint64
	allocated    int64
}
type links map[key]linkCount

func (l links) record(k key, v linkCount) {
	if old, ok := l[k]; ok {
		if old.path < v.path {
			v.path = old.path
		}
		v.found += old.found
		if old.total != v.total || old.content != v.content {
			v.total = 0
		}
	}
	l[k] = v
}

func (s *Size) add(f footprint) {
	estimate := s.Estimate() + f.content + f.delta
	s.Bytes += f.content
	if estimate != s.Bytes {
		s.Freeable = &estimate
	} else {
		s.Freeable = nil
	}
}

// tally gathers one item's size. Folders of the same item are read side by
// side, so every change to it goes through the lock.
type tally struct {
	// Resolve the category once before workers start. Calling a value
	// receiver on the item while merging a sibling would copy mutable fields.
	trackUsage           bool
	largest              Largest
	allocated            int64
	issue                string
	exclude              map[string]bool
	files                int
	personal             PersonalFiles
	ctx                  context.Context
	mu                   sync.Mutex
	item                 *Item
	shared               links
	deadline             time.Time
	incomplete, observed bool
	reason, where        string
	left                 int
	bytes                footprint
	newest               time.Time
	work, directory      time.Time
	child                time.Time
}

// OutputDirectoryTime is the interactive measurement clock. Execution always reads the real timestamps.
var OutputDirectoryTime = directoryTime

var allocatedBlocks func(string, os.FileInfo) (int64, error)
var readFolder = os.ReadDir
var cancellableRead func(context.Context, string) ([]os.DirEntry, error)

// measureLimit is how long one item may take before its size counts as partial.
var measureLimit = 30 * time.Second

func measure(result *Result, done func(int)) {
	measureLive(result, func(_, n int) { done(n) })
}
func measureLive(result *Result, done func(int, int)) {
	measureContext(context.Background(), result, done)
}
func measureContext(ctx context.Context, result *Result, done func(int, int)) {
	items := result.Items
	shared := make([]links, len(items))
	order, mask := result.meterOrder()
	counts := make([]int, len(items))
	issues := make([]string, len(items))
	pool := crew.New()
	var finished atomic.Int64
	nestedRoots := map[string]int{}
	for i, item := range items {
		if !item.Kind.BuildLike() && item.Kind != Dependency {
			continue
		}
		for _, parent := range items {
			if parent.Kind == Worktree && parent.Path != item.Path && contains(parent.Path, item.Path) {
				nestedRoots[item.Path] = i
				break
			}
		}
	}
	started := make([]atomic.Bool, len(items))
	var start func(int, []walk)
	start = func(i int, parents []walk) {
		if !started[i].CompareAndSwap(false, true) {
			if len(parents) > 0 {
				folder(pool, items[i].Path, parents, nestedRoots, start)
			}
			return
		}
		items[i].worktreeReason = ""
		personal := items[i].newPersonalFiles(&items[i].worktreeReason)
		t := &tally{trackUsage: allocatedBlocks != nil && items[i].UsageKind() != "", ctx: ctx, item: &items[i], personal: personal, shared: links{}, left: 1}
		if items[i].Kind == AgentStorage {
			t.exclude = mask
		}
		t.weigh(pool, parents, nestedRoots, start, func() {
			if t.trackUsage {
				n := t.allocated
				items[i].Allocated = &n
				items[i].Largest = t.largest
			}
			issues[i] = t.issue
			counts[i] = t.files
			shared[i] = t.shared
			done(i, int(finished.Add(1)))
		})
	}
	var small []int
	for i := len(items) - 1; i >= 0; i-- {
		if IsRecord(items[i]) {
			small = append(small, i)
			continue
		}
		if _, ok := nestedRoots[items[i].Path]; !ok {
			pool.Add(func() { start(i, nil) })
		}
	}
	// Batch cheap file stats to avoid a queue round trip per session.
	for len(small) > 0 {
		n := min(16, len(small))
		batch := small[:n]
		small = small[n:]
		pool.Add(func() {
			for _, i := range batch {
				start(i, nil)
			}
		})
	}
	pool.RunContext(ctx, crew.Size())
	if ctx.Err() != nil {
		return
	}
	// An unreadable or timed-out parent must not suppress independent children.
	for _, i := range nestedRoots {
		if !started[i].Load() {
			pool.Add(func() { start(i, nil) })
		}
	}
	if len(nestedRoots) > 0 {
		pool.RunContext(ctx, crew.Size())
		if ctx.Err() != nil {
			return
		}
	}
	// Assign hard links in stable item order, independent of worker scheduling.
	seen := map[key]bool{}
	cutoff := time.Now().Add(-7 * 24 * time.Hour)
	for _, i := range order {
		item := &items[i]
		for k, n := range shared[i] {
			// Content has one global owner. Reclaimability depends on this item's scope.
			var content, estimate int64
			if !seen[k] {
				seen[k] = true
				counts[i]++
				if item.Allocated != nil {
					*item.Allocated += n.allocated
					item.Largest.Add(LargeFile{Path: n.path, Bytes: n.content})
				}
				content = n.content
			}
			if n.found == n.total {
				estimate = n.content + n.delta
			}
			item.Size.add(footprint{content, estimate - content})
		}
		if item.Kind == ToolCache && item.Tool == "xcode-derived" && (item.LastActivity.IsZero() || time.Since(item.LastActivity) < 7*24*time.Hour) {
			item.DeleteMode = ReportOnly
			if item.Protected == "" {
				item.Protected = "最近七天仍有使用或时间未知"
			}
		}
		if item.Kind == ToolCache && item.DirectCleanup() && (item.Protected != "" || item.Size.Status != "complete") {
			item.DeleteMode = ReportOnly
		}
		if item.Kind == ToolCache && (item.Tool == "uv" || len(item.ExtraPaths) > 0 || item.DeleteMode == ReportOnly) {
			// No reliable preflight size. Keep total occupancy out of cleanup plans.
			item.Size.Freeable = new(int64)
		}
		item.DefaultSelected = !item.AgentCleanup() && item.Kind != ToolCache && item.Rebuildable && item.Protected == "" && item.Size.Status == "complete" && (staged(filepath.Base(item.Path)) || !item.LastActivity.After(cutoff))
		if IsRecord(*item) {
			item.DefaultSelected = false
		}
	}
	result.finishMeter(counts, issues)
	result.Recount()
}

// Recount rebuilds totals after measurement or removal of nested items.
func (result *Result) Recount() {
	result.TotalBytes, result.ReclaimableBytes = 0, 0
	items := result.Items
	var parents []int
	storage := map[string]bool{}
	for n, v := range items {
		if v.Kind == AgentStorage {
			storage[v.Path] = true
		}
		if v.Kind == Worktree || v.Kind.BuildLike() || v.Kind == Dependency {
			parents = append(parents, n)
		}
	}
	for _, item := range items {
		nested := false
		if len(storage) > 0 && (item.Kind == AgentSession || item.Kind == AgentLog) {
			for d := item.Path; d != filepath.Dir(d); d = filepath.Dir(d) {
				if storage[d] {
					nested = true
					break
				}
			}
		}
		for _, n := range parents {
			parent := &items[n]
			if (parent.Kind == Worktree || item.Kind == AgentFile && (parent.Kind.BuildLike() || parent.Kind == Dependency)) && parent.Path != item.Path && contains(parent.Path, item.Path) {
				nested = true
				break
			}
		}
		if !nested {
			result.TotalBytes += item.Size.Bytes
		}
		if item.DefaultSelected {
			result.ReclaimableBytes += item.Size.Estimate()
		}
	}
}

type walk struct {
	t        *tally
	depth    int
	finish   func()
	modified time.Time
}

func (t *tally) weigh(pool *crew.Crew, parents []walk, nested map[string]int, start func(int, []walk), end func()) {
	defer func() {
		if len(parents) > 0 {
			folder(pool, t.item.Path, parents, nested, start)
		}
	}()
	item := t.item
	if item.WorkspaceState == "registration-only" {
		item.Size.Status = "unknown"
		end()
		return
	}
	fp, err := check.Capture(item.Path)
	if err != nil {
		if os.IsPermission(err) {
			t.issue = "denied"
		}
		item.Protected = "目录指纹未知"
		item.Size.Status = "unknown"
		end()
		return
	}
	item.Fingerprint = fp
	if item.Kind == ToolCache {
		if !item.MeasuredAt.IsZero() {
			end()
			return
		}
		item.MeasuredAt = time.Now()
		// Only the regular downloads in the verified manifest contribute.
		// Do not walk retained files or count a Cask alias twice.
		if item.brew != nil {
			item.Size = Size{Status: "complete"}
			for _, entry := range item.brew.Entries {
				if entry.Dir != "downloads" {
					continue
				}
				item.Size.Bytes += entry.Info.Size()
				if at := entry.Info.ModTime(); at.After(item.LastActivity) {
					item.LastActivity = at
				}
				t.files++
			}
			end()
			return
		}
	}
	t.deadline = time.Now().Add(measureLimit)
	finish := func() {
		item.Size.Status = "complete"
		if item.Protected == "" {
			item.Protected = t.reason
			if item.Protected == "" && t.personal != nil {
				item.Protected = t.personal.Finish(t.ctx)
				if p, ok := t.personal.(interface{ interactiveOnly() bool }); ok && p.interactiveOnly() {
					item.InteractiveOnly = true
				}
			}
		}
		if t.incomplete {
			item.Size.Status = "partial"
			if !t.observed {
				item.Size.Status = "unknown"
			}
			if item.Protected == "" {
				item.Protected = "incomplete measurement"
			}
		}
		end()
	}
	info, err := os.Lstat(item.Path)
	switch {
	case err != nil:
		t.incomplete = true
	case info.IsDir():
		part := tally{trackUsage: t.trackUsage, item: item, shared: links{}}
		if part.entry(item.Path, fs.FileInfoToDirEntry(info), 0) {
			t.merge(&part)
			parents = append(parents, walk{t, 0, finish, part.child})
			return
		}
		t.merge(&part)
	case IsRecord(*item) || item.Kind == AgentFile || item.Kind == AgentVersion:
		part := tally{trackUsage: t.trackUsage, item: item, shared: links{}}
		part.entry(item.Path, fs.FileInfoToDirEntry(info), 0)
		t.merge(&part)
		t.observed = false
	default:
		t.incomplete = true
	}
	finish()
}

// folder reads one directory, adds up its files and queues the folders in it.
func folder(pool *crew.Crew, dir string, walks []walk, nested map[string]int, start func(int, []walk)) {
	parts := make([]tally, len(walks))
	pending := make([]int, len(walks))
	active := make([]bool, len(walks))
	any := false
	for j, w := range walks {
		active[j] = time.Now().Before(w.t.deadline)
		any = any || active[j]
		parts[j] = tally{directory: w.modified, trackUsage: w.t.trackUsage, exclude: w.t.exclude, item: w.t.item, personal: w.t.personal, shared: links{}, incomplete: !active[j]}
		if !active[j] {
			parts[j].issue = "limit"
		}
	}
	var next []func()
	if any {
		var entries []os.DirEntry
		var err error
		ctx := walks[0].t.ctx
		if ctx.Done() != nil && cancellableRead != nil {
			entries, err = cancellableRead(ctx, dir)
		} else {
			entries, err = readFolder(dir)
		}
		if err != nil {
			for j := range parts {
				if os.IsPermission(err) {
					parts[j].issue = "denied"
				}
				parts[j].incomplete = true
			}
		}
		checkedFinder := false
		for n, d := range entries {
			if runtime.GOOS == "darwin" && !checkedFinder && finderFile(d) {
				checkedFinder = true
				for j, w := range walks {
					parts[j].directory, _ = folderActivity(entries, w.modified, time.Time{}, false)
				}
			}
			if n%512 == 511 {
				if walks[0].t.ctx.Err() != nil {
					return
				}
				any = false
				for j, w := range walks {
					if time.Now().After(w.t.deadline) {
						active[j] = false
						parts[j].issue = "limit"
						parts[j].incomplete = true
					}
					any = any || active[j]
				}
				if !any {
					break
				}
			}
			path := filepath.Join(dir, d.Name())
			// Share a single metadata lookup while keeping independent depth, deadline and safety rules.
			if len(walks) > 1 && d.Type()&fs.ModeSymlink == 0 {
				info, e := d.Info()
				if e == nil {
					d = fs.FileInfoToDirEntry(info)
				}
			}
			var sub []walk
			for j, w := range walks {
				if active[j] && parts[j].entry(path, d, w.depth+1) {
					sub = append(sub, walk{w.t, w.depth + 1, w.finish, parts[j].child})
					pending[j]++
				}
			}
			if len(sub) > 0 {
				next = append(next, func() {
					if i, ok := nested[path]; ok {
						start(i, sub)
					} else {
						folder(pool, path, sub, nested, start)
					}
				})
			}
		}
	}
	for j, w := range walks {
		t := w.t
		t.mu.Lock()
		t.merge(&parts[j])
		t.left += pending[j] - 1
		last := t.left == 0
		t.mu.Unlock()
		if last {
			w.finish()
		}
	}
	pool.Add(next...)
}

func (t *tally) merge(part *tally) {
	if part.issue != "" && (t.issue == "" || part.issue < t.issue) {
		t.issue = part.issue
	}
	t.files += part.files
	t.item.Size.add(part.bytes)
	t.allocated += part.allocated
	for _, f := range part.largest {
		t.largest.Add(f)
	}
	if part.directory.After(part.work) {
		part.work = part.directory
	}
	if part.work.After(t.item.outputWork) {
		t.item.outputWork = part.work
	}
	if part.newest.After(t.item.LastActivity) {
		t.item.LastActivity = part.newest
	}
	for k, n := range part.shared {
		t.shared.record(k, n)
	}
	t.incomplete = t.incomplete || part.incomplete
	t.observed = t.observed || part.observed
	// The first one by path, whichever folder was read first.
	if part.reason != "" && (t.reason == "" || part.where < t.where) {
		t.reason, t.where = part.reason, part.where
	}
}

// entry adds one file or folder and says whether to look inside it.
func (t *tally) entry(path string, d fs.DirEntry, depth int) bool {
	item := t.item
	if depth > 0 && t.exclude[path] {
		return false
	}
	if prefix := item.projectLogPrefix; prefix != "" && (depth == 1 || depth == 2) {
		if !d.IsDir() || depth == 2 && !strings.HasPrefix(d.Name(), prefix) {
			return false
		}
	}
	if !(item.Kind == Worktree && path == filepath.Join(item.Path, ".git")) {
		reason := item.ContentReason(path, d, t.personal)
		if depth == 1 && t.personal == nil && reason == "" {
			reason = item.RootFileReason(d)
		}
		if depth > 0 && reason == "" && item.Kind == ToolCache {
			reason = item.scanPackageEntry(path, d, depth)
		}
		if reason != "" && (t.reason == "" || path < t.where) {
			t.reason, t.where = reason, path
		}
	}
	if d.Type()&fs.ModeSymlink != 0 {
		return false
	}
	if d.IsDir() && (check.Synced(d.Name()) || depth > 128) {
		t.issue = "unsafe"
		if depth > 128 {
			t.issue = "limit"
		}
		t.incomplete = true
		return false
	}
	info, err := d.Info()
	if err != nil {
		if os.IsPermission(err) {
			t.issue = "denied"
		}
		t.incomplete = true
		return false
	}
	if info.ModTime().After(t.newest) {
		t.newest = info.ModTime()
	}
	if d.IsDir() {
		// Defer the directory clock until its own entries have been seen.
		t.child = OutputDirectoryTime(info)
		return true
	}
	if !(runtime.GOOS == "darwin" && finderFile(d)) && info.ModTime().After(t.work) {
		t.work = info.ModTime()
	}
	if info.Mode().IsRegular() {
		k, count, err := linkKey(info, path)
		if err != nil {
			t.incomplete = true
			return false
		}
		f := footprint{content: info.Size()}
		if item.StorageKind == "vm" && allocatedSize != nil {
			f.content, err = allocatedSize(path)
			if err != nil {
				t.incomplete = true
				return false
			}
		} else if m, ok := info.(interface{ privateSize() int64 }); ok && m.privateSize() >= 0 {
			f.delta = m.privateSize() - f.content
		}
		var allocated int64
		if t.trackUsage {
			allocated, err = allocatedBlocks(path, info)
			if err != nil {
				t.incomplete = true
				t.issue = "io"
			}
		}
		if k == (key{}) {
			t.allocated += allocated
			if t.trackUsage {
				t.largest.Add(LargeFile{Path: path, Bytes: f.content})
			}
			t.files++
			t.bytes.content += f.content
			t.bytes.delta += f.delta
		} else {
			t.shared.record(k, linkCount{path: path, footprint: f, found: 1, total: count, allocated: allocated})
		}
	}
	t.observed = true
	return false
}
