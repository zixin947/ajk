//go:build desktop

package gui

import (
	"github.com/zixin947/ajk/internal/reminder"
	"testing"
)

func TestRestartGuards(t *testing.T) {
	h := host{api: &api{up: &updater{updateState: updateState{Status: "idle"}}}}
	if code := h.install(true); code != "notReady" {
		t.Fatal(code)
	}
	h.api.up.Status = "ready"
	h.api.cleaning.Store(true)
	if code := h.install(true); code != "busy" {
		t.Fatal(code)
	}
	h.api.cleaning.Store(false)
	resume, ok := reminder.PauseExecution()
	if !ok {
		t.Fatal("execution lock")
	}
	defer resume()
	if code := h.install(true); code != "busy" || h.swapping() {
		t.Fatal(code)
	}
}
