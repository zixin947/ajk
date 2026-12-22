package scan

import (
	"cmp"
	"slices"
)

type LiveProject struct {
	Project
	Items int            `json:"items"`
	Done  int            `json:"done"`
	Bytes int64          `json:"bytes"`
	Kinds map[Kind]int64 `json:"kinds"`
	Rest  bool           `json:"rest,omitempty"`
}

func liveProjects(home string, items []Item, done map[int]int64) []LiveProject {
	groups := map[string]*LiveProject{}
	newGroup := func(p Project) *LiveProject {
		p.Agents = append([]string{}, p.Agents...)
		return &LiveProject{Project: p, Kinds: map[Kind]int64{Build: 0, Dependency: 0, Worktree: 0, "session": 0, "cache": 0, "temp": 0}}
	}
	var trees []int
	for i, v := range items {
		if v.Kind == Worktree {
			trees = append(trees, i)
		}
	}
	children := map[int]int64{}
	for i, n := range done {
		best := -1
		for _, j := range trees {
			if i != j && contains(items[j].Path, items[i].Path) && (best < 0 || len(items[j].Path) > len(items[best].Path)) {
				best = j
			}
		}
		if best >= 0 {
			children[best] += n
		}
	}
	for i, v := range items {
		if v.Kind == AgentFile || v.DeleteMode == ReportOnly {
			continue
		}
		p, k := v.Project, v.Kind
		switch k {
		case AgentSession, AgentLog:
			k = "session"
			if p.Root == home || p.Root == "" {
				p = Project{}
			}
		case AgentTemp:
			k = "temp"
		case ToolCache:
			p = Project{Root: "cache"}
			k = "cache"
		}
		g := groups[p.Root]
		if g == nil {
			g = newGroup(p)
			groups[p.Root] = g
		}
		for _, a := range append(slices.Clone(p.Agents), v.Agent) {
			if a != "" && !slices.Contains(g.Agents, a) {
				g.Agents = append(g.Agents, a)
			}
		}
		g.Items++
		if n, ok := done[i]; ok {
			n = max(0, n-children[i])
			g.Done++
			g.Bytes += n
			g.Kinds[k] += n
		}
	}
	out := make([]LiveProject, 0, len(groups))
	for _, g := range groups {
		slices.Sort(g.Agents)
		out = append(out, *g)
	}
	slices.SortFunc(out, func(a, b LiveProject) int { return cmp.Or(cmp.Compare(b.Bytes, a.Bytes), cmp.Compare(a.Root, b.Root)) })
	if len(out) > 60 {
		rest := newGroup(Project{Root: "…"})
		rest.Rest = true
		for _, g := range out[59:] {
			rest.Items += g.Items
			rest.Done += g.Done
			rest.Bytes += g.Bytes
			for k, n := range g.Kinds {
				rest.Kinds[k] += n
			}
		}
		out = append(out[:59], *rest)
	}
	return out
}
