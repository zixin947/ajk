package reminder

import (
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/testenv"
	"github.com/zixin947/ajk/internal/volume"
	"testing"
	"time"
)

func TestPressure(t *testing.T) {
	h := testenv.Home(t)
	p := appdir.Paths{State: h, Config: h}
	now := time.Date(2026, 1, 3, 12, 0, 0, 0, time.Local)
	d := &volume.Space{Free: 40e9, Total: 494e9}
	d.Strain = volume.Strain(d.Free, d.Total)
	if d.Strain < 0.65 || volume.Strain(42e9, 494e9) >= 0.65 || volume.Strain(70e9, 100e9) != 0 || volume.Strain(0, 1) != 1 || volume.Strain(0, 0) != 0 {
		t.Fatal(d)
	}
	n := notice{Low: now, Last: now, Free: d.Free}
	if !n.save(p) {
		t.Fatal("persist")
	}
	n = notices(p)
	if n.due(now, d) || n.due(now.Add(71*time.Hour), d) || !n.due(now.Add(72*time.Hour), d) {
		t.Fatal("cooldown")
	}
	d.Free /= 2
	if !n.due(now.Add(24*time.Hour), d) || n.due(now, d) {
		t.Fatal("half")
	}
	cfg, e := p.ReadConfig()
	if e != nil || !cfg.Preferences.Reminder.LowDisk {
		t.Fatal(e)
	}
	cfg.Preferences.Reminder.LowDisk = false
	if e = p.SaveConfig(cfg); e != nil {
		t.Fatal(e)
	}
	cfg, e = p.ReadConfig()
	if e != nil || cfg.Preferences.Reminder.LowDisk {
		t.Fatal(e)
	}
}
func TestLowDiskThreshold(t *testing.T) {
	testenv.Home(t)
	p, e := appdir.Resolve()
	if e != nil {
		t.Fatal(e)
	}
	cfg, e := p.ReadConfig()
	if e != nil {
		t.Fatal(e)
	}
	now := time.Now()
	calls := 0
	check := func() {
		checkDisk(t.Context(), p, now, func(u Update) {
			if !u.Notify || !u.LowDisk {
				t.Fatal(u)
			}
			calls++
		}, func(string) *volume.Space { return &volume.Space{Free: 12e9, Total: 494e9, Strain: 0.9} })
	}
	Remember(p, cfg, now, 999999999)
	check()
	if calls != 0 {
		t.Fatal("below threshold")
	}
	Remember(p, cfg, now, 1000000000)
	check()
	check()
	if calls != 1 {
		t.Fatal(calls)
	}
}
