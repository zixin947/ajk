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
	"slices"
	"strings"
	"time"
)

type snapshot struct {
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
	if json.Unmarshal(b, &s) != nil || s.Format != 2 || s.Version != a.opts.Version || s.Scope != scope(c) || s.Result.Schema != 1 || s.Result.Items == nil {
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
	// Legacy npm rows included siblings that npm never removes.
	before := len(a.result.Items)
	a.result.Items = slices.DeleteFunc(a.result.Items, func(i scan.Item) bool {
		return i.Kind == scan.ToolCache && (i.Tool == "npm" || strings.HasPrefix(i.Tool, "npm-t3")) && filepath.Base(i.Path) != "_cacache"
	})
	if len(a.result.Items) != before {
		a.result.Recount()
	}
	for k, i := range a.result.Items {
		if i.Kind == scan.ToolCache {
			i.MeasuredAt = s.Measurements[i.Path]
			a.result.Items[k] = i
		}
	}
	a.result.Roots = s.Roots
	a.result.Unread = s.Unread
	a.found = s.Found
	a.protect(c)
	a.trend = trend.Record(paths, *a.result, time.Now(), false)
}
func (a *api) protect(c appdir.Config) {

	r := a.result
	r.ReclaimableBytes = 0
	for n, v := range r.Items {
		if v.WorkspaceState != "" && !v.Unlockable || scan.IsRecord(v) {
			r.Items[n].DefaultSelected = false
			r.Items[n].DeleteMode = scan.ReportOnly
		}
		if scan.Protected(c.Protect, v) {
			r.Items[n].Protected = "白名单"
			r.Items[n].Holders = nil
			r.Items[n].DefaultSelected = false
		} else if v.Protected == "白名单" && a.stale {
			r.Items[n].Protected = "等待复核"
		}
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
	e = json.NewEncoder(f).Encode(snapshot{a.result.Unread, times, 2, a.opts.Version, scope(c), a.scannedAt, *a.result, a.result.Roots, a.found})
	if e == nil {
		e = f.Sync()
	}
	if err := f.Close(); e == nil && err == nil {
		_ = os.Rename(f.Name(), paths.LastScan())
	}
}
