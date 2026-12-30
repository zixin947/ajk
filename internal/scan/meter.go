package scan

import (
	"cmp"
	"context"
	"os"
	"path/filepath"
	"slices"

	"github.com/zixin947/ajk/internal/appdir"
)

// Meter contains only facts that the legacy item list cannot express. Source
// bytes exclude separately listed files, even when a parent row includes them.
type Meter struct {
	Projects []string
	Sources  map[string]Source
	Gaps     []Gap
}
type Source struct {
	Issue       string `json:",omitempty"`
	DisplayRoot string `json:",omitempty"`
	Location    string
	Reason      string `json:",omitempty"`
	Files       int
	Bytes       int64
	File        bool
	Duplicate   bool `json:",omitempty"`
}
type Gap struct{ Agent, Kind, Path, Code string }

func (m *Meter) put(id string, v Source) {
	if m.Sources == nil {
		m.Sources = map[string]Source{}
	}
	m.Sources[id] = v
}
func (m *Meter) gap(agent, kind, path string, e error) {
	code := "io"
	if e == nil {
		code = "unsafe"
	} else if os.IsPermission(e) {
		code = "denied"
	}
	m.Gaps = append(m.Gaps, Gap{agent, kind, path, code})
}
func (m *Meter) link(agent, kind, path string) {
	m.Gaps = append(m.Gaps, Gap{agent, kind, path, "symlink"})
}
func (m *Meter) limit(agent, kind, path string) {
	m.Gaps = append(m.Gaps, Gap{agent, kind, path, "limit"})
}

func (i Item) UsageKind() string {
	switch i.Kind {
	case AgentSession:
		// These catalog entries describe one multi-project database, not
		// individual sessions like Cursor's per-chat store.db.
		switch i.Agent {
		case "opencode", "devin", "hermes", "zcode", "catpaw":
			return "database"
		}
		return "session"
	case AgentLog:
		return "log"
	case AgentStorage:
		if i.StorageKind == "other" {
			switch {
			case i.Agent == "codex" && filepath.Base(i.Path) == "rollout-images":
				return "images"
			case i.Agent == "opencode" && filepath.Base(i.Path) == "tool-output":
				return "output"
			}
		}
		// The directory remainder includes attachments, not individual sessions.
		if i.StorageKind == "session" && i.Path != "" {
			return "other"
		}
		return i.StorageKind
	case AgentCache:
		if i.StorageKind == "blob" {
			return "blob"
		}
	}
	return ""
}

// Assign multi-linked content in a deterministic order, before ordinary
// targets. Records and explicit files own their bytes ahead of broad roots.
func (r *Result) meterOrder() ([]int, map[string]bool) {
	var order []int
	var rest []int
	var mask map[string]bool
	if len(r.Meter.Sources) > 0 {
		mask = map[string]bool{}
	}
	for j, i := range r.Items {
		if mask != nil && i.UsageKind() != "" {
			order = append(order, j)
			mask[i.Path] = true
		} else {
			rest = append(rest, j)
		}
	}
	priority := func(i Item) int {
		if i.StorageKind == "model" {
			return 3
		}
		if i.Kind == AgentSession || i.Kind == AgentLog {
			return 0
		}
		if r.Meter.Sources[i.ID].File || i.StorageKind == "blob" {
			return 1
		}
		return 2
	}
	slices.SortFunc(order, func(a, b int) int {
		i, j := r.Items[a], r.Items[b]
		return cmp.Or(cmp.Compare(priority(i), priority(j)), cmp.Compare(i.Agent, j.Agent), cmp.Compare(i.UsageKind(), j.UsageKind()), cmp.Compare(i.Path, j.Path))
	})
	return append(order, rest...), mask
}

