package gui

import (
	"encoding/json"
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"os"
	"path/filepath"
	"testing"
)

func TestReminderEstimateSeparatesInteractive(t *testing.T) {
	r := scan.Result{ReclaimableBytes: 600}
	for _, kind := range []scan.Kind{scan.Dependency, scan.Build, scan.Worktree, scan.AgentCache, scan.ToolCache, scan.TestOutput} {
		r.Items = append(r.Items, scan.Item{Kind: kind, Size: scan.Size{Bytes: 100, Status: "complete"}, DefaultSelected: true, NoRecord: kind == scan.Build})
	}
	r.Items = append(r.Items, scan.Item{Kind: scan.Dependency, Restore: "none", DefaultSelected: true, Size: scan.Size{Bytes: 300}}, scan.Item{Kind: scan.Build, InteractiveOnly: true, DefaultSelected: true, Size: scan.Size{Bytes: 400}})
	if safeEstimate(r) != 200 {
		t.Fatal(safeEstimate(r))
	}
}
func TestRememberToolChoice(t *testing.T) {
	h := t.TempDir()
	p := appdir.Paths{Config: h, State: h}
	cfg, e := p.ReadConfig()
	if e != nil {
		t.Fatal(e)
	}
	var q request
	for _, test := range []struct {
		body           string
		accept, picked bool
	}{
		{`{"manualTool":{"tool":"go","manual":true}}`, true, false},
		{`{"manualTool":{"tool":"../path","manual":true}}`, false, false},
		{`{"manualTool":{"tool":"go","manual":false}}`, true, true},
	} {
		if e = json.Unmarshal([]byte(test.body), &q); e != nil {
			t.Fatal(e)
		}
		if settings("/api/settings", q, h, &cfg) != test.accept {
			t.Fatal(test)
		}
		if e = p.SaveConfig(cfg); e != nil {
			t.Fatal(e)
		}
		cfg, e = p.ReadConfig()
		if e != nil {
			t.Fatal(e)
		}
		i := scan.Item{Kind: scan.ToolCache, Tool: "go", Size: scan.Size{Status: "complete"}, Rebuildable: true, DeleteMode: scan.OwnerCommand}
		r := scan.Result{Items: []scan.Item{i}}
		r.InteractiveDefaults(cfg.Preferences.ManualTools)
		if r.Items[0].DefaultSelected != test.picked {
			t.Fatal(cfg.Preferences)
		}
	}
}

func TestPreferencesChangedDuringScan(t *testing.T) {
	h := testenv.Home(t)
	path := appdir.ToolCaches(h)["npm"]
	mustV(t, os.MkdirAll(path, 0700))
	mustV(t, os.WriteFile(filepath.Join(path, "data"), []byte("cache"), 0600))
	mustV(t, os.WriteFile(filepath.Join(h, "npm"), []byte("#!/bin/sh\nexit 1\n"), 0700))
	t.Setenv("PATH", h+":"+os.Getenv("PATH"))
	p, err := appdir.Resolve()
	mustV(t, err)
	cfg, err := p.ReadConfig()
	mustV(t, err)
	initial := cfg
	initial.Preferences.ManualTools = []string{"npm"}
	mustV(t, p.SaveConfig(initial))
	mustV(t, p.SaveConfig(cfg))
	_, a := newHandler(Options{})
	a.start(t.Context(), p, initial, h, nil)
	if len(a.result.Items) != 1 || !a.result.Items[0].DefaultSelected {
		t.Fatal(a.result.Items)
	}
}

func TestBlobRefreshModels(t *testing.T) {
	model := scan.Item{ID: "m", Agent: "ollama", StorageKind: "model", Kind: scan.AgentStorage, Size: scan.Size{Bytes: 12, Status: "complete"}}
	blob := scan.Item{ID: "b", Agent: "cursor", StorageKind: "blob", Kind: scan.AgentStorage}
	a := api{result: &scan.Result{Items: []scan.Item{model, blob}}}
	a.replaceCursorBlob(scan.Result{Items: []scan.Item{model}})
	if len(a.result.Items) != 1 || a.result.Items[0].ID != "m" {
		t.Fatal("model counted twice")
	}
}
