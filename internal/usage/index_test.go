package usage

import (
	"encoding/json"
	"fmt"
	"github.com/zixin947/ajk/internal/scan"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestSnapshotGroups(t *testing.T) {
	base := t.TempDir()
	at := time.Now()
	root := filepath.Join(base, "b", "app")
	r := scan.Result{Meter: scan.Meter{Projects: []string{base, root}}}
	for _, id := range []string{"pi", "codex"} {
		r.Items = append(r.Items, scan.Item{ID: id, Agent: id, Kind: scan.AgentSession, Path: filepath.Join(base, id), Project: scan.Project{Root: filepath.Join(root, "src")}, Size: scan.Size{Bytes: 3, Status: "complete"}, LastActivity: at})
	}
	r.Items = append(r.Items, scan.Item{Agent: "cursor", Kind: scan.AgentStorage, StorageKind: "database", Path: "db", Size: scan.Size{Bytes: 5, Status: "complete"}}, scan.Item{Agent: "pi", Kind: scan.AgentSession, Path: "unknown", Size: scan.Size{Status: "unknown"}})
	x := New(&r, "s", at, true)
	if x.Summary.Bytes != 11 || x.Summary.Status != "partial" || len(x.Summary.Issues) != 1 {
		t.Fatal(x.Summary)
	}
	w := x.windows["all"]
	if len(w.projects) != 1 || w.projects[0].Root != root || w.projects[0].Agents[0] != "codex" || w.summary.Bytes != 6 || w.unknown.Status != "unknown" || w.unknown.Reasons[0].Files != 1 {
		t.Fatal(w)
	}
	if x.shared.Bytes != 5 || x.shared.Files != 1 || w.files[w.projects[0].ID][0].Agent != "codex" {
		t.Fatal(x.shared)
	}
	if x.windows["7d"].projects[0].ID != w.projects[0].ID {
		t.Fatal("unstable id")
	}
	if v := New(&scan.Result{}, "s", at, false); v.Summary.Status != "complete" || v.Summary.Agents == nil || v.windows["7d"].unknown.Reasons == nil {
		t.Fatal(v)
	}
}
func TestStablePages(t *testing.T) {
	r := scan.Result{}
	now := time.Now()
	for j := 101; j >= 0; j-- {
		key := fmt.Sprintf("%03d", j)
		root := filepath.Join(t.TempDir(), strings.Repeat("名", 1000), key, "app")
		r.Items = append(r.Items, scan.Item{Agent: "pi", Kind: scan.AgentSession, Path: key, Project: scan.Project{Root: root}, Size: scan.Size{Bytes: 1, Status: "complete"}, LastActivity: now})
	}
	x := New(&r, "scan", now, false)
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() {
			q := Query{Window: "all", Limit: 50}
			previous := ""
			for {
				p, e := x.Local(q, "")
				if e != "" {
					t.Error(e)
					return
				}
				v := p.(Projects)
				raw, _ := json.Marshal(v)
				if v.Total != 102 || len(raw) > 128<<10 || v.Summary.Bytes != 102 {
					t.Error(len(raw))
				}
				for _, row := range v.Rows {
					if row.Root <= previous {
						t.Error("order")
					}
					previous = row.Root
				}
				if v.NextOffset == nil {
					if q.Offset+len(v.Rows) != 102 {
						t.Error("missing rows")
					}
					break
				}
				q.Offset = *v.NextOffset
			}
			q.Offset = 999
			p, _ := x.Local(q, "")
			if len(p.(Projects).Rows) != 0 {
				t.Error("offset")
			}
		})
	}
	wg.Wait()
}

