package gui

import (
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/clean"
	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/testenv"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestCachedPlanRejected(t *testing.T) {
	home := testenv.Home(t)
	paths, e := appdir.Resolve()
	if e != nil {
		t.Fatal(e)
	}
	a := scanned(home)
	a.result.Schema = 1
	a.opts.Version = "test"
	cfg, e := paths.ReadConfig()
	if e != nil {
		t.Fatal(e)
	}
	a.scannedAt = now()
	a.save(paths, cfg)
	f := filepath.Join(paths.Cache, "last-scan.json")
	if _, e := os.Stat(f); e != nil {
		t.Fatal(e)
	}
	_, b := newHandler(a.opts)
	_, s := post(t, b, "/api/state", nil)
	result, ok := s["result"].(object)
	if !ok || result["stale"] != true {
		t.Fatal(s)
	}
	if code, _ := post(t, b, "/api/plan", object{"scanId": result["scanId"], "ids": []string{"a"}}); code != 409 {
		t.Fatal(code)
	}
	cfg.Protect.Paths = []string{a.result.Items[0].Path}
	if e := paths.SaveConfig(cfg); e != nil {
		t.Fatal(e)
	}
	_, c := newHandler(a.opts)
	if c.result.Items[0].Protected != "白名单" {
		t.Fatal("missing protection")
	}
	_, d := newHandler(Options{Version: "other"})
	if d.result != nil {
		t.Fatal("wrong version")
	}
	cfg.Roots = []string{home}
	if e := paths.SaveConfig(cfg); e != nil {
		t.Fatal(e)
	}
	_, d = newHandler(a.opts)
	if d.result != nil {
		t.Fatal("wrong roots")
	}
	if e := os.WriteFile(f, []byte("{"), 0600); e != nil {
		t.Fatal(e)
	}
	_, d = newHandler(a.opts)
	if d.result != nil {
		t.Fatal("corrupt cache")
	}
}

func TestCachedCleanup(t *testing.T) {
	home := testenv.Home(t)
	paths, e := appdir.Resolve()
	if e != nil {
		t.Fatal(e)
	}
	cfg, e := paths.ReadConfig()
	if e != nil {
		t.Fatal(e)
	}
	a := scanned(home)
	a.result.Schema = 1
	a.scannedAt = now()
	a.forget(&clean.Plan{Items: []clean.Choice{{Item: a.result.Items[0], Result: &safety.Result{}}}})
	a.save(paths, cfg)
	_, b := newHandler(a.opts)
	if b.result == nil || ids(b) != "b,w,in,beside" {
		t.Fatal("removed item returned")
	}
	if runtime.GOOS != "windows" {
		if info, e := os.Stat(paths.LastScan()); e != nil || info.Mode().Perm() != 0600 {
			t.Fatal("insecure permissions")
		}
	}
}
