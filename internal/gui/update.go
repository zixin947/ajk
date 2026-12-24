package gui

import (
	"context"
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/update"
	"sync/atomic"
	"time"
)

type updateState struct {
	Status    string `json:"status"`
	Version   string `json:"version"`
	CheckedAt string `json:"checkedAt"`
	Done      int64  `json:"done"`
	Total     int64  `json:"total"`
	Error     string `json:"error"`
}
type updater struct {
	updateState
	app       *update.App
	check     func(string) (string, error)
	prepare   func(string, update.Progress) error
	next      time.Time
	exiting   bool
	switching atomic.Bool // read by the main thread, which never waits for mu
}

func (a *api) updateView() *updateState {
	if a.up == nil {
		return nil
	}
	v := a.up.updateState
	return &v
}

// Caller holds mu. Only state transitions affect rev.
func (a *api) beginUpdate(action string, auto bool) int {
	u := a.up
	if u == nil {
		return 501
	}
	if action != "check" && action != "install" {
		return 400
	}
	if u.Status != "idle" || u.switching.Load() || u.exiting {
		return 200
	}
	if action == "install" && u.Version == "" {
		return 409
	}
	u.Error = ""
	u.Done = 0
	u.Total = 0
	u.Status = "checking"
	if action == "install" {
		u.Status = "downloading"
	}
	a.rev++
	tag := u.Version
	go func() {
		var e error
		if action == "check" {
			tag, e = u.check(a.opts.Version)
		} else {
			e = u.prepare(tag, func(done, total int64) { a.mu.Lock(); u.Done = done; u.Total = total; a.mu.Unlock() })
		}
		code := update.Code(e)
		a.mu.Lock()
		defer a.mu.Unlock()
		a.rev++
		u.Status = "idle"
		if e != nil {
			if !auto {
				u.Error = code
			}
			if action == "check" {
				u.next = time.Now().Add(6 * time.Hour)
			}
			return
		}
		if action == "install" {
			u.Status = "ready"
			return
		}
		now := time.Now()
		u.Version = tag
		u.CheckedAt = now.UTC().Format(time.RFC3339)
		u.next = now.Add(24 * time.Hour)
	}()
	return 200
}
func (a *api) checkDue() {
	a.mu.Lock()
	due := a.up != nil && a.up.Status == "idle" && !time.Now().Before(a.up.next)
	a.mu.Unlock()
	if !due {
		return
	}
	p, e := appdir.Resolve()
	if e != nil {
		update.Code(e)
		return
	}
	c, e := p.ReadConfig()
	if e != nil {
		update.Code(e)
		return
	}
	if !c.Preferences.Updates.Auto {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if !time.Now().Before(a.up.next) {
		a.beginUpdate("check", true)
	}
}
func (a *api) autoUpdates(ctx context.Context) {
	timer := time.NewTimer(30 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			a.checkDue()
			timer.Reset(time.Minute)
		}
	}
}
