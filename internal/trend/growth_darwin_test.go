package trend

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAgentGrowth(t *testing.T) {
	const g = int64(1 << 30)
	for _, tc := range []struct {
		name      string
		base, add int64
		hours     int
		spike     bool
	}{
		{"large", 100 * g, 5 * g, 24, true}, {"half", 4 * g, 2 * g, 12, true}, {"small", g, g, 2, false}, {"below", 5 * g, 2 * g, 12, false}, {"late", 100 * g, 30 * g, 25, false}, {"drop", 10 * g, -g, 12, false}, {"rolling", 30 * g, 6 * g, 20, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := testenv.Home(t)
			p := appdir.Paths{State: h, Config: h}
			start := time.Date(2026, 1, 2, 3, 0, 0, 0, time.UTC)
			run := func(at time.Time, n int64, status string) []map[string]any {
				r := scan.Result{Roots: []string{h}, ReadableRoot: true, Items: []scan.Item{{Kind: scan.AgentStorage, Agent: "codex", StorageKind: "log", Size: scan.Size{Status: status, Bytes: n}}, {Kind: scan.AgentSession, Agent: "codex", Size: scan.Size{Status: "complete", Bytes: n}}}}
				data, _ := json.Marshal(Record(p, r, at, true))
				var obj struct{ Agents []map[string]any }
				json.Unmarshal(data, &obj)
				return obj.Agents
			}
			if len(run(start, tc.base, "complete")) != 0 {
				t.Fatal("first")
			}
			if tc.name == "rolling" {
				run(start.Add(10*time.Hour), tc.base+3*g, "complete")
			}
			now := start.Add(time.Duration(tc.hours) * time.Hour)
			a := run(now, tc.base+tc.add, "complete")
			if len(a) != 1 || a[0]["net"] != float64(tc.add) || a[0]["spike"] != tc.spike || a[0]["bytes"] != float64(tc.base+tc.add) {
				t.Fatal(a)
			}
			if len(run(now.Add(time.Hour), 1, "partial")) != 0 || len(run(now.Add(2*time.Hour), 100*g, "complete")) != 0 {
				t.Fatal("partial baseline")
			}
		})
	}
}
func TestAgentScopeReset(t *testing.T) {
	h := testenv.Home(t)
	p := appdir.Paths{State: h, Config: h}
	now := time.Now()
	prev := AppVersion
	defer func() { AppVersion = prev }()
	run := func(n int64) *Trend {
		now = now.Add(time.Hour)
		return Record(p, scan.Result{Items: []scan.Item{{Kind: scan.AgentStorage, Agent: "codex", StorageKind: "session", Size: scan.Size{Bytes: n, Status: "complete"}}}}, now, true)
	}
	run(100)
	AppVersion = "upgrade"
	if run(8<<30) != nil {
		t.Fatal("upgrade")
	}
	cfg, e := p.ReadConfig()
	if e != nil {
		t.Fatal(e)
	}
	cfg.Roots = []string{h}
	if e = p.SaveConfig(cfg); e != nil {
		t.Fatal(e)
	}
	if run(18<<30) != nil {
		t.Fatal("scope")
	}
	if v := run(24 << 30); v == nil || len(v.Agents) != 1 || !v.Agents[0].Spike || v.Agents[0].StorageKind != "session" {
		t.Fatal(v)
	}
	Record(p, scan.Result{}, now.Add(time.Minute), true)
	if run(35<<30) != nil {
		t.Fatal("reappeared")
	}
}

func TestAllAgentObservations(t *testing.T) {
	h := testenv.Home(t)
	p := appdir.Paths{State: h, Config: h}
	at := time.Now()
	run := func(n int64, bad bool, missing bool) []AgentGrowth {
		r := scan.Result{Items: []scan.Item{{Kind: scan.AgentCache, StorageKind: "blob", Agent: "cursor", Path: "/blob", Size: scan.Size{Bytes: n, Status: "complete"}}}}
		if !missing {
			r.Items = append(r.Items, scan.Item{Kind: scan.AgentSession, Path: "/one", Agent: "pi", Size: scan.Size{Bytes: n, Status: "complete"}})
		}
		if bad {
			r.Items = append(r.Items, scan.Item{Kind: scan.AgentLog, Path: "/missing", Agent: "pi", Size: scan.Size{Status: "unknown"}})
		}
		at = at.Add(time.Hour)
		return agentChanges(p, r, at, true)
	}
	if a := run(1, false, false); len(a) != 0 {
		t.Fatal(a)
	}
	if a := run(93_000_000_001, false, false); len(a) != 2 || a[0].StorageKind != "blob" || !a[0].Spike || a[1].StorageKind != "session" || !a[1].Spike {
		t.Fatal(a)
	}
	for _, v := range [][2]bool{{true, false}, {false, false}, {false, true}, {false, false}} {
		if a := run(2, v[0], v[1]); len(a) != 1 || a[0].Agent != "cursor" {
			t.Fatal(a)
		}
	}
}
func TestLinkAndFailureBoundaries(t *testing.T) {
	h := testenv.Home(t)
	p := appdir.Paths{State: h, Config: h}
	now := time.Now()
	sample := func(gap, location string, n int64, show bool) {
		t.Helper()
		r := scan.Result{Items: []scan.Item{{Kind: scan.AgentStorage, Agent: "codex", StorageKind: "database", Size: scan.Size{Bytes: n << 30, Status: "complete"}}}}
		if gap != "" {
			r.Meter.Gaps = []scan.Gap{{Agent: "codex", Kind: "session", Path: location, Code: gap}}
		}
		now = now.Add(time.Hour)
		got := agentChanges(p, r, now, true)
		if (len(got) > 0) != show || show && !got[0].Spike {
			t.Errorf("step %d: %+v", n, got)
		}
	}
	sample("symlink", "a", 1, false)
	sample("symlink", "a", 7, true)
	sample("symlink", "b", 13, false)
	sample("symlink", "b", 19, true)
	sample("denied", "b", 25, false)
	sample("", "", 31, false)
	sample("", "", 37, true)
	sample("unsafe", "x", 43, false)
	sample("", "", 49, false)
}

func TestMeterScopeMigration(t *testing.T) {
	h := testenv.Home(t)
	p := appdir.Paths{State: h, Config: h}
	c, e := p.ReadConfig()
	if e != nil {
		t.Fatal(e)
	}
	at := time.Now()
	key, _ := json.Marshal([]any{2, AppVersion, c.Roots, c.Preferences.Agents, c.Preferences.PersonalFolders})
	old := agentSeries{Scope: fmt.Sprintf("%x", sha256.Sum256(key)), Rows: []observation{{At: at, Agents: map[string]usage{"workbuddy": {Bytes: 1}}}}}
	b, _ := json.Marshal(old)
	if e := os.WriteFile(filepath.Join(h, "agent-usage.json"), b, 0600); e != nil {
		t.Fatal(e)
	}
	r := scan.Result{Items: []scan.Item{{Kind: scan.AgentStorage, Agent: "workbuddy", StorageKind: "session", Size: scan.Size{Bytes: 8 << 30, Status: "complete"}}}}
	if len(agentChanges(p, r, at.Add(time.Hour), true)) != 0 {
		t.Fatal("reused incompatible baseline")
	}
}
