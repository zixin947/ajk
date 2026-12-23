package reminder

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/clean"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/volume"
)

type notice struct {
	RetryAfter time.Time
	Last       time.Time
	Low        time.Time
	Free       uint64
	Checked    time.Time
	Bytes      int64
	Scope      string
	// Drives splits Bytes where there are several. nil says it is not known.
	// Name is the drive of the last notice.
	Drives map[string]int64 `json:",omitempty"`
	Name   string           `json:",omitempty"`
}

var (
	// perDrive splits what can be freed by drive. nil where all is on one disk.
	perDrive func(items []scan.Item) map[string]int64
	// tightest picks the drive to speak of, among those with enough to free.
	tightest func(home string, n notice, read func(string) *volume.Space, enough int64) *volume.Space
)

func noticeFile(p appdir.Paths) string { return filepath.Join(p.State, "notice.json") }
func notices(p appdir.Paths) notice {
	var n notice
	b, e := os.ReadFile(noticeFile(p))
	if e != nil || json.Unmarshal(b, &n) != nil {
		return notice{}
	}
	return n
}
func (n notice) save(p appdir.Paths) bool {
	if os.MkdirAll(p.State, 0700) != nil {
		return false
	}
	f, e := os.CreateTemp(p.State, ".notice-*")
	if e != nil {
		return false
	}
	defer os.Remove(f.Name())
	e = json.NewEncoder(f).Encode(n)
	if e == nil {
		e = f.Sync()
	}
	return f.Close() == nil && e == nil && os.Rename(f.Name(), noticeFile(p)) == nil
}
func (n notice) today(now time.Time) bool {
	return n.Last.Local().Format(time.DateOnly) == now.Local().Format(time.DateOnly)
}
func (n notice) due(now time.Time, d *volume.Space) bool {
	return d != nil && d.Strain >= 0.65 && !n.today(now) && (now.Sub(n.Low) >= 72*time.Hour || d.Name == n.Name && d.Free <= n.Free/2)
}
func lowDisk(ctx context.Context, p appdir.Paths, now time.Time, callback func(Update)) {
	checkDisk(ctx, p, now, callback, volume.Read)
}
func checkDisk(ctx context.Context, p appdir.Paths, now time.Time, callback func(Update), read func(string) *volume.Space) {
	checkWith(ctx, p, now, callback, read, tick)
}
func checkWith(ctx context.Context, p appdir.Paths, now time.Time, callback func(Update), read func(string) *volume.Space, rescan func(context.Context, time.Time, time.Time) (Update, bool)) {
	cfg, e := p.ReadConfig()
	if e != nil || !cfg.Preferences.Reminder.Enabled || !cfg.Preferences.Reminder.LowDisk {
		return
	}
	home, e := os.UserHomeDir()
	if e != nil {
		return
	}
	n := notices(p)
	var d *volume.Space
	if tightest == nil {
		d = read(home)
	} else {
		d = tightest(home, n, read, 0)
	}
	if !n.due(now, d) {
		return
	}
	unlock, e := clean.Lock(p)
	if e != nil {
		return
	}
	unlock()
	key := digest(cfg.Scope())
	if n.Scope != key || now.Before(n.Checked) || now.Sub(n.Checked) > 24*time.Hour {
		if now.Before(n.RetryAfter) {
			return
		}
		n.RetryAfter = now.Add(6 * time.Hour)
		if !n.save(p) {
			return
		}
		n = notices(p)
		u, ok := rescan(ctx, time.Time{}, now)
		if !ok || u.Err != nil || ctx.Err() != nil {
			return
		}
		if !reflect.DeepEqual(notices(p), n) {
			return
		}
		n.RetryAfter = time.Time{}
		n.Bytes = u.Bytes
		n.Drives = u.Drives
		n.Scope = key
		n.Checked = now
	}
	size := n.Bytes
	if tightest != nil && n.Drives != nil {
		// Freeing room on one drive does not help another that is full.
		size = 0
		if d = tightest(home, n, read, 1000000000); n.due(now, d) {
			size = n.Drives[d.Name]
		}
	}
	if size < 1000000000 {
		n.save(p)
		return
	}
	fresh, e := p.ReadConfig()
	if e != nil || fresh.Scope() != cfg.Scope() || fresh.Preferences.Reminder != cfg.Preferences.Reminder || ctx.Err() != nil {
		return
	}
	n.Last = now
	n.Low = now
	n.Free = d.Free
	n.Name = d.Name
	if n.save(p) {
		callback(Update{Notify: true, LowDisk: true, Free: d.Free, Disk: d.Name, Bytes: size})
	}
}

// Remember only the verified selectable total. Call while holding the cleanup lock.
func Remember(p appdir.Paths, c appdir.Config, at time.Time, size int64, items ...scan.Item) {
	n := notices(p)
	n.Scope = digest(c.Scope())
	n.Checked = at
	n.Bytes = size
	n.Drives = nil
	if perDrive != nil && len(items) > 0 {
		n.Drives = perDrive(items)
	}
	n.save(p)
}
