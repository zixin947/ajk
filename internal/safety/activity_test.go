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
}