func TestSearchBeforePagingAndFuture(t *testing.T) {
	at := time.Now()
	r := scan.Result{}
	for j, name := range []string{"red/app", "blue/app", "red/app"} {
		modified := at.Add(-time.Hour)
		if j == 2 {
			modified = at.Add(time.Hour)
		}
		r.Items = append(r.Items, scan.Item{ID: fmt.Sprint(j), Kind: scan.AgentSession, Agent: "demo", Path: filepath.Join(t.TempDir(), "secret"), Project: scan.Project{Root: filepath.Join(t.TempDir(), "unused")}, LastActivity: modified, Size: scan.Size{Bytes: 3, Status: "complete"}})
		r.Items[j].Project.Root = filepath.Join(filepath.VolumeName(r.Items[j].Path)+string(filepath.Separator), name)
	}
	x := New(&r, "s", at, true)
	for q, count := range map[string]int{"app": 2, "BLUE": 1, "secret": 0} {
		got, code := x.Local(Query{Window: "all", Search: q, Limit: 1}, "")
		if code != "" || got.(Projects).Total != count {
			t.Fatal(q, got)
		}
	}
	p := x.windows["all"].projects[0]
	if p.InvalidTime || p.LastModifiedAt == nil || !p.LastModifiedAt.Before(at) || !x.windows["all"].files[p.ID][0].InvalidTime || x.windows["7d"].summary.Files != 2 {
		t.Fatal(p)
	}
}

func TestLargestBoundedAndReadOnly(t *testing.T) {
	var r scan.Result
	for _, name := range []string{"z", "x", "b", "a", "m"} {
		path := "/root/" + name
		r.Items = append(r.Items, scan.Item{Path: path, Kind: scan.AgentLog, Agent: "demo", Largest: scan.Largest{{Path: path, Bytes: 9}}, Size: scan.Size{Bytes: 9, Status: "complete"}})
	}
	x := New(&r, "snapshot", time.Now(), true)
	files := x.Summary.Agents[0].Kinds[0].Largest
	if len(files) != 3 || files[0].Path != "/root/a" || files[2].Path != "/root/m" || x.RevealFolder(files[1].RevealID) != "/root/b" {
		t.Fatal(files)
	}
	if len(New(&r, "cli", time.Now(), false).Summary.Agents[0].Kinds[0].Largest) != 0 {
		t.Fatal("exposed in CLI")
	}
}

func TestOmitEmptyModelsOnly(t *testing.T) {
	r := scan.Result{}
	for _, a := range []struct {
		id, status string
		bytes      int64
	}{
		{"empty", "complete", 0}, {"unread", "unknown", 0}, {"shared", "partial", 0}, {"one", "complete", 4},
	} {
		r.Items = append(r.Items, scan.Item{Kind: scan.AgentStorage, StorageKind: "model", Agent: a.id, Path: "/" + a.id, Size: scan.Size{Bytes: a.bytes, Status: a.status}})
	}
	x := New(&r, "s", time.Now(), true)
	if len(x.Summary.Agents) != 3 || x.Summary.Bytes != 4 || len(x.locations["empty"]) != 0 || len(x.locations["unread"]) == 0 || len(x.locations["shared"]) == 0 {
		t.Fatal(x.Summary)
	}
}

func TestFilteredSessionTimes(t *testing.T) {
	at := time.Now()
	root := filepath.Join(t.TempDir(), "demo")
	r := scan.Result{}
	for i, stamp := range []time.Time{at.Add(-40 * 24 * time.Hour), {}, at.Add(time.Hour)} {
		r.Items = append(r.Items, scan.Item{ID: fmt.Sprint(i), Kind: scan.AgentSession, Agent: "demo", Path: filepath.Join(root, fmt.Sprint(i)), Project: scan.Project{Root: root}, LastActivity: stamp, Size: scan.Size{Bytes: 1, Status: "complete"}})
	}
	x := New(&r, "s", at, true)
	q := Query{Window: "7d", Limit: 5, Group: "project"}
	if v, code := x.Local(q, root); code != "" || v.(Files).Total != 0 {
		t.Error(v, code)
	}
	if _, code := x.Local(q, root+"-missing"); code != Missing {
		t.Error(code)
	}
	for _, window := range []string{"7d", "all"} {
		v, code := x.Local(Query{Window: window, Search: "demo", Limit: 5}, "")
		if code != "" || v.(Projects).Summary.UndatedFiles != 2 {
			t.Error(window, code, v)
		}
	}
}
