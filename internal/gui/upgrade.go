//go:build desktop

package gui

import (
	"github.com/zixin947/ajk/internal/reminder"
	"github.com/zixin947/ajk/internal/update"
)

func (h *host) showUpdate() {
	h.panel.Hide()
	h.show()
	h.main.ExecJS("location.hash='update'")
}
func (h *host) swapping() bool {
	h.api.mu.Lock()
	defer h.api.mu.Unlock()
	return h.api.up != nil && h.api.up.switching
}
func (h *host) install(restart bool) string {
	a := h.api
	a.mu.Lock()
	u := a.up
	if u == nil || u.Status != "ready" || u.switching {
		a.mu.Unlock()
		return "notReady"
	}
	if h.cleaning() {
		a.mu.Unlock()
		return "busy"
	}
	u.switching = true
	tag := u.Version
	a.mu.Unlock()
	defer func() { a.mu.Lock(); u.switching = false; a.mu.Unlock() }()
	// The general cleanup lock is also held by read-only scans.
	resume, ok := reminder.PauseExecution()
	if !ok {
		return "busy"
	}
	e := u.app.Swap(tag)
	if e == nil && restart {
		e = u.app.Restart()
	}
	if e != nil {
		resume()
	}
	code := update.Code(e)
	a.mu.Lock()
	u.Error = code
	u.Status = "idle"
	a.rev++
	if e == nil {
		u.Version = ""
		u.exiting = true
	}
	a.mu.Unlock()
	return code
}