// Preserve inclusive legacy directory sizes by adding measured children,
// never by subtracting independently measured totals.
func (r *Result) finishMeter(count []int, issues []string) {
	if len(r.Meter.Sources) == 0 {
		return
	}
	parents := map[string]*Item{}
	for n := range r.Items {
		i := &r.Items[n]
		if i.Kind == AgentStorage {
			parents[i.Path] = i
		}
	}
	for n, i := range r.Items {
		src, ok := r.Meter.Sources[i.ID]
		if !ok || src.Duplicate {
			continue
		}
		src.Files = count[n]
		src.Issue = issues[n]
		if src.File && src.Files == 0 {
			if i.Size.Status == "complete" {
				src.Duplicate = true
			} else {
				src.Files = 1
			}
		}
		src.Bytes = i.Size.Bytes
		r.Meter.Sources[i.ID] = src
	}
	// Store all exclusive sizes before adding any children. CLI discovery
	// and the full scan can publish the same files in different orders.
	for _, i := range r.Items {
		if i.Kind != AgentSession && i.Kind != AgentLog {
			continue
		}
		for d := i.Path; d != filepath.Dir(d); d = filepath.Dir(d) {
			if p := parents[d]; p != nil {
				if d == i.Path {
					// The legacy catalog also lists the shared OpenCode database.
					// Keep both IDs visible but only one source in the index.
					alias := r.Meter.Sources[p.ID]
					alias.Duplicate = true
					r.Meter.Sources[p.ID] = alias
					p.Size = i.Size
					break
				}
				p.Size.add(footprint{i.Size.Bytes, i.Size.Estimate() - i.Size.Bytes})
				if i.Size.Status != "complete" && p.Size.Status == "complete" {
					p.Size.Status = "partial"
				}
				break
			}
		}
	}
}

// Contribution is one exclusive observation. A gap has no Item, never an
// invented zero measurement. This stream is shared by growth and all views.
type Contribution struct {
	Item                                *Item
	Agent, Kind, Location, Status, Code string
	Bytes                               int64
	Files                               int
	Reason                              string
}

func (r *Result) Occupancy(yield func(Contribution) bool) {
	for j := range r.Items {
		i := &r.Items[j]
		k := i.UsageKind()
		if k == "" || i.Agent == "" || i.Path == "" && i.Kind != AgentStorage {
			continue
		}
		src, ok := r.Meter.Sources[i.ID]
		if src.Duplicate {
			continue
		}
		if !ok {
			src = Source{Location: i.Path, Bytes: i.Size.Bytes, Files: 1}
		}
		status := i.Size.Status
		if src.Bytes < 0 || status != "partial" && status != "complete" {
			status = "unknown"
			src.Bytes = 0
		}
		code := ""
		if status != "complete" {
			code = cmp.Or(src.Issue, "io")
		}
		if !yield(Contribution{i, i.Agent, k, src.Location, status, code, src.Bytes, src.Files, src.Reason}) {
			return
		}
	}
	for _, g := range r.Meter.Gaps {
		if !yield(Contribution{Agent: g.Agent, Kind: g.Kind, Location: g.Path, Status: "unknown", Code: g.Code}) {
			return
		}
	}
}

// RunUsage shares normal project discovery and bounded record headers. Exit
// before action indexing, write attribution, cleanup tooling or history.
func RunUsage(home string, c appdir.Config) Result {
	s := newScanner()
	s.usageOnly = true
	return s.run(context.Background(), home, c, nil, true, nil, nil, nil)
}
func (s *scanner) measureUsage(c appdir.Config) Result {
	s.groupLoose()
	s.result.persist = nil
	if !disabled(c, "cursor") && cursorBlob != nil {
		if home, e := filepath.EvalSymlinks(s.home); e == nil {
			s.addCursorBlob(home, c)
		}
	}
	if collectStorage != nil {
		collectStorage(s)
	}
	s.result.Items = slices.DeleteFunc(s.result.Items, func(i Item) bool {
		if i.Kind == Worktree || i.Kind == Dependency || i.Kind.BuildLike() {
			s.result.Meter.Projects = append(s.result.Meter.Projects, i.Project.Root)
		}
		return i.UsageKind() == ""
	})
	measureContext(s.ctx, &s.result, func(int, int) {})
	return s.result
}
