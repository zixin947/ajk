package reminder

import (
	"context"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"github.com/zixin947/ajk/internal/volume"
)

func TestWindowsLowDrives(t *testing.T) {
	home := testenv.Home(t)
	p, err := appdir.Resolve()
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := p.ReadConfig()
	if err != nil {
		t.Fatal(err)
	}
	system := volume.Drive(home)
	free := map[string]uint64{system: 4e9, "X:": 300e9, "Y:": 12e9}
	read := func(path string) *volume.Space {
		name := volume.Drive(path)
		n, ok := free[name]
		if !ok {
			return nil
		}
		return &volume.Space{Name: name, Free: n, Total: 500e9, Strain: volume.Strain(n, 500e9)}
	}
	item := func(path string, size int64, selected bool) scan.Item {
		return scan.Item{Path: path, DefaultSelected: selected, Size: scan.Size{Bytes: size}}
	}
	var told []Update
	now := time.Now()
	check := func(at time.Time) int {
		before := len(told)
		checkWith(t.Context(), p, at, func(u Update) { told = append(told, u) }, read, func(context.Context, time.Time, time.Time) (Update, bool) {
			t.Fatal("scanned again")
			return Update{}, false
		})
		return len(told) - before
	}

	// The system drive is full, and all there is to clean is on another one.
	Remember(p, cfg, now, 50e9, item(`X:\a\dist`, 50e9, true), item(system+`\a\dist`, 9e8, true), item(system+`\b\dist`, 9e9, false))
	if check(now) != 0 {
		t.Fatal("cleaning X: does not help "+system, told)
	}
	// Y: is short of room as well, and there it helps.
	Remember(p, cfg, now, 52e9, item(`X:\a\dist`, 50e9, true), item(`y:\a\dist`, 15e8, true), item(`Y:\b\dist`, 5e8, true))
	if check(now) != 1 || told[0].Disk != "Y:" || told[0].Free != 12e9 || told[0].Bytes != 2e9 || !told[0].LowDisk || !told[0].Notify {
		t.Fatal(told)
	}

	// Half of what another drive had is no reason to speak up again so soon.
	later := now.Add(24 * time.Hour)
	Remember(p, cfg, later, 2e9, item(system+`\a\dist`, 2e9, true))
	if check(later) != 0 {
		t.Fatal("another drive", told)
	}
	Remember(p, cfg, later, 2e9, item(`Y:\a\dist`, 2e9, true))
	if check(later) != 0 {
		t.Fatal("too soon", told)
	}
	free["Y:"], free[system] = 5e9, 300e9
	if check(later) != 1 || told[1].Disk != "Y:" || told[1].Free != 5e9 {
		t.Fatal("halved", told)
	}
}
