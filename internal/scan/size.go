package scan

import (
	"io/fs"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/zixin947/ajk/internal/safety/check"
)

type key struct{ device, inode uint64 }
type links map[key]int64

func measure(result *Result) {
	items := result.Items
	shared := make([]links, len(items))
	jobs := make(chan int)
	var wg sync.WaitGroup
	for range min(4, len(items)) {
		wg.Go(func() {
			for i := range jobs {
				shared[i] = weigh(&items[i], time.Now().Add(30*time.Second))
			}
		})
	}
	for i := range items {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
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

func weigh(item *Item, deadline time.Time) links {
	shared := links{}
	fp, err := check.Capture(item.Path)
	if err != nil {
		item.Protected = "目录指纹未知"
		item.Size.Status = "unknown"
		return shared
	}
	item.Fingerprint = fp
	incomplete, observed := false, false
	err = filepath.WalkDir(item.Path, func(path string, d fs.DirEntry, err error) error {
		if time.Now().After(deadline) {
			incomplete = true
			return fs.SkipAll
		}
		if err != nil {
			incomplete = true
			return nil
		}
		if path == item.Path && !d.IsDir() && !IsRecord(*item) && item.Kind != AgentFile {
			incomplete = true
			return fs.SkipAll
		}
		if item.Protected == "" && !(item.Kind == Worktree && path == filepath.Join(item.Path, ".git")) {
			item.Protected = check.Entry(d.Name(), item.Kind == Build)
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		if d.IsDir() && (check.Synced(d.Name()) || strings.Count(path[len(item.Path):], string(filepath.Separator)) > 128) {
			incomplete = true
			return fs.SkipDir
		}
		info, err := d.Info()
		if err != nil {
			incomplete = true
			return nil
		}
		if info.ModTime().After(item.LastActivity) {
			item.LastActivity = info.ModTime()
		}
		if info.Mode().IsRegular() {
			k, err := linkKey(info, path)
			if err != nil {
				incomplete = true
				return nil
			}
			if k == (key{}) {
				item.Size.Bytes += info.Size()
			} else {
				shared[k] = info.Size()
			}
		}
		if path != item.Path && !d.IsDir() {
			observed = true
		}
		return nil
	})
	item.Size.Status = "complete"
	if incomplete || err != nil {
		item.Size.Status = "partial"
		if !observed {
			item.Size.Status = "unknown"
		}
		if item.Protected == "" {
			item.Protected = "incomplete measurement"
		}
	}
	return shared
}
