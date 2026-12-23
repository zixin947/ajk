package gui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/zixin947/ajk/internal/testenv"
)

// The settings only offer agents that left something here, and those that were
// turned off, so that they can be turned on again.
func TestWindowsAgentsShown(t *testing.T) {
	home := testenv.Home(t)
	a := scanned(home)
	shown := func() bool {
		t.Helper()
		_, s := post(t, a, "/api/state", nil)
		for _, v := range s["settings"].(object)["agents"].([]any) {
			if v.(object)["id"] == "testtree" {
				return true
			}
		}
		return false
	}
	if shown() {
		t.Error("an agent that was never here")
	}
	if code, _ := post(t, a, "/api/settings", object{"agents": []object{{"id": "testtree", "enabled": false}}}); code != 200 {
		t.Fatal(code)
	}
	if !shown() {
		t.Error("no way to turn it on again")
	}
	if code, _ := post(t, a, "/api/settings", object{"agents": []object{{"id": "testtree", "enabled": true}}}); code != 200 {
		t.Fatal(code)
	}
	if err := os.Mkdir(filepath.Join(home, ".testtree"), 0700); err != nil {
		t.Fatal(err)
	}
	if !shown() {
		t.Error("an agent that is here")
	}
}
