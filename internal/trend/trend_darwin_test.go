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
	item := scan.Item{Path: h + "/tree", Kind: scan.Worktree, Size: scan.Size{Bytes: 100000000}, Project: scan.Project{Root: h}}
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
	if e = j.Write(history.Event{Type: "item", ID: "test", Path: item.Path, ProjectRoot: h, ContentBytes: 80000000, Result: &safety.Result{}}); e != nil {
		t.Fatal(e)
	}
	j.Close()
	r.Items[0].Size.Bytes = 90000000
	got := Record(p, r, time.Now(), true)
	if got == nil || got.Added != 70000000 || got.Net != -10000000 || len(got.Projects) != 1 || got.Projects[0].Added != got.Added || len(got.Points) != 2 {
		t.Fatal(got)
	}
	r.Roots = []string{h + "/new"}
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
