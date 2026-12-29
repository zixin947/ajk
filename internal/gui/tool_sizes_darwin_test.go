package gui

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/history"
	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
)

func TestToolSizeRefresh(t *testing.T) {
	h, e := filepath.EvalSymlinks(testenv.Home(t))
	mustV(t, e)
	p, e := appdir.Resolve()
	mustV(t, e)
	c, e := p.ReadConfig()
	mustV(t, e)
	d := appdir.ToolCaches(h)["npm"]
	mustV(t, os.MkdirAll(d, 0700))
	write := func(n int) { mustV(t, os.WriteFile(filepath.Join(d, "entry"), make([]byte, n), 0600)) }
	write(100)
	r := scan.Run(h, c, nil)
	old := r.Items[0]
	if old.Size.Bytes != 100 || old.MeasuredAt.IsZero() {
		t.Fatal(old)
	}
	a := &api{result: &r, scannedAt: now()}
	a.save(p, c)
	_, a = newHandler(Options{})
	if !a.stale || a.result.Items[0].DefaultSelected {
		t.Fatal("old snapshot acquired a new default before scanning")
	}
	run := func(reuse bool) scan.Item {
		a.mu.Lock()
		a.beginScan(p, c, h, reuse)
		job := a.scanning
		a.mu.Unlock()
		if job == nil {
			t.Fatal("scan blocked")
		}
		<-job.done
		return a.result.Items[0]
	}
	write(200)
	if i := run(true); i.Size.Bytes != 100 || !old.MeasuredAt.Equal(i.MeasuredAt) || !i.DefaultSelected {
		t.Fatal(i)
	}
	checked, code := review(t.Context(), p, c, h, *a.result, request{IDs: []string{old.ID}}, false, time.Now(), func(int, int) {})
	if code != "" || len(checked.result.Items) != 1 || checked.result.Items[0].Size.Bytes != 200 || !checked.result.Items[0].DefaultSelected {
		t.Fatalf("plan did not remeasure: %s %#v", code, checked)
	}
	if i := run(false); i.Size.Bytes != 200 || !i.DefaultSelected {
		t.Fatal(i)
	}
	write(300)
	j, e := history.Start(p.HistoryFile(), "test")
	mustV(t, e)
	mustV(t, j.Write(history.Event{Type: "item", Path: d, ID: old.ID, Result: &safety.Result{}}))
	mustV(t, j.Close())
	if i := run(true); i.Size.Bytes != 300 {
		t.Fatal(i)
	}
	for _, op := range []string{"expired", "future", "partial", "path", "tool"} {
		bad := old
		switch op {
		case "expired":
			bad.MeasuredAt = time.Now().Add(-6 * time.Hour)
		case "future":
			bad.MeasuredAt = time.Now().Add(time.Hour)
		case "partial":
			bad.Size.Status = "partial"
		case "path":
			bad.Path += "other"
		case "tool":
			bad.Tool = "pip"
		}
		got := scan.RunDisplay(t.Context(), h, c, nil, map[string]scan.Item{d: bad})
		if got.Items[0].Size.Bytes != 300 {
			t.Fatal(op, got)
		}
	}
}

func TestLegacyNpmSnapshot(t *testing.T) {
	h := testenv.Home(t)
	p, err := appdir.Resolve()
	mustV(t, err)
	c, err := p.ReadConfig()
	mustV(t, err)
	a := &api{result: &scan.Result{Schema: 1, Items: []scan.Item{{Kind: scan.ToolCache, Tool: "npm", Path: filepath.Join(h, ".npm"), Size: scan.Size{Bytes: 7000000}}, {Kind: scan.ToolCache, Tool: "go", Size: scan.Size{Bytes: 12}}}}, scannedAt: now()}
	a.save(p, c)
	_, a = newHandler(Options{})
	if a.result == nil || len(a.result.Items) != 1 || a.result.Items[0].Tool != "go" || a.result.TotalBytes != 12 {
		t.Fatal(a.result)
	}
}
