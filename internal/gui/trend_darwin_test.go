package gui

import (
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/history"
	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"github.com/zixin947/ajk/internal/trend"
	"testing"
	"time"
)

func TestRestoreCleaned(t *testing.T) {
	h := testenv.Home(t)
	p, e := appdir.Resolve()
	mustV(t, e)
	cfg, e := p.ReadConfig()
	mustV(t, e)
	r := scan.Result{Schema: 1, ReadableRoot: true, Roots: []string{h}, Items: []scan.Item{{Kind: scan.ToolCache, Size: scan.Size{Bytes: 10e9}}}}
	trend.Record(p, r, time.Now().Add(-48*time.Hour), true)
	a := api{result: &r, scannedAt: time.Now().Add(-time.Hour).Format(time.RFC3339)}
	j, e := history.Start(p.HistoryFile(), "a")
	mustV(t, e)
	mustV(t, j.Write(history.Event{Type: "item", Kind: scan.ToolCache, ID: "cache", Path: h, ContentBytes: 1e9, Result: &safety.Result{Bytes: 1e9}}))
	mustV(t, j.Close())
	r.Items[0].Size.Bytes = 9e9
	a.save(p, cfg)
	_, b := newHandler(Options{})
	if b.trend == nil || b.trend.Cleaned != 1e9 || b.trend.Added != 0 {
		t.Fatal(b.trend)
	}
}
