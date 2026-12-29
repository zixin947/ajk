package gui

import (
	"encoding/json"
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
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
