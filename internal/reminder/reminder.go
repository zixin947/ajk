// Package reminder schedules read-only scans for the desktop host.
package reminder

import (
	"context"
	"errors"
	"github.com/zixin947/ajk/internal/trend"
	"os"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/clean"
	"github.com/zixin947/ajk/internal/scan"
)

type Update struct {
	Growth   []trend.AgentGrowth
	Free     uint64
	Disk     string
	Drives   map[string]int64
	LowDisk  bool
	Auto     *Auto
	Bytes    int64
	Notify   bool
	Err      error
	Warnings []string
}

func valid(r appdir.Reminder) bool { return r.Interval > 0 && r.Interval <= 8760 && r.Threshold >= 0 }
func Save(r appdir.Reminder) error {
	if !valid(r) {
		return errors.New("提醒参数无效")
	}
	p, e := appdir.Resolve()
	if e != nil {
		return e
	}
	cfg, e := p.ReadConfig()
	if e != nil {
		return e
	}
	cfg.Preferences.Reminder = r
	return p.SaveConfig(cfg)
}
func tick(ctx context.Context, last, now time.Time) (Update, bool) {
	fail := func(e error) (Update, bool) { return Update{Err: e}, true }
	p, e := appdir.Resolve()
	if e != nil {
		return fail(e)
	}
	cfg, e := p.ReadConfig()
	if e != nil {
		return fail(e)
	}
	r := cfg.Preferences.Reminder
	if !valid(r) {
		return fail(errors.New("提醒参数无效"))
	}
	if !r.Enabled || now.Sub(last) < time.Duration(r.Interval)*time.Hour {
		return Update{}, false
	}
	home, e := os.UserHomeDir()
	if e != nil {
		return fail(e)
	}
	result := scan.RunBackground(ctx, home, cfg)
	var growth []trend.AgentGrowth
	if ctx.Err() == nil {
		if v := trend.Record(p, result, now, true); v != nil {
			growth = v.Agents
		}
	}
	var plan clean.Plan
	if e := plan.Prepare(ctx, p, home, result, nil, true); e != nil {
		return fail(e)
	}
	u := Update{Growth: growth, Bytes: plan.PlannedBytes, Notify: plan.PlannedBytes > r.Threshold, Warnings: plan.Warnings}
	if perDrive != nil {
		u.Drives = perDrive(planned(plan))
	}
	return u, true
}

func planned(plan clean.Plan) []scan.Item {
	var items []scan.Item
	for _, c := range plan.Items {
		if c.Selected && c.Included == "" {
			items = append(items, c.Item)
		}
	}
	return items
}

// Run blocks until cancellation. Only the desktop host should start it.
func Run(ctx context.Context, callback func(Update)) {
	last := time.Now()
	lastDisk := last
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			p, e := appdir.Resolve()
			if e != nil {
				continue
			}
			autoTick(ctx, now, callback)
			if update, ok := tick(ctx, last, now); ok && ctx.Err() == nil {
				if update.Err == nil {
					last = now
					n := notices(p)
					if cfg, e := p.ReadConfig(); e == nil {
						n.Checked = now
						n.Bytes = update.Bytes
						n.Drives = update.Drives
						n.Scope = digest(cfg.Scope())
					}
					if update.Notify {
						if n.today(now) {
							update.Notify = false
						} else {
							n.Last = now
						}
					}
					n.save(p)
				}
				callback(update)
			}
			if now.Sub(lastDisk) >= 30*time.Minute {
				lastDisk = now
				lowDisk(ctx, p, now, callback)
			}
		}
	}
}
