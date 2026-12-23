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
	result := scan.Run(home, cfg, nil)
	if ctx.Err() == nil {
		trend.Record(p, result, now, true)
	}
	var plan clean.Plan
	if e := plan.Prepare(ctx, p, home, result, nil, true); e != nil {
		return fail(e)
	}
	return Update{Bytes: plan.PlannedBytes, Notify: plan.PlannedBytes > r.Threshold, Warnings: plan.Warnings}, true
}

// Run blocks until cancellation. Only the desktop host should start it.
func Run(ctx context.Context, callback func(Update)) {
	last := time.Now()
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			autoTick(ctx, now, callback)
			if update, ok := tick(ctx, last, now); ok && ctx.Err() == nil {
				if update.Err == nil {
					last = now
				}
				callback(update)
			}
		}
	}
}
