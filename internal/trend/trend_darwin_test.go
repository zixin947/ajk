package trend

import (
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/history"
	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDaily(t *testing.T) {
	h := testenv.Home(t)
	p := appdir.Paths{State: h}
	now := time.Now()
	// Most of what is in the tree is shared with other places and takes no room of its own.
	first, second := int64(100000000), int64(90000000)
	item := scan.Item{Path: h + "/tree", Kind: scan.Worktree, Size: scan.Size{Bytes: 700000000, Freeable: &first}, Project: scan.Project{Root: h}}
	child := item
	child.Kind = scan.Dependency
	child.Path += "/node_modules"
	record := item
	record.Kind = scan.AgentSession
	record.Path = h + "/private"
	r := scan.Result{ReadableRoot: true, Roots: []string{h}, Items: []scan.Item{item, child, record}}
	old := now.Add(-48 * time.Hour)
	if Record(p, r, old, true) != nil || Record(p, r, old.Add(time.Minute), true) != nil {
		t.Fatal("no baseline")
	}
	j, e := history.Start(p.HistoryFile(), "test")
	if e != nil {
		t.Fatal(e)
	}
	if e = j.Write(history.Event{Type: "item", ID: "test", Path: item.Path, ProjectRoot: h, Result: &safety.Result{Bytes: 80000000}}); e != nil {
		t.Fatal(e)
	}
	j.Close()
	r.Items[0].Size.Freeable = &second
	got := Record(p, r, time.Now(), true)
	if got == nil || got.Added != 70000000 || got.Net != -10000000 || len(got.Projects) != 1 || got.Projects[0].Added != got.Added || len(got.Points) != 2 {
		t.Fatal(got)
	}
	r.Roots = []string{h + "/new"}
	if Record(p, r, time.Now(), false) == nil {
		t.Fatal("discovered root reset trend")
	}
	p.Config = h
	cfg := appdir.Config{Roots: r.Roots}
	if e := p.SaveConfig(cfg); e != nil {
		t.Fatal(e)
	}
	if Record(p, r, time.Now(), false) != nil {
		t.Fatal("scope")
	}
	if e = os.WriteFile(filepath.Join(h, "usage.json"), []byte("{"), 0600); e != nil {
		t.Fatal(e)
	}
	if Record(p, r, time.Now(), true) != nil {
		t.Fatal("corrupt")
	}
}

func TestMovingRoots(t *testing.T) {
	h := testenv.Home(t)
	now := time.Now()
	old := now.Add(-169 * time.Hour)
	before := sample{Point: Point{Time: old}, Projects: map[string]Project{"gone": {Delta: Delta{Net: 200000000}}}, Roots: []string{h + "/stable"}}
	newDir := filepath.Join(h, "new")
	if e := os.Mkdir(newDir, 0700); e != nil {
		t.Fatal(e)
	}
	after := sample{Point: Point{Time: time.Now()}, Projects: map[string]Project{}}
	for k, n := range map[string]int64{h + "/stable/tiny": 100, newDir: 60000000, h + "/unknown": 90000000} {
		after.Projects[k] = Project{Project: scan.Project{Root: k}, Delta: Delta{Net: n}}
	}
	got := compare([]sample{before, after}, filepath.Join(h, "none"))
	if got == nil || got.Added != 60000100 || got.Net != -139999900 || got.Days != 7 || len(got.Projects) != 1 {
		t.Fatal(got)
	}
}
