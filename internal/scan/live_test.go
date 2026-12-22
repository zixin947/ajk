package scan

import (
	"fmt"
	"github.com/zixin947/ajk/internal/testenv"
	"path/filepath"
	"testing"
)

func TestLiveProjects(t *testing.T) {
	h := testenv.Home(t)
	p := Project{Root: h, Name: "app", Agents: []string{"codex"}}
	items := []Item{{Kind: Worktree, Path: h, Project: p}, {Kind: Dependency, Path: filepath.Join(h, "dep"), Project: p}, {Kind: AgentFile}, {Kind: AgentSession, Project: p}, {Kind: ToolCache}}
	first := liveProjects(h, items, nil)
	if len(first) != 3 || first[0].Done != 0 || first[0].Bytes != 0 {
		t.Fatal(first)
	}
	a := liveProjects(h, items, map[int]int64{0: 10, 1: 6, 3: 2, 4: 4})
	g := a[0]
	if g.Root != h || g.Name != "app" || g.Agents[0] != "codex" || g.Done != 2 || g.Items != 2 || g.Bytes != 10 || g.Kinds[Worktree] != 4 || g.Kinds[Dependency] != 6 || a[1].Root != "cache" || a[1].Kinds["cache"] != 4 || a[2].Root != "" || a[2].Name != "" || a[2].Kinds["session"] != 2 {
		t.Fatal(a)
	}
	items = nil
	done := map[int]int64{}
	for i := range 62 {
		items = append(items, Item{Kind: Build, Project: Project{Root: fmt.Sprint(i)}})
		done[i] = int64(i)
	}
	a = liveProjects(h, items, done)
	if len(a) != 60 || a[0].Bytes != 61 || !a[59].Rest || a[59].Root != "…" || a[59].Kinds[Build] != 3 || a[59].Done != 3 {
		t.Fatal(a)
	}
}
