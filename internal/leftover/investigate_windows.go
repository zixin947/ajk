package leftover

import (
	"cmp"
	"path/filepath"
	"slices"
	"strings"
)

// InspectEntry is an observation, never a Leaf. Directory sizes are logical
// sums; a hard link can contribute to several paths.
type InspectEntry struct {
	Path                 string
	Dir, Incomplete      bool
	Bytes, Born, Written int64
	Files                int
	ModuleMention        bool
}

func inspectEntry(n *node) InspectEntry {
	return InspectEntry{Path: n.path(), Dir: n.dir, Incomplete: n.odd || n.far || n.late, Bytes: n.bytes, Born: n.born, Written: n.write, Files: n.files}
}

func (v *View) inspected(root, rel string) (*scene, *node) {
	s := v.scene(root)
	if s == nil || !filepath.IsLocal(rel) {
		return nil, nil
	}
	n := (&woods{trees: []*tree{s.tree}}).at(filepath.Join(root, rel))
	if n == nil || n.path() != rel {
		return nil, nil
	}
	return s, n
}

func (v *View) Entry(root, rel string) (InspectEntry, bool) {
	s, n := v.inspected(root, rel)
	if n == nil {
		return InspectEntry{}, false
	}
	e := inspectEntry(n)
	if info := s.scriptHints[n]; info != nil {
		e.ModuleMention = info.referenced.Load()
	}
	return e, true
}

func (v *View) Children(root, rel string) []InspectEntry {
	_, n := v.inspected(root, rel)
	if n == nil {
		return nil
	}
	out := make([]InspectEntry, 0, len(n.kids))
	for _, k := range n.kids {
		out = append(out, inspectEntry(k))
	}
	slices.SortFunc(out, func(a, b InspectEntry) int {
		return cmp.Or(cmp.Compare(b.Bytes, a.Bytes), strings.Compare(a.Path, b.Path))
	})
	return out
}

type Observation struct {
	Session int
	At      int64
	Action  string
	Exact   bool
}

// Observations are positive signals only. A path in an argument is not
// proof of a successful run, and an absent mention is not proof of disuse.
func (v *View) Observations(root, rel string) (events []Observation, keep, shared bool) {
	s, n := v.inspected(root, rel)
	if n == nil {
		return nil, false, false
	}
	voices := [...]string{"commandMention", "writeOrEdit", "agentMention", "finalMention", "userMention", "scriptMention", "keep", "shared"}
	for _, m := range n.said {
		action := voices[m.voice]
		if m.inspection {
			action = "inspection"
		} else if m.argument {
			action = "externalArgument"
		}
		events = append(events, Observation{m.session, m.at, action, m.exact})
	}
	for _, u := range n.uses {
		if !u.inspection {
			events = append(events, Observation{u.by, u.at, "useSignal", u.sure})
		}
	}
	finished := s.finished()
	for _, r := range s.launches[n] {
		r.to = max(r.to, r.reviewTo)
		if _, ok := finished(r); ok && r.reviewTo >= 0 {
			events = append(events, Observation{r.by, r.from, "ran", true})
		}
	}
	for _, r := range n.outputs {
		r.to = max(r.to, r.reviewTo)
		if _, ok := finished(r); ok && r.reviewTo >= 0 && r.has(n.write) {
			events = append(events, Observation{r.by, r.to, "outputMatch", true})
		}
	}
	slices.SortStableFunc(events, func(a, b Observation) int { return cmp.Compare(b.At, a.At) })
	return events, n.stays(true), n.talked(false)
}

type Reference struct {
	From, To, Kind string
}

// Include temporary scripts too. A directory reference can cover a file
// without naming it, so return the actual target alongside the source.
func (v *View) References(root, rel string) []Reference {
	s, n := v.inspected(root, rel)
	if n == nil {
		return nil
	}
	var out []Reference
	add := func(t tie, kind string) {
		if !s.top.holds(t.from) || !s.top.holds(t.to) || !(n.holds(t.to) || t.to.holds(n)) {
			return
		}
		if kind == "" {
			kind = "path"
			if t.to.dir {
				kind = "directory"
			}
		}
		out = append(out, Reference{t.from.path(), t.to.path(), kind})
	}
	for _, t := range s.ties {
		add(t, s.references[t])
	}
	for t, kind := range s.references {
		add(t, kind)
	}
	for _, t := range s.roams {
		add(t, "traversal")
	}
	rank := map[string]int{"directory": 2, "traversal": 1, "ambiguous": 3}
	slices.SortFunc(out, func(a, b Reference) int {
		return cmp.Or(rank[a.Kind]-rank[b.Kind], strings.Compare(a.From, b.From), strings.Compare(a.To, b.To), strings.Compare(a.Kind, b.Kind))
	})
	return slices.Compact(out)
}
