package leftover

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
)

// A touch only says that this particular command addressed the path. Never
// put it in orders or outputs: it can be a read, including a later analysis.
type touch struct {
	n       *node
	run     int
	capture bool
}

type activity struct {
	span
	capture bool
}

func logFile(ext string) bool {
	switch ext {
	case ".log", ".jsonl", ".ndjson", ".csv", ".tsv":
		return true
	}
	return false
}

// Do not take a filename such as screenshot-1.png for a capture operation.
func captureCommand(low string) bool {
	if strings.Contains(low, ".screenshot(") || strings.Contains(low, ".copyfromscreen(") {
		return true
	}
	for arg := range strings.FieldsFuncSeq(low, func(r rune) bool {
		return unicode.IsSpace(r) || strings.ContainsRune(`"'=;|&()`, r)
	}) {
		arg = strings.TrimLeft(filepath.Base(arg), "-")
		switch arg {
		case "screenshot", "screencapture", "screencap", "capture", "capturepath", "screenshotpath":
			return true
		}
		switch filepath.Ext(arg) {
		case ".ps1", ".py", ".js", ".exe":
			if strings.Contains(arg, "capture") || strings.Contains(arg, "screenshot") {
				return true
			}
		}
	}
	return false
}

func (h *hearer) reviewTouches(names []named, low string) {
	capture := false
	if slices.ContainsFunc(names, func(m named) bool { return m.exact && kindOf(m.n.name) == picture }) {
		capture = captureCommand(low)
	}
	for _, m := range names {
		n := m.n
		if !m.exact || n.parent == nil || m.voice != command {
			continue
		}
		ext := strings.ToLower(filepath.Ext(n.name))
		if !n.dir && !logFile(ext) && !(capture && kindOf(n.name) == picture) {
			continue
		}
		h.t.touches = append(h.t.touches, touch{n, len(h.t.runs) - 1, capture})
	}
}

// A parent-level instruction still protects every child from cleanup.
// Distinguish that from explicitly named files and protection markers,
// which must not even be suggested for review.
func processScope(n *node) (string, bool) {
	if n.pinned > 0 || n.delivered || n.imported || n.told(false, true) {
		return "", false
	}
	for d := n; d != nil; d = d.parent {
		if d.signed || pinning(d.name) {
			return "", false
		}
	}
	if n.stays(true) {
		return "ancestor", true
	}
	return "", true
}

func (a activity) confirmed(finished func(span) (span, bool)) (span, bool) {
	if a.reviewTo < 0 || a.idle || a.works[fetch] || a.works[unpack] {
		return span{}, false
	}
	a.to = max(a.to, a.reviewTo)
	return finished(a.span)
}

// A tool can create and use a helper in a compound call without a literal
// interpreter invocation. Report that weaker evidence separately. A failed
// or unfinished literal launch must not fall back to a mere mention.
func (s *scene) singleTask(n *node, finished func(span) (span, bool), now int64) (span, string) {
	info := s.scriptHints[n]
	if info == nil || n.late || n.opened() || n.bytes > noteSize || n.docs+n.needs+n.lone+n.away+n.cited > 0 ||
		n.original ||
		info.referenced.Load() || now-max(n.write, n.reviewActivity()) < untouched {
		return span{}, ""
	}
	runs, evidence := s.launches[n], "singleTask"
	folder := wordsOf(n.parent.name)
	if n.shed() == nil && !folder[trying] && !folder[unpacked] && !folder[equipment] {
		return span{}, ""
	}
	if len(runs) == 0 {
		if n.shed() == nil {
			return span{}, ""
		}
		switch strings.ToLower(filepath.Ext(n.name)) {
		case ".py", ".ps1", ".sh", ".js", ".mjs", ".bat", ".cmd", ".go":
		default:
			return span{}, ""
		}
		evidence = "authored"
		for _, a := range s.touches[n] {
			if a.reviewTo > 0 && a.has(n.born) && a.has(n.write) {
				runs = append(runs, a.span)
			}
		}
	}
	var found span
	for _, r := range runs {
		t, ok := (activity{span: r}).confirmed(finished)
		if !ok || !t.has(n.born) || !t.has(n.write) || now-t.to < untouched || n.write > max(r.to, r.reviewTo)+slack {
			continue
		}
		if !slices.ContainsFunc(n.said, func(m mention) bool {
			return m.voice == wrote && m.exact && m.session == t.by && t.has(m.at) &&
				m.at <= r.from+slack && m.at >= n.born-slack && m.at <= n.born+slack
		}) {
			continue
		}
		if slices.ContainsFunc(n.uses, func(u use) bool { return !u.inspection && (u.by != t.by || !t.has(u.at)) }) {
			continue
		}
		if found.to != 0 && found != t {
			return span{}, ""
		}
		found = t
	}
	return found, evidence
}

