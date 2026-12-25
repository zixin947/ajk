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
	first := liveProjects(items, nil)
	if len(first) != 2 || first[0].Done != 0 || first[0].Bytes != 0 {
		t.Fatal(first)
	}
	a := liveProjects(items, map[int]int64{0: 10, 1: 6, 3: 2, 4: 4})
	g := a[0]
	if len(a) != 2 || g.Root != h || g.Name != "app" || g.Agents[0] != "codex" || g.Done != 2 || g.Items != 2 || g.Bytes != 10 || g.Kinds[Worktree] != 4 || g.Kinds[Dependency] != 6 || a[1].Root != "cache" || a[1].Kinds["cache"] != 4 {
		t.Fatal(a)
	}
	items = nil
	done := map[int]int64{}
	for i := range 62 {
		items = append(items, Item{Kind: Build, Project: Project{Root: fmt.Sprint(i)}})
		done[i] = int64(i)
	}
	a = liveProjects(items, done)
	if len(a) != 60 || a[0].Bytes != 61 || !a[59].Rest || a[59].Root != "…" || a[59].Kinds[Build] != 3 || a[59].Done != 3 {
		t.Fatal(a)
	}
}

func TestLiveAgentCleanup(t *testing.T) {
	items := []Item{{Kind: ToolCache}, {Kind: AgentCache, Agent: "codex"}, {Kind: AgentVersion, Agent: "cursor"}}
	for _, done := range []map[int]int64{nil, {0: 10, 1: 20, 2: 30}} {
		rows := liveProjects(items, done)
		if len(rows) != 2 {
			t.Fatal(rows)
		}
		for _, p := range rows {
			switch p.Root {
			case "agent":
				if p.Items != 2 || p.Bytes != done[1]+done[2] || p.Kinds["agent"] != p.Bytes || p.Kinds["cache"] != 0 || len(p.Agents) != 2 {
					t.Fatal(p)
				}
			case "cache":
				if p.Items != 1 || p.Bytes != done[0] || p.Kinds["cache"] != p.Bytes || len(p.Agents) != 0 {
					t.Fatal(p)
				}
			default:
				t.Fatal(p)
			}
		}
	}
}
