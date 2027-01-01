package leftover

import (
	"cmp"
	"context"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

func (n *node) referenced() bool {
	return n.pathUsed || n.talked(false) || n.needs+n.away+n.cited > 0 || n.opened() || n.imported || n.delivered
}

// A sequence number is not a version. Only an explicit version, trial or
// revision marker can connect two otherwise identical output names.
var versionTag = compile(`(?i)[-_. ](?:v\d+|rev\d+|draft\d*|trial\d*|retry\d*|test\d*|final|草稿|试录|终稿)$`)

func outputFamily(n *node) string {
	name := strings.ToLower(n.name)
	ext := filepath.Ext(name)
	return versionTag.ReplaceAllString(strings.TrimSuffix(name, ext), "") + ext
}

func (v *View) replacements(s *scene, finished func(span) (span, bool), eligible func(*node) bool, claimed map[*node]bool) (out []Review) {
	type family struct {
		dir  *node
		name string
		task span
	}
	type attempt struct {
		n      *node
		run    span
		failed bool
	}
	groups := map[family][]attempt{}
	s.top.each(func(n *node) {
		if n.dir || n.shed() == nil || len(n.outputs)+len(s.failedOutputs[n]) == 0 || n.far || n.bytes == 0 {
			return
		}
		add := func(r span, failed bool) {
			if !r.works[render] || r.reviewTo < 0 || r.wait {
				return
			}
			r.to = max(r.to, r.reviewTo)
			if !r.has(n.born) || !r.has(n.write) {
				return
			}
			// The enclosing turn must have completed, including for an
			// unsuccessful first attempt. Never change the actual run.
			turn := r
			turn.failed = false
			if t, ok := finished(turn); ok {
				k := family{n.parent, outputFamily(n), t}
				groups[k] = append(groups[k], attempt{n, r, failed})
			}
		}
		for _, r := range n.outputs {
			add(r, false)
		}
		for _, r := range s.failedOutputs[n] {
			add(r, true)
		}
	})
	for k, group := range groups {
		if len(group) < 2 {
			continue
		}
		slices.SortFunc(group, func(a, b attempt) int { return cmp.Compare(b.run.from, a.run.from) })
		last := group[0]
		if last.failed || group[1].run.to >= last.run.from {
			continue
		}
		for _, a := range group[1:] {
			n := a.n
			if claimed[n] || n == last.n || a.run.to >= last.run.from || !eligible(n) || n.referenced() || n.original || n.given() ||
				!a.failed && (strings.EqualFold(n.name, k.name) || !last.n.delivered && !last.n.talked(false)) {
				continue
			}
			evidence := "superseded"
			if a.failed {
				evidence = "retry"
			}
			out = append(out, Review{Kind: "versions", Evidence: evidence, Path: filepath.Join(s.root, n.path()), Peer: filepath.Join(s.root, last.n.path()),
				At: time.Unix(k.task.to, 0), Agent: v.v.agents[k.task.by], Bytes: n.bytes})
			claimed[n] = true
		}
	}
	return out
}

// This is intentionally independent of recorder names and session formats.
// An input event log or a timestamp for every frame is a stronger clue than
// a bare frame count. Even a match cannot prove who created the footage.
func (v *View) lifecycle(ctx context.Context, s *scene, finished func(span) (span, bool), observable func(*node) bool, claimed map[*node]bool, budget *movieBudget) []Review {
	eligible := func(n *node) bool { return n.alien == 0 && observable(n) && !n.stays(true) }
	out := v.replacements(s, finished, eligible, claimed)
	out = append(out, v.workspaces(ctx, s, finished, eligible, claimed)...)
	eligible = func(n *node) bool {
		if (n.alien != 0 && len(s.homes) > 0) || !observable(n) {
			return false
		}
		scope, ok := processScope(n)
		return ok && (scope == "" || retainedBatch(n.parent))
	}
	var films []*node
	s.top.each(func(n *node) {
		if n.dir || claimed[n] || n.shed() == nil || n.far || n.bytes == 0 || len(s.failedOutputs[n]) != 0 {
			return
		}
		switch strings.ToLower(filepath.Ext(n.name)) {
		case ".mp4", ".mov", ".m4v":
			films = append(films, n)
		}
	})
	slices.SortFunc(films, func(a, b *node) int { return strings.Compare(a.path(), b.path()) })
	groups := map[*node]*Review{}
	for _, n := range films {
		if ctx.Err() != nil || budget.files <= 0 {
			break
		}
		side := n.parent.kids[strings.ToLower(strings.TrimSuffix(n.name, filepath.Ext(n.name)))+".json"]
		if side == nil || side.dir || !synchronous(n, side) || !eligible(n) || !eligible(side) || !budget.match(s, n, side, true) {
			continue
		}
		g := groups[n.parent]
		if g == nil {
			g = &Review{Kind: "recordings", Evidence: "telemetry", Path: filepath.Join(s.root, n.parent.path()), Protection: "source"}
			if retainedBatch(n.parent) {
				g.Protection = "retained"
			}
			groups[n.parent] = g
		}
		g.Names = append(g.Names, n.name)
		g.Bytes += n.bytes
		g.Sidecars++
		g.Referenced = g.Referenced || n.referenced()
		g.At = time.Unix(max(g.At.Unix(), n.write), 0)
	}
	for dir, g := range groups {
		if len(g.Names) >= 2 {
			out = append(out, *g)
			for _, name := range g.Names {
				claimed[dir.kids[strings.ToLower(name)]] = true
			}
		}
	}
	return out
}

// A temporary browser profile also contains cookies, passwords and settings.
// Only report cache entries written during its confirmed creation command.
func (v *View) workspaces(ctx context.Context, s *scene, finished func(span) (span, bool), eligible func(*node) bool, claimed map[*node]bool) (out []Review) {
	s.top.each(func(dir *node) {
		if ctx.Err() != nil || !dir.dir || dir.shed() == nil || dir.kids["local state"] == nil || dir.kids["default"] == nil ||
			dir.odd || dir.repo || dir.given() || dir.talked(false) || dir.stays(true) || dir.opened() {
			return
		}
		for _, r := range dir.outputs {
			r.to = max(r.to, r.reviewTo)
			t, ok := finished(r)
			if !ok || !r.works[render] || r.reviewTo < 0 || !r.has(dir.born) || v.now.Unix()-max(t.to, dir.write) < untouched ||
				slices.ContainsFunc(dir.taken(), func(u use) bool { return !u.inspection && u.at > t.to+slack }) {
				continue
			}
			g := Review{Kind: "workspace", Evidence: "profileCache", Path: filepath.Join(s.root, dir.path()), Agent: v.v.agents[t.by], At: time.Unix(t.to, 0)}
			for _, sub := range []string{"default/cache/cache_data", "default/code cache/js", "default/code cache/wasm", "default/gpucache"} {
				d := dir.down(sub)
				if d == nil || !d.dir {
					continue
				}
				for _, n := range d.kids {
					if n.dir || claimed[n] || !r.has(n.born) || !r.has(n.write) || n.referenced() || !eligible(n) || n.own > 0 ||
						kindOf(n.name) == source || kindOf(n.name) == office {
						continue
					}
					g.Names = append(g.Names, strings.TrimPrefix(n.path(), dir.path()+`\`))
					g.Bytes += n.bytes
				}
			}
			if len(g.Names) >= 3 {
				slices.Sort(g.Names)
				out = append(out, g)
			}
			break
		}
	})
	return out
}
