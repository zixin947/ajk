package leftover

import (
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

// cut is how a film came of some takes.
type cut struct {
	films      []*node // all there are
	of         []*node // those that came of them
	bytes      int64   // of these
	mine       map[int]bool
	makers     map[int]bool // the sessions that made the film, of those that worked with the takes
	used       []span
	scripts    map[*node]bool // that go through them
	from, over int64          // the turns it was made in
	last       int64          // when it was made
}

// cut finds the films that came of n. Each came in a turn in which the takes were
// made or worked with, by the same agent, as another film has nothing to do with
// them. A sample is not the film.
func (s *scene) cut(n *node, films []*node) cut {
	c := cut{films: films, makers: map[int]bool{}, scripts: s.scripts(n)}
	c.mine, c.used = s.whose(n)
	for _, t := range s.turns {
		at := func(u span) bool { return u.by == t.by && t.has(u.from) }
		if !c.mine[t.by] || n.last < t.from-slack && !slices.ContainsFunc(c.used, at) || s.waits(t.by, t.from, t.to) {
			continue
		}
		for _, f := range films {
			// One that is made anew under the same name keeps the time it was born.
			times := []int64{f.born, f.write}
			if f.born > t.to+slack && f.handedIn(t) {
				times = []int64{t.to} // one made later took its name
			}
			for _, at := range times {
				if !t.has(at) || at < n.first-slack || !f.known(t.by) {
					continue
				}
				if !slices.Contains(c.of, f) {
					c.of = append(c.of, f)
					c.bytes += f.bytes
				}
				c.makers[t.by] = true
				if c.from == 0 {
					c.from = t.from
				}
				c.last, c.over = max(c.last, at), max(c.over, t.to)
			}
		}
	}
	if len(c.of) == 0 { // then it goes by what was said since they were recorded
		c.makers, c.from, c.over = c.mine, 1<<62, n.last
	}
	return c
}

// waits says that by what was said in these turns the film is not the last word.
func (s *scene) waits(by int, from, to int64) bool {
	return slices.ContainsFunc(s.words, func(w remark) bool { return w.waits && w.by == by && w.from <= to+slack && w.to >= from-slack })
}

// whose lists the sessions that worked with n, or with what is in it, and when.
// Where none names it, a script did it all, and it is those at work by then.
func (s *scene) whose(n *node) (mine map[int]bool, used []span) {
	mine = map[int]bool{}
	n.each(func(k *node) {
		for _, m := range k.said {
			if m.voice == command {
				mine[m.session] = true
				used = append(used, span{from: m.at, to: m.at, by: m.session})
			}
		}
	})
	// Under this name nobody may have known it when it was made.
	if !slices.ContainsFunc(used, func(u span) bool { return u.from <= n.last+600 }) {
		for _, t := range s.turns {
			if n.last >= t.from-slack && n.first <= t.to+slack {
				mine[t.by] = true
			}
		}
	}
	return mine, used
}

// bearing is what something the user said has to do with a film that was there
// already.
type bearing int

const (
	apart   bearing = iota // it is praise, or about other work
	hinted                 // as far as anybody can tell it is not about the film, but it may be
	doubted                // nobody can tell, and the agent only answered: it may still have it to do
	wished                 // the user wants more of it
)

func (s *scene) bears(c cut, w remark) bearing {
	if w.from <= c.over+slack || !w.asks || w.tidies || w.pleased {
		return apart
	}
	makes := c.makers[w.by]
	switch {
	case c.answers(w):
		return hinted
	case w.job:
	case makes:
		// Where the agent did nothing at all, nobody can tell, unless it was a
		// question that has its answer.
		open := !s.busy(w) && (w.speaks || w.alters || w.back || !w.learns && !w.looked)
		if touched := c.touched(w); touched || w.filmed || open || c.scripted(w) {
			if touched || w.speaks {
				return wished
			}
			return doubted
		}
	// In another conversation it has to be about something from before, or name the
	// film.
	case w.filmed && again.MatchString(w.text), w.speaks && slices.ContainsFunc(c.of, func(f *node) bool { return strings.Contains(w.text, title(f)) }):
		return wished
	}
	if makes && (w.speaks || w.sounds) || !makes && (w.filmed || c.titled(w)) && !s.busy(w) {
		return hinted
	}
	return apart
}

// busy says that an agent did something then, other than to look around.
func (s *scene) busy(w remark) bool {
	did := func(r span) bool { return r.by == w.by && !r.idle && w.has(r.from) }
	return slices.ContainsFunc(s.runs, did) || slices.ContainsFunc(s.edits, did)
}

// touched says that it had to do with the takes or the film then.
func (c cut) touched(w remark) bool {
	now := func(m mention) bool { return m.session == w.by && m.voice != user && w.has(m.at) }
	return slices.ContainsFunc(c.of, func(f *node) bool { return slices.ContainsFunc(f.said, now) }) || slices.ContainsFunc(c.used, func(u span) bool { return u.by == w.by && w.has(u.from) })
}

// scripted says that it looked into what goes through the takes, or ran that.
func (c cut) scripted(w remark) bool {
	for k := range c.scripts {
		if slices.ContainsFunc(k.said, func(m mention) bool { return m.session == w.by && m.voice != user && w.has(m.at) }) {
			return true
		}
	}
	return false
}

// answers says that the film was made anew when the user asked for that, or one
// that is called like it.
func (c cut) answers(w remark) bool {
	return slices.ContainsFunc(c.films, func(f *node) bool {
		return w.has(f.done()) && slices.ContainsFunc(c.of, func(o *node) bool { return strings.HasPrefix(title(f), title(o)) })
	})
}

// titled says that somebody named the film without a word for films. A title of
// a few letters may mean anything.
func (c cut) titled(w remark) bool {
	return slices.ContainsFunc(c.of, func(f *node) bool {
		name := title(f)
		return (len(name) >= 5 || utf8.RuneCountInString(name) >= 2 && name[0] >= 0x80) && strings.Contains(w.text, name)
	})
}

// handedIn says that an agent handed over n in that turn.
func (n *node) handedIn(t span) bool {
	return slices.ContainsFunc(n.said, func(m mention) bool { return m.session == t.by && m.voice == final && t.has(m.at) })
}

func title(f *node) string {
	name := strings.ToLower(f.name)
	return strings.TrimSuffix(name, filepath.Ext(name))
}

func (s *scene) scripts(n *node) map[*node]bool {
	scripts := map[*node]bool{}
	for range 2 {
		for _, t := range s.ties {
			if n.holds(t.to) || scripts[t.to] {
				scripts[t.from] = true
			}
		}
		for _, t := range s.roams {
			if t.to.parent != nil && t.to.holds(n) {
				scripts[t.from] = true
			}
		}
	}
	return scripts
}
