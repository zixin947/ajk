package scan

import (
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/zixin947/ajk/internal/crew"
	"github.com/zixin947/ajk/internal/safety/check"
)

type key struct{ device, inode uint64 }
type links map[key]int64

// tally gathers one item's size. Folders of the same item are read side by
// side, so every change to it goes through the lock.
type tally struct {
	mu                   sync.Mutex
	item                 *Item
	shared               links
	deadline             time.Time
	incomplete, observed bool
	reason, where        string
	left                 int
	bytes                int64
	newest               time.Time
}

// measureLimit is how long one item may take before its size counts as partial.
var measureLimit = 30 * time.Second

func measure(result *Result, done func(int)) {
	items := result.Items
	shared := make([]links, len(items))
	pool := crew.New()
	var finished atomic.Int64
	for i := len(items) - 1; i >= 0; i-- {
		pool.Add(func() {
			t := &tally{item: &items[i], shared: links{}, left: 1}
			t.weigh(pool, func() {
				shared[i] = t.shared
				done(int(finished.Add(1)))
			})
		})
	}
	pool.Run(crew.Size())
	// Assign hard links in stable item order, independent of worker scheduling.
	seen := map[key]bool{}
	cutoff := time.Now().Add(-7 * 24 * time.Hour)
	for i := range items {
		item := &items[i]
		for k, n := range shared[i] {
			if !seen[k] {
				seen[k] = true
				item.Size.Bytes += n
			}
		}
		item.DefaultSelected = item.Kind != ToolCache && item.Rebuildable && item.Protected == "" && item.Size.Status == "complete" && (staged(filepath.Base(item.Path)) || !item.LastActivity.After(cutoff))
		if IsRecord(*item) {
			item.DefaultSelected = item.Protected == "" && item.Size.Status == "complete" && time.Since(item.LastActivity) > 30*24*time.Hour
		}
		nested := false
		for _, parent := range items {
			if (parent.Kind == Worktree || item.Kind == AgentFile && (parent.Kind == Build || parent.Kind == Dependency)) && parent.Path != item.Path && contains(parent.Path, item.Path) {
				nested = true
				break
			}
		}
		if !nested {
			result.TotalBytes += item.Size.Bytes
		}
		if item.DefaultSelected {
			result.ReclaimableBytes += item.Size.Bytes
		}
	}
}

func (t *tally) weigh(pool *crew.Crew, end func()) {
	item := t.item
	fp, err := check.Capture(item.Path)
	if err != nil {
		item.Protected = "目录指纹未知"
		item.Size.Status = "unknown"
		end()
		return
	}
	item.Fingerprint = fp
	t.deadline = time.Now().Add(measureLimit)
	finish := func() {
		item.Size.Status = "complete"
		if item.Protected == "" {
			item.Protected = t.reason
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
		part := tally{item: item, shared: links{}}
		if part.entry(item.Path, fs.FileInfoToDirEntry(info), 0) {
			t.merge(&part)
			t.folder(pool, item.Path, 0, finish)
			return
		}
		t.merge(&part)
	case IsRecord(*item) || item.Kind == AgentFile:
		part := tally{item: item, shared: links{}}
		part.entry(item.Path, fs.FileInfoToDirEntry(info), 0)
		t.merge(&part)
		t.observed = false
	default:
		t.incomplete = true
	}
	finish()
}

// folder reads one directory, adds up its files and queues the folders in it.
func (t *tally) folder(pool *crew.Crew, dir string, depth int, finish func()) {
	part := tally{item: t.item, shared: links{}}
	var next []func()
	if time.Now().After(t.deadline) {
		part.incomplete = true
	} else {
		entries, err := os.ReadDir(dir)
		if err != nil {
			part.incomplete = true
		}
		for n, d := range entries {
			if n%512 == 511 && time.Now().After(t.deadline) {
				part.incomplete = true
				break
			}
			path := filepath.Join(dir, d.Name())
			if part.entry(path, d, depth+1) {
				next = append(next, func() { t.folder(pool, path, depth+1, finish) })
			}
		}
	}
	t.mu.Lock()
	t.merge(&part)
	t.left += len(next) - 1
	last := t.left == 0
	t.mu.Unlock()
	pool.Add(next...)
	if last {
		finish()
	}
}

func (t *tally) merge(part *tally) {
	t.item.Size.Bytes += part.bytes
	if part.newest.After(t.item.LastActivity) {
		t.item.LastActivity = part.newest
	}
	for k, n := range part.shared {
		t.shared[k] = n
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
	if !(item.Kind == Worktree && path == filepath.Join(item.Path, ".git")) {
		if reason := check.Entry(d.Name(), item.Kind == Build); reason != "" && (t.reason == "" || path < t.where) {
			t.reason, t.where = reason, path
		}
	}
	if d.Type()&fs.ModeSymlink != 0 {
		return false
	}
	if d.IsDir() && (check.Synced(d.Name()) || depth > 128) {
		t.incomplete = true
		return false
	}
	info, err := d.Info()
	if err != nil {
		t.incomplete = true
		return false
	}
	if info.ModTime().After(t.newest) {
		t.newest = info.ModTime()
	}
	if d.IsDir() {
		return true
	}
	if info.Mode().IsRegular() {
		k, err := linkKey(info, path)
		if err != nil {
			t.incomplete = true
			return false
		}
		if k == (key{}) {
			t.bytes += info.Size()
		} else {
			t.shared[k] = info.Size()
		}
	}
	t.observed = true
	return false
}
