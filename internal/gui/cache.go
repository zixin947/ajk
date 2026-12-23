package gui

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/trend"
	"os"
	"time"
)

type snapshot struct {
	Format                    int
	Version, Scope, ScannedAt string
	Result                    scan.Result
	Roots                     []string
	Found                     []scan.Root
}

func scope(c appdir.Config) string {
	b, _ := json.Marshal([]any{append([]string{}, c.Roots...), c.Preferences.Agents})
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
	a.result.Roots = s.Roots
	a.found = s.Found
	a.protect(c)
	stamp, _ := time.Parse(time.RFC3339, s.ScannedAt)
	a.trend = trend.Record(paths, *a.result, stamp, false)
}
func (a *api) protect(c appdir.Config) {

	r := a.result
	r.ReclaimableBytes = 0
	for n, v := range r.Items {
		if scan.IsRecord(v) {
			r.Items[n].DefaultSelected = false
			r.Items[n].DeleteMode = scan.ReportOnly
		}
		if scan.Protected(c.Protect, v) {
			r.Items[n].Protected = "白名单"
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
	e = json.NewEncoder(f).Encode(snapshot{2, a.opts.Version, scope(c), a.scannedAt, *a.result, a.result.Roots, a.found})
	if e == nil {
		e = f.Sync()
	}
	if err := f.Close(); e == nil && err == nil {
		_ = os.Rename(f.Name(), paths.LastScan())
	}
}
