package leftover

import (
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

// cut is how a film came of some takes.
type cut struct {
	takes      *node
	films      []*node // all there are
	of         []*node // those that came of them
	bytes      int64   // of these
	mine       map[int]bool
	makers     map[int]bool     // the sessions that made the film, of those that worked with the takes
	used       []span           // when the takes were named by a command
	worked     []span           // and that did more than to look at what is there
	scripts    map[*node]bool   // that go through them
	from, over int64            // the turns it was made in
	last       int64            // when it was made
	names      []string         // what the takes and the film are about, by what they are called
	asked      []string         // what the user said when they asked for it
	others     []*node          // other films, and other folders of takes
	foreign    []titled         // what those are about
	apart      map[message]bool // which messages were about others
}

// message is one of them, to know it again.
type message struct {
	from int64
	by   int
	text string
}

// cut finds the films that came of n. Each came in a turn in which the takes were
// made or worked with, by the same agent, as another film has nothing to do with
// them. A sample is not the film.
func (s *scene) cut(n *node, films []*node) cut {
	c := cut{takes: n, films: films, makers: map[int]bool{}, scripts: s.scripts(n), apart: map[message]bool{}}
	c.mine, c.used = s.whose(n)
	c.worked = slices.DeleteFunc(slices.Clone(c.used), func(u span) bool { return s.glanced(u.by, u.from) })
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
				if !t.has(at) || at < n.first-slack || !f.known(t.by) || s.ofOthers(c, f, t) {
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
	s.apiece(n, &c)
	return c
}

// ofOthers says that the command that made f then names what was recorded somewhere
// else, and that nothing went through these once they were recorded.
func (s *scene) ofOthers(c cut, f *node, t span) bool {
	n := c.takes
	if len(c.scripts) > 0 || slices.ContainsFunc(c.worked, func(u span) bool { return u.by == t.by && u.from > n.last && t.has(u.from) }) {
		return false
	}
	return slices.ContainsFunc(f.said, func(m mention) bool {
		return t.has(m.at) && slices.ContainsFunc(s.batches(), func(o *node) bool {
			_, used := s.whose(o)
			return o.dir && !n.holds(o) && slices.ContainsFunc(used, func(u span) bool { return u.from == m.at })
		})
	})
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
	if w.from <= c.over+slack || !w.asks || w.pleased || w.tidies && !c.told(w) || s.others(c, w) {
		return apart
	}
	makes, touched, idle := c.makers[w.by], c.touched(w), !s.busy(w)
	before := again.MatchString(w.text)    // it is about something that was there
	aside := !idle && w.replied && !w.echo // the agent did something else, going by what it said
	found := w.looked && w.replied         // what they asked for, and it was no film
	switch {
	case w.tidies, c.answers(w):
		return hinted
	case w.tells && !touched && !w.speaks && !w.sounds && !w.echo && !w.keeps:
		return apart
	case w.undone:
		return doubted
	case w.job:
	case s.remade(c, w):
		return wished // of several they spoke of, this one is still as it was
	case !touched && !before && c.other(w):
		return apart // they asked for another film, and got it
	case makes:
		// Where the agent did nothing at all and only nodded, nobody can tell. What it
		// said may tell that it was about the film, whatever words the user had for it.
		wish := w.speaks || w.sounds && !w.looked && !w.learns || w.alters || w.waits || w.keeps || w.later && cuts.MatchString(w.text)
		open := idle && (wish || w.back || w.echo || w.unread && !w.learns && !w.looked) || w.back && (w.speaks || w.sounds || w.echo)
		if touched || w.filmed || open || c.scripted(w) {
			if touched || w.speaks {
				return wished
			}
			return doubted
		}
	// In another conversation it has to be about something from before, or name the
	// film.
	case w.filmed && before, w.speaks && slices.ContainsFunc(c.of, func(f *node) bool { return strings.Contains(w.text, title(f)) }):
		return wished
	case !s.near(w.by):
	case w.echo && (idle || w.back), idle && (before && (!found || names(c.names, w.text)) || numeral.MatchString(w.text)), idle && w.back && (w.filmed || w.sounds), w.back && w.sounds && names(c.names, w.text):
		return doubted
	}
	if c.viewed(w) || makes && ((w.speaks || w.sounds) && !aside || w.echo && (before || w.unread)) || !makes && (w.filmed || c.titled(w)) && (touched || idle) {
		return hinted
	}
	return apart
}

// busy says that an agent did something then, other than to look around. What it
// had a helper or another program do, only its words tell.
func (s *scene) busy(w remark) bool {
	did := func(r span) bool { return r.by == w.by && !r.idle && w.has(r.from) }
	return w.did || slices.ContainsFunc(s.runs, did) || slices.ContainsFunc(s.edits, did)
}

// touched says that it had to do with the takes or the film then.
func (c cut) touched(w remark) bool {
	now := func(m mention) bool { return m.session == w.by && m.agent() && w.has(m.at) }
	return slices.ContainsFunc(c.of, func(f *node) bool { return slices.ContainsFunc(f.said, now) }) || slices.ContainsFunc(c.worked, func(u span) bool { return u.by == w.by && w.has(u.from) })
}

// told says that the agent named the film in its answer. Who asks what takes up room
// hears of all there is, but one film is no such list.
func (c cut) told(w remark) bool {
	return slices.ContainsFunc(c.of, func(f *node) bool { return f.handedIn(w.span) })
}

// viewed says that it did something with the film then, and not only by its name.
func (c cut) viewed(w remark) bool {
	return slices.ContainsFunc(c.of, func(f *node) bool {
		return slices.ContainsFunc(f.uses, func(u use) bool { return u.by == w.by && w.has(u.at) })
	})
}

// scripted says that it looked into what goes through the takes, or ran that.
func (c cut) scripted(w remark) bool {
	for k := range c.scripts {
		if slices.ContainsFunc(k.said, func(m mention) bool { return m.session == w.by && m.agent() && w.has(m.at) }) {
			return true
		}
	}
	return false
}

// answers says that the film was made anew when the user asked for that, or one
// that is called like it.
func (c cut) answers(w remark) bool {
	return slices.ContainsFunc(c.films, func(f *node) bool {
		return w.has(f.done()) && slices.ContainsFunc(c.of, func(o *node) bool { return f == o || w.has(f.born) && strings.HasPrefix(title(f), title(o)) })
	})
}

// remade says that the user spoke of this film, or of several, and that one that was
// there was made anew. If it was this one, it answers them.
func (s *scene) remade(c cut, w remark) bool {
	return (names(c.names, w.text) || mixesUp.MatchString(stressed.ReplaceAllString(w.text, ""))) && slices.ContainsFunc(c.films, func(f *node) bool {
		return f.born < w.from && w.has(f.done())
	})
}

// other says that another film was made then, and for the first time, or that others
// were recorded.
func (c cut) other(w remark) bool {
	return slices.ContainsFunc(c.films, func(f *node) bool { return w.has(f.born) }) || slices.ContainsFunc(c.others, func(o *node) bool { return o.dir && w.has(o.first) })
}

// near says that a conversation was opened in the project, or above it.
func (s *scene) near(by int) bool {
	home := s.homes[by]
	return home != "" && (strings.HasPrefix(home, s.low) || strings.HasPrefix(s.low, home))
}

// spoken says that the takes themselves were spoken of after the film was made,
// and that nothing came of it. Why, nobody knows, but somebody may want them.
func (s *scene) spoken(c cut) bool {
	return slices.ContainsFunc(s.words, func(w remark) bool {
		makes := c.makers[w.by]
		meant := w.keeps || raws.MatchString(w.text) || again.MatchString(w.text)
		switch {
		case !w.asks || w.job || w.pleased || w.from <= c.over+slack || !s.near(w.by) || s.others(c, w):
			return false
		case w.tidies && !(w.kept && raws.MatchString(w.text)): // who makes room gets to hear of all that is there
			return false
		case slices.ContainsFunc(c.films, func(f *node) bool { return w.has(f.done()) }): // a film came of it
			return false
		}
		// "录像太大就别传了，但是本地的得留好" says it in two halves.
		return w.kept && (makes || meant || w.unread) || w.vows && !w.tells && !s.busy(w) || w.raw && (w.past || makes && w.replied && !s.busy(w)) || w.keeps && (raws.MatchString(w.text) || taken.MatchString(w.text))
	})
}

// unclear says that something was said in the project that nobody here can tell the
// meaning of. An agent answered in another language, since there were takes. Or the
// user told it something once the film was there, and it did nothing, and said no
// more than that it is fine: what for, only the two of them know.
func (s *scene) unclear(n *node, c cut) bool {
	return slices.ContainsFunc(s.words, func(w remark) bool {
		return s.near(w.by) && (w.strange && w.to >= n.first-slack || w.nodded && w.from > c.over+slack && !s.busy(w) && !s.others(c, w))
	})
}

// titled says that somebody named the film without a word for films. A title of
// a few letters may mean anything. 盘点演示 is also "盘点那个演示".
func (c cut) titled(w remark) bool {
	return slices.ContainsFunc(c.of, func(f *node) bool {
		name := title(f)
		all, about := wordsIn(name)
		return (len(name) >= 5 || utf8.RuneCountInString(name) >= 2 && name[0] >= 0x80) && strings.Contains(w.text, name) ||
			len(all) > 1 && len(about) > 0 && !slices.ContainsFunc(all, func(s string) bool { return !strings.Contains(w.text, s) })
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