func (v *View) processFiles(ctx context.Context, s *scene, finished func(span) (span, bool), available func(*node) bool, skip func(string) bool, claimed map[*node]bool) []Review {
	var out []Review
	path := func(n *node) string { return filepath.Join(s.root, n.path()) }
	for n := range s.scriptHints {
		if ctx.Err() != nil {
			return nil
		}
		if claimed[n] || n.own == 0 || !available(n) {
			continue
		}
		scope, ok := processScope(n)
		if !ok || scope == "" && n.talked(false) {
			continue
		}
		if task, evidence := s.singleTask(n, finished, v.now.Unix()); task.to != 0 {
			out = append(out, Review{Kind: "script", Path: path(n), Agent: v.v.agents[task.by], At: time.Unix(task.to, 0),
				Bytes: n.bytes, Evidence: evidence, Protection: scope, Referenced: n.talked(false)})
		}
	}

	type batch struct {
		dir                   *node
		task                  span
		kind, evidence, scope string
	}
	groups := map[batch]*Review{}
	add := func(n, dir *node, t span, kind, evidence, scope string) {
		// A matched image tree can contain both original material and
		// generated previews. Keep their evidence and byte counts separate.
		if kind == "images" && scope == "" && n.original {
			scope = "source"
		}
		key := batch{dir, t, kind, evidence, scope}
		g := groups[key]
		if g == nil {
			g = &Review{Kind: kind, Path: path(dir), Agent: v.v.agents[t.by], At: time.Unix(t.to, 0),
				Evidence: evidence, Protection: scope}
			groups[key] = g
		}
		name := n.name
		if dir != n.parent {
			name = strings.TrimPrefix(n.path(), dir.path()+string(filepath.Separator))
		}
		g.Names = append(g.Names, name)
		g.Bytes += n.bytes
		g.Referenced = g.Referenced || n.talked(false) || n.docs+n.away+n.cited > 0
	}
	var candidates []*node
	for n := range s.touches {
		if !n.dir && !claimed[n] && kindOf(n.name) != source {
			candidates = append(candidates, n)
		}
	}
	slices.SortFunc(candidates, func(a, b *node) int { return strings.Compare(a.path(), b.path()) })
	room := noteRoom
	for _, n := range candidates {
		if ctx.Err() != nil {
			return nil
		}
		scope, ok := processScope(n)
		if !ok || n.given() || !available(n) {
			continue
		}
		ext := strings.ToLower(filepath.Ext(n.name))
		if logFile(ext) {
			if t := s.logTask(n, finished); t.to != 0 && s.traceSample(n, &room) {
				add(n, n.parent, t, "logs", "trace", scope)
			}
		} else if strings.ContainsAny(strings.TrimSuffix(n.name, filepath.Ext(n.name)), "0123456789") {
			for _, a := range s.touches[n] {
				t, ok := a.confirmed(finished)
				a.to = max(a.to, a.reviewTo)
				if ok && a.capture && !a.works[copying] && a.has(n.born) && a.has(n.write) && imageHeader(n, s.sample(n, 24, &room)) {
					add(n, n.parent, t, "screens", "capture", scope)
					break
				}
			}
		}
	}
	for key, g := range groups {
		if key.kind != "screens" {
			continue
		}
		if len(g.Names) < 2 {
			delete(groups, key)
			continue
		}
		for _, name := range g.Names {
			claimed[key.dir.kids[strings.ToLower(name)]] = true
		}
	}
	s.imageCopies(ctx, finished, available, skip, claimed, add)
	for _, g := range groups {
		slices.Sort(g.Names)
		out = append(out, *g)
	}
	return out
}
