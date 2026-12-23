package gui

import (
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"github.com/zixin947/ajk/internal/volume"
)

func fakeDrives(t *testing.T, free map[string]uint64) {
	t.Helper()
	old := readDisk
	t.Cleanup(func() { readDisk = old })
	readDisk = func(path string) *diskSpace {
		name := volume.Drive(path)
		n, ok := free[name]
		if !ok {
			return nil
		}
		return &diskSpace{Name: name, Free: n, Total: 500e9, Strain: volume.Strain(n, 500e9)}
	}
}

func TestWindowsRealDisk(t *testing.T) {
	a := scanned(testenv.Home(t))
	_, s := post(t, a, "/api/state", nil)
	d, ok := s["disk"].(object)
	if !ok || d["name"] == "" || d["total"].(float64) <= 0 || d["free"].(float64) > d["total"].(float64) {
		t.Fatal(s["disk"])
	}
}

func TestWindowsDrives(t *testing.T) {
	home := testenv.Home(t)
	free := map[string]uint64{volume.Drive(home): 300e9, "X:": 20e9, "Y:": 200e9}
	fakeDrives(t, free)
	names := func(v any) string {
		out := ""
		list, _ := v.([]any)
		for _, d := range list {
			out += d.(object)["name"].(string)
		}
		return out
	}

	a := scanned(home)
	_, s := post(t, a, "/api/state", nil)
	if _, ok := s["disks"]; ok || s["disk"].(object)["name"] != volume.Drive(home) {
		t.Fatal("one drive is all there is", s["disk"], s["disks"])
	}

	// Sessions take room, but there is nothing to clean about them. Z: is gone.
	a = scanned(home)
	for _, i := range []scan.Item{{Path: `x:\app\dist`, Kind: scan.Build}, {Path: `Y:\s.jsonl`, Kind: scan.AgentSession}, {Path: `Z:\app\dist`, Kind: scan.Build}} {
		a.result.Items = append(a.result.Items, i)
	}
	_, s = post(t, a, "/api/state", nil)
	if names(s["disks"]) != volume.Drive(home)+"X:" || s["disk"].(object)["name"] != "X:" {
		t.Fatal(s["disk"], s["disks"])
	}

	// A drive stays in view after the last thing on it was cleaned.
	a.run = object{"status": "running"}
	a.addDisks(a.run, "disksBefore")
	a.result.Items = a.result.Items[:1]
	free["X:"] = 120e9
	a.diskAt = time.Time{}
	_, p := post(t, a, "/api/progress", nil)
	if names(p["disks"]) != volume.Drive(home)+"X:" || p["disks"].([]any)[1].(object)["free"] != float64(120e9) {
		t.Fatal(p["disks"])
	}
	if before := p["run"].(object)["disksBefore"]; before.([]any)[1].(object)["free"] != float64(20e9) {
		t.Fatal(before)
	}
}

// The page asks once when a scan ends, within the second a reading is kept.
func TestWindowsDrivesFollowResult(t *testing.T) {
	home := testenv.Home(t)
	fakeDrives(t, map[string]uint64{volume.Drive(home): 300e9, "X:": 20e9})
	a := scanned(home)
	post(t, a, "/api/progress", nil)
	post(t, a, "/api/state", nil)

	next := *a.result
	next.Items = append(next.Items[:len(next.Items):len(next.Items)], scan.Item{Path: `X:\app\dist`, Kind: scan.Build})
	a.result = &next
	_, s := post(t, a, "/api/state", nil)
	if list, _ := s["disks"].([]any); len(list) != 2 || s["disk"].(object)["name"] != "X:" {
		t.Fatal("drives of the scan before", s["disk"], s["disks"])
	}
}
