package gui

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/testenv"
)

func TestDiskStateAndProgress(t *testing.T) {
	home := testenv.Home(t)
	a := scanned(home)
	_, s := post(t, a, "/api/state", nil)
	d, ok := s["disk"].(object)
	if !ok || d["strain"] == nil || d["total"].(float64) <= 0 || d["free"].(float64) > d["total"].(float64) {
		t.Fatal(s["disk"])
	}
	_, p := post(t, a, "/api/progress", nil)
	if _, ok := p["disk"]; ok {
		t.Fatal(p)
	}
	a.run = object{"status": "running"}
	_, p = post(t, a, "/api/progress", nil)
	if p["disk"] == nil {
		t.Fatal(p)
	}
	t.Setenv("HOME", filepath.Join(home, "missing"))
	_, p = post(t, a, "/api/progress", nil)
	if p["disk"] == nil {
		t.Fatal("not cached")
	}
	time.Sleep(time.Second)
	_, p = post(t, a, "/api/progress", nil)
	if v, ok := p["disk"]; !ok || v != nil {
		t.Fatal(p)
	}
	if _, err := os.Stat(filepath.Join(home, "missing")); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
