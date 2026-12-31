package safety

import (
	"github.com/zixin947/ajk/internal/scan"
	"testing"
)

func TestProjectBusy(t *testing.T) {
	root := t.TempDir()
	item := scan.Item{Kind: scan.Dependency, ActivityRoot: root}
	for _, external := range []bool{false, true} {
		i := Inspector{paths: map[string]bool{}}
		if external {
			i.paths[root] = true
		}
		includeSelf(i.paths, map[string]bool{root: true})
		if i.ProjectBusy(item) != external || !i.paths[root] {
			t.Fatal(external)
		}
	}
	unknown := Inspector{unknown: true, paths: map[string]bool{}}
	if !unknown.ProjectBusy(item) {
		t.Fatal("an incomplete process snapshot must protect project candidates")
	}
	partial := Inspector{Warning: "some processes could not be inspected", paths: map[string]bool{}}
	if partial.ProjectBusy(item) {
		t.Fatal("an unrelated process warning must not make every project busy")
	}
	ordinary := item
	ordinary.Kind = scan.AgentSession
	if unknown.ProjectBusy(ordinary) {
		t.Fatal("an incomplete process snapshot must not protect unrelated temporary items")
	}
}
