package scan

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTempGroupsAndCache(t *testing.T) {
	s, root, _ := mixedTemp(t, 1)
	old := tempNow
	tempNow = futureTemp
	t.Cleanup(func() { tempNow = old })
	for _, name := range []string{"second", "bad"} {
		d := filepath.Join(root, "uv/archive-v0", name)
		write(t, filepath.Join(d, "demo.dist-info/RECORD"), wheelRecord("pkg/demo.py", "data"))
		write(t, filepath.Join(d, "pkg/demo.py"), "data")
		if name == "bad" {
			write(t, filepath.Join(d, "report.txt"), "keep")
		}
	}
	resolveTemps(s)
	v := s.temps[0]
	run := func() []Item { return displayTemps(t.Context(), v, map[string]tempRecord{}) }
	cold := run()
	warm := run()
	if len(cold) != len(warm) || len(cold) == 0 {
		t.Fatal("missing cached rows")
	}
	rows, groups := TempRows(warm)
	var group Item
	for _, i := range rows {
		if i.TempKind == "uv-wheel" && i.DeleteMode == Permanent {
			group = i
		}
	}
	if len(groups[group.ID]) != 2 || group.Size.Estimate() != int64(8+len(wheelRecord("pkg/demo.py", "data"))+len(wheelRecord("demo/__init__.py", "demo"))) || group.DisplayName != "uv 缓存" {
		t.Fatalf("unexpected group %d %d", len(groups[group.ID]), group.Size.Estimate())
	}
	ids := map[string]bool{group.ID: true}
	ExpandTemps(warm, ids)
	if len(ids) != 2 {
		t.Fatal(ids)
	}
	for _, i := range warm {
		if i.temp.verify != nil || i.CheckTemp(t.Context(), "") == nil {
			t.Fatal("display cache authorized deletion")
		}
		if ids[i.ID] && filepath.Base(i.Path) == "bad" {
			t.Fatal("unverified member")
		}
	}
	// A deep overwrite may leave all top-level clocks unchanged. Recheck
	// the original members independently, and never include a newly added one.
	write(t, filepath.Join(root, "uv/archive-v0/second/pkg/demo.py"), "new!")
	fresh := tempItems(t.Context(), v, tempNow, map[string]tempRecord{})
	matched := 0
	for _, i := range warm {
		for _, j := range fresh {
			if ids[i.ID] && j.ID == i.ID && i.SameTemp(j) {
				matched++
			}
		}
	}
	if matched != 1 {
		t.Fatal("unexpected matching members", matched)
	}
	write(t, filepath.Join(root, "uv/archive-v0/second/report.log"), "keep")
	for _, i := range run() {
		if filepath.Base(i.Path) == "second" {
			if i.DeleteMode != Trash || i.Rebuildable {
				t.Fatal("changed wheel still permanent")
			}
			return
		}
	}
	t.Fatal("missing manual fallback")
}

func TestTempRecentMemberOnly(t *testing.T) {
	_, root, _ := mixedTemp(t, 3)
	other := filepath.Join(root, "uv/archive-v0/new")
	write(t, filepath.Join(other, "demo.dist-info/RECORD"), "r")
	file := filepath.Join(other, "demo/file.py")
	write(t, file, "data")
	now := futureTemp()
	mustTemp(t, os.Chtimes(file, now, now))
	tree, e := inspectTemp(t.Context(), root, now, false)
	mustTemp(t, e)
	if !tree.wholeBlocked {
		t.Fatal("container eligible")
	}
	count := 0
	for _, b := range tree.blocks {
		if b.kind == "uv-wheel" {
			count++
			if b.path == other {
				t.Fatal("recent block")
			}
		}
	}
	if count != 1 {
		t.Fatal("unchanged sibling missing")
	}
}

func TestTempGroupNames(t *testing.T) {
	rows, _ := TempRows([]Item{{Path: "/test/project/.venv", StorageKind: "agent-temp", TempKind: "venv", DeleteMode: Permanent}, {Path: "/test/project/node_modules", StorageKind: "agent-temp", TempKind: "node", DeleteMode: Permanent}})
	if len(rows) != 2 || rows[0].DisplayName != "project · .venv" || rows[1].DisplayName != "project · node_modules" {
		t.Fatal(rows)
	}
}

func GroupFixture(t *testing.T) ([]Item, string) {
	s, root, _ := mixedTemp(t, 2)
	write(t, filepath.Join(root, "uv/archive-v0/second/demo.dist-info/RECORD"), wheelRecord("demo/file.py", "data"))
	write(t, filepath.Join(root, "uv/archive-v0/second/demo/file.py"), "data")
	old := tempNow
	tempNow = futureTemp
	defer func() { tempNow = old }()
	appendTemps(s, nil)
	var items []Item
	for _, i := range s.result.Items {
		if i.TempKind == "uv-wheel" && i.DeleteMode == Permanent {
			items = append(items, i)
		}
	}
	if len(items) != 2 {
		t.Fatal("missing members")
	}
	return items, root
}
