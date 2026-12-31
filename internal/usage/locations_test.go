package usage

import (
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"path/filepath"
	"testing"
	"time"
)

func TestSessionLocations(t *testing.T) {
	h := testenv.Home(t)
	for _, tc := range []struct {
		status       string
		bytes        int64
		files, count int
	}{
		{"complete", 0, 0, 1}, {"complete", 0, 1, 2}, {"complete", 42, 1, 2}, {"partial", 0, 0, 2}, {"unknown", 0, 0, 2},
	} {
		r := scan.Result{Items: []scan.Item{
			{ID: "record", Kind: scan.AgentSession, Agent: "codex", Path: filepath.Join(h, "a"), Size: scan.Size{Bytes: 5, Status: "complete"}},
			{ID: "parent", Kind: scan.AgentStorage, StorageKind: "session", Agent: "codex", Path: h, Size: scan.Size{Bytes: tc.bytes + 5, Status: tc.status}},
		}, Meter: scan.Meter{Sources: map[string]scan.Source{
			"record": {Location: h, Bytes: 5, Files: 1, File: true},
			"parent": {Location: h, Bytes: tc.bytes, Files: tc.files},
		}}}
		for _, links := range []bool{false, true} {
			x := New(&r, "scan", time.Now(), links)
			q := Query{Agent: "codex", Limit: 50, Window: "all"}
			pg, err := x.Local(q, "")
			if err != "" {
				t.Fatal(err)
			}
			l := pg.(Locations)
			if l.Total != tc.count || x.Summary.Agents[0].Locations != tc.count || len(l.Rows) != tc.count || x.Summary.Bytes != 5+tc.bytes {
				t.Errorf("%+v locations=%d summary=%+v", tc, l.Total, x.Summary)
			}
			for _, row := range l.Rows {
				if row.CacheItemID != nil || !links && row.RevealID != nil || links && row.Kind == "session" && (row.RevealID == nil || *row.RevealID != "parent") {
					t.Errorf("bad link %+v", row)
				}
			}
		}
	}
}
func TestLargestSessionFirst(t *testing.T) {
	h := testenv.Home(t)
	now := time.Now()
	r := scan.Result{}
	for _, v := range []struct {
		agent, name string
		bytes       int64
		age         int
	}{
		{"pi", "small", 1, 0}, {"pi", "z", 10, 1}, {"pi", "a", 10, 1}, {"codex", "first", 10, 1}, {"pi", "older", 10, 3}, {"pi", "big", 42, 4},
	} {
		r.Items = append(r.Items, scan.Item{Agent: v.agent, Kind: scan.AgentSession, Project: scan.Project{Root: h}, Path: v.name, Size: scan.Size{Status: "complete", Bytes: v.bytes}, LastActivity: now.Add(-time.Duration(v.age) * time.Hour)})
	}
	x := New(&r, "scan", now, true)
	for _, window := range []string{"all", "7d", "30d"} {
		w := x.windows[window]
		if len(w.projects) != 1 || !w.projects[0].LastModifiedAt.Equal(now) {
			t.Fatal("project time", w.projects)
		}
		for n, want := range []string{"big", "first", "a", "z", "older", "small"} {
			v, e := x.Local(Query{Group: "project", Window: window, Limit: 1, Offset: n}, h)
			if e != "" || v.(Files).Rows[0].Path != want {
				t.Fatalf("offset %d expected %s got %v", n, want, v)
			}
		}
	}
}

func TestEmptySessionFolder(t *testing.T) {
	h := testenv.Home(t)
	r := scan.Result{Items: []scan.Item{{ID: "folder", Agent: "codex", Path: h, Kind: scan.AgentStorage, StorageKind: "session", Size: scan.Size{Status: "complete"}}},
		Meter: scan.Meter{Sources: map[string]scan.Source{"folder": {Location: h}}}}
	x := New(&r, "scan", time.Now(), true)
	if len(x.Summary.Agents) != 0 || len(x.locations["codex"]) != 0 {
		t.Fatal("empty session folder generated a location")
	}
	r.Items[0].Size.Status = "partial"
	if incomplete := New(&r, "scan", time.Now(), true); len(incomplete.locations["codex"]) != 1 || incomplete.Summary.Status != "partial" {
		t.Fatal("lost incomplete location")
	}
}
