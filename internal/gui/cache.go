package gui

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/trend"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

func snapshotFormat() int {
	if runtime.GOOS == "darwin" {
		return 4
	}
	return 2
}

type snapshot struct {
	Largest                   map[string]scan.Largest `json:",omitempty"`
	AgentTrend                []trend.AgentGrowth     `json:",omitempty"`
	Meter                     *scan.Meter             `json:",omitempty"`
	Unread                    []string
	Measurements              map[string]time.Time
	Format                    int
	Version, Scope, ScannedAt string
	Result                    scan.Result
	Roots                     []string
	Found                     []scan.Root
}

func scope(c appdir.Config) string {
	b, _ := json.Marshal([]any{append([]string{}, c.Roots...), c.Preferences.Agents})
	if c.Preferences.PersonalFolders {
		b = append(b, 1)
	}
	return fmt.Sprintf("%x", sha256.Sum256(b))
}
func (a *api) restore() {
	paths, e := appdir.Resolve()
	if e != nil {
		return
	}
	c, e := paths.ReadConfig()
	if e != nil {
		return
	}
	b, e := os.ReadFile(paths.LastScan())
	if e != nil {
		return
	}
	var s snapshot
	if json.Unmarshal(b, &s) != nil || s.Format != snapshotFormat() || runtime.GOOS == "darwin" && s.Meter == nil || s.Version != a.opts.Version || s.Scope != scope(c) || s.Result.Schema != 1 || s.Result.Items == nil {
		return
	}
	if _, e = time.Parse(time.RFC3339, s.ScannedAt); e != nil {
		return
	}
	a.stale = true
	a.scannedAt = s.ScannedAt
	a.scopeKey = s.Scope
	a.scanID = "cached"
	a.result = &s.Result
	if s.Meter != nil {
		a.result.Meter = *s.Meter
	}
	// Legacy npm rows included siblings that npm never removes.
	before := len(a.result.Items)
	a.result.Items = slices.DeleteFunc(a.result.Items, func(i scan.Item) bool {
		return i.Kind == scan.ToolCache && (i.Tool == "npm" || strings.HasPrefix(i.Tool, "npm-t3")) && filepath.Base(i.Path) != "_cacache"
	})
	if len(a.result.Items) != before {
		a.result.Recount()
	}
	for k, i := range a.result.Items {
		if runtime.GOOS == "darwin" && i.Agent != "" && i.UsageKind() != "" && filepath.IsAbs(i.Path) {
			for _, f := range s.Largest[i.ID] {
				rel, err := filepath.Rel(i.Path, f.Path)
				if err == nil && filepath.IsLocal(rel) && filepath.Clean(f.Path) == f.Path && f.Bytes <= i.Size.Bytes {
					a.result.Items[k].Largest.Add(scan.LargeFile{Path: f.Path, Bytes: f.Bytes})
				}
			}
		}
		if i.Kind == scan.ToolCache {
			i.MeasuredAt = s.Measurements[i.Path]
			a.result.Items[k] = i
		}
	}
	a.result.Roots = s.Roots
	a.result.Unread = s.Unread
	a.found = s.Found
	a.protect(c)
	a.result.ApplyToolPreferences(c.Preferences.ManualTools, false)
	a.trend = trend.Restore(paths, *a.result, time.Now(), s.AgentTrend)
}
func (a *api) protect(c appdir.Config) {

	r := a.result
	r.ReclaimableBytes = 0
	for n, v := range r.Items {
		if v.WorkspaceState != "" && !v.Unlockable || scan.IsRecord(v) {
			r.Items[n].DefaultSelected = false
			r.Items[n].DeleteMode = scan.ReportOnly
		}
		if v.Kind == scan.AgentCache && v.StorageKind == "blob" && a.stale {
			r.Items[n].BlobState = "unknown"
			r.Items[n].Protected = "上次扫描的临时文件需要重新扫描"
		}
		if scan.Protected(c.Protect, v) {
			r.Items[n].Protected = "白名单"
			r.Items[n].Holders = nil
			r.Items[n].DefaultSelected = false
		} else if v.Protected == "白名单" && a.stale {
			r.Items[n].Protected = "等待复核"
		}
		r.Items[n].ProtectBlob()
		if r.Items[n].DefaultSelected {
			r.ReclaimableBytes += v.Size.Estimate()
		}
	}
}
func (a *api) save(paths appdir.Paths, c appdir.Config) {
	if a.result == nil || os.MkdirAll(paths.Cache, 0700) != nil {
		return
	}
	f, e := os.CreateTemp(paths.Cache, ".last-*")
	if e != nil {
		return
	}
	defer os.Remove(f.Name())
	times := map[string]time.Time{}
	for _, i := range a.result.Items {
		if i.Kind == scan.ToolCache {
			times[i.Path] = i.MeasuredAt
		}
	}
	s := snapshot{Unread: a.result.Unread, Measurements: times, Format: snapshotFormat(), Version: a.opts.Version, Scope: scope(c), ScannedAt: a.scannedAt, Result: *a.result, Roots: a.result.Roots, Found: a.found}
	if runtime.GOOS == "darwin" {
		s.Meter = &a.result.Meter
		s.Largest = largestFiles(a.result)
		if a.trend != nil {
			s.AgentTrend = a.trend.Agents
		}
	}
	e = json.NewEncoder(f).Encode(s)
	if e == nil {
		e = f.Sync()
	}
	if err := f.Close(); e == nil && err == nil {
		_ = os.Rename(f.Name(), paths.LastScan())
	}
}

// Only retain the three visible files per agent and category, keyed by their
// original item. Reveal IDs are minted again for each in-memory usage index.
func largestFiles(r *scan.Result) map[string]scan.Largest {
	type group struct{ agent, kind string }
	top := map[group]scan.Largest{}
	for c := range r.Occupancy {
		if c.Item == nil || c.Kind == "model" || len(c.Item.Largest) == 0 {
			continue
		}
		key := group{c.Agent, c.Kind}
		list := top[key]
		for _, f := range c.Item.Largest {
			list.Add(scan.LargeFile{Path: f.Path, Bytes: f.Bytes})
		}
		top[key] = list
	}
	out := map[string]scan.Largest{}
	for c := range r.Occupancy {
		if c.Item == nil || len(c.Item.Largest) == 0 {
			continue
		}
		for _, f := range top[group{c.Agent, c.Kind}] {
			if slices.ContainsFunc(c.Item.Largest, func(v scan.LargeFile) bool { return v.Path == f.Path }) {
				out[c.Item.ID] = append(out[c.Item.ID], f)
			}
		}
	}
	return out
}
