package leftover

import (
	"cmp"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// A film is put together from takes and frames. Once it is done, was handed over
// and is still there, those that lie in a temporary folder have served. Other
// than what the model finds, they cannot be had again without the same work, so
// they carry a sign of their own.
//
// Whether they are ticked for the user goes by days on which the user spoke with
// an agent about the project and nobody used them. A week away from it counts for
// nothing.
const settled = 3

// calm is how long nobody has used the takes of a film.
type calm struct {
	since int64 // when they were used last, or the user last asked for more of the film
	days  int   // on which the user worked on the project after that
}

// shed is the outermost temporary folder n is in, or is. In Chinese the word for
// it has to be most of the name: "how caches work" is no such folder.
func (n *node) shed() (out *node) {
	for d := n; d != nil && d.parent != nil; d = d.parent {
		if d.dir && wordsOf(d.name)[passing] && (d.name[0] < 0x80 || utf8.RuneCountInString(d.name) <= 5) {
			out = d
		}
	}
	return out
}

// mixed says that a temporary folder holds more than takes: a folder of them with
// something loose next to it, or what was made last and may have been asked for.
func (n *node) mixed() bool {
	folder, loose := false, false
	for _, k := range n.kids {
		folder = folder || k.dir && k.bytes >= 1e6
		loose = loose || !k.dir && k.bytes >= 1<<16
	}
	return folder && loose || n.lately
}

// films are those an agent made, and told of.
func (s *scene) films() (out []*node) {
	s.top.each(func(n *node) {
		if !n.dir && n.bytes >= 1e6 && kindOf(n.name) == media && n.alien == 0 && n.shed() == nil && n.talked(false) {
			out = append(out, n)
		}
	})
	return out
}

// parts lists the folders that hold such takes, and nothing that is in out.
func (s *scene) parts(now int64, out []Leaf, used map[*node]bool, skip func(string) bool) []Leaf {
	films := s.films()
	if len(films) == 0 {
		return out
	}
	var down func(n *node)
	down = func(n *node) {
		if n.bytes < least {
			return
		}
		path := filepath.Join(s.root, n.path())
		c, served := calm{}, false
		if shed := n.shed(); shed != nil && !(shed == n && n.mixed()) && !used[n] {
			c, served = s.served(n, films, now)
		}
		if served && (skip == nil || !skip(path)) {
			// Pictures the model found already, by itself or with what they are in.
			if !slices.ContainsFunc(out, func(l Leaf) bool { return l.Path == path || strings.HasPrefix(path, l.Path+`\`) }) {
				// It goes as a whole, with what was found inside.
				out = slices.DeleteFunc(out, func(l Leaf) bool { return strings.HasPrefix(l.Path, path+`\`) })
				out = append(out, Leaf{Path: path, Bytes: n.bytes, Files: n.files, Dir: true, Score: likely, Signs: []string{"made", "film", "redo"}, Born: time.Unix(n.first, 0),
					Since: time.Unix(c.since, 0), Days: c.days, Tick: c.days >= settled})
			}
			return
		}
		for _, k := range n.kids {
			if k.dir {
				down(k)
			}
		}
	}
	down(s.top)
	slices.SortFunc(out, func(a, b Leaf) int { return cmp.Or(cmp.Compare(b.Bytes, a.Bytes), cmp.Compare(a.Path, b.Path)) })
	return out
}

// served says that n holds takes, that a film came of them, and that nothing
// but the scripts next to it knows of n. It also says for how long.
func (s *scene) served(n *node, films []*node, now int64) (calm, bool) {
	x := s.facts(n)
	switch {
	case !n.dir, n.odd, n.repo, n.keys > 0, s.byHand(n), n.stays(false), x[fMedia]+x[fPicture] < 0.8, x[fMade] < 0.98:
		return calm{}, false
	case s.named(n): // the user knows of it
		return calm{}, false
	case n.away > 0, n.cited > 0:
		return calm{}, false
	case now-max(n.write, n.last) < rest, now-n.lastSaid() < pause:
		return calm{}, false
	case n.visitors(): // somebody else put something there
		return calm{}, false
	case n.ages+n.by[fetch]+n.by[unpack] > 0, n.by[copying]*4 > n.bytes: // it came from elsewhere
		return calm{}, false
	}
	// The film came in a turn in which they were made or worked with, by the same
	// agent, as another film has nothing to do with them. A sample is not the film.
	c := cut{films: films, makers: map[int]bool{}, scripts: s.scripts(n)}
	c.mine, c.used = s.whose(n)
	var made, last int64
	for _, t := range s.turns {
		if !c.mine[t.by] || !(n.last >= t.from-slack && n.first <= t.to+slack) && !slices.ContainsFunc(c.used, func(u span) bool { return u.by == t.by && t.has(u.from) }) {
			continue
		}
		if s.waits(t.by, t.from, t.to) {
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
					made += f.bytes
				}
				c.makers[t.by] = true
				if c.from == 0 {
					c.from = t.from
				}
				last, c.over = max(last, at), max(c.over, t.to)
			}
		}
	}
	if made*20 < n.bytes || s.wanted(n, c) {
		return calm{}, false
	}
	// What was recorded later is for the next one.
	late := false
	n.each(func(k *node) {
		late = late || !k.dir && k.bytes >= 1e6 && k.born > last+slack // and not a small picture to look something up
	})
	if late {
		return calm{}, false
	}
	// So is what somebody did with them, unless a film came of that too. They are
	// out of the list then, until nobody has used them for as long as it takes.
	strong, soft, again := max(n.write, n.last, last), s.through(n), false
	for _, f := range c.of {
		soft = max(soft, f.done())
	}
	for _, u := range n.taken() {
		switch {
		case s.tidy(u.by, u.at) && !s.made(u.by, u.at): // who makes room looks at everything
		case !u.sure:
			soft = max(soft, u.at)
		default:
			strong = max(strong, u.at)
			again = again || u.at > c.over+slack && !slices.ContainsFunc(films, func(f *node) bool { return f.done() >= u.at-slack })
		}
	}
	wish, doubt, hint := s.more(c)
	strong = max(strong, wish)
	switch {
	case now-strong < rest, now-doubt < pause: // the agent may still be at it
		return calm{}, false
	case (again || wish+doubt > 0) && s.days(n, c, strong, now) < settled:
		return calm{}, false
	}
	since := max(strong, soft, hint, doubt)
	return calm{since, s.days(n, c, since, now)}, true
}

// through is when an agent of the project last ran a script that names n, or
// what is in it, or that goes through a folder it is in, or wrote in one. It may
// have been started by another one. It need not have used n.
func (s *scene) through(n *node) (at int64) {
	for k := range s.scripts(n) {
		for _, m := range k.said {
			if m.at > at && s.homes[m.session] != "" && !s.tidy(m.session, m.at) && (m.voice == wrote || m.voice == command &&
				slices.ContainsFunc(s.runs, func(r span) bool { return r.by == m.session && r.from == m.at && !r.idle })) {
				at = m.at
			}
		}
	}
	return at
}

func (s *scene) scripts(n *node) map[*node]bool {
	scripts := map[*node]bool{}
	for range 2 {
		for _, t := range s.ties {
			if t.to == n || n.holds(t.to) || scripts[t.to] {
				scripts[t.from] = true
			}
		}
		for _, t := range s.roams {
			if t.to == n || t.to.parent != nil && t.to.holds(n) {
				scripts[t.from] = true
			}
		}
	}
	return scripts
}

// heard says that something of that kind was said when an agent handed over.
func (s *scene) heard(g span, is func(w remark) bool) bool {
	return slices.ContainsFunc(s.words, func(w remark) bool { return w.by == g.by && w.has(g.to) && is(w) })
}

// tidy says that the user wanted room on the disk at the time.
func (s *scene) tidy(by int, at int64) bool {
	return slices.ContainsFunc(s.words, func(w remark) bool { return w.tidies && w.by == by && w.has(at) })
}

// made says that a command made a film then, or copied something.
func (s *scene) made(by int, at int64) bool {
	return slices.ContainsFunc(s.runs, func(r span) bool { return r.by == by && r.from == at && (r.works[render] || r.works[copying]) })
}

// days counts those after since on which the user said something to an agent that
// made the film, or to any that works where n is: a new conversation is often
// opened for the same project. The day it was used on does not count.
func (s *scene) days(n *node, c cut, since, now int64) int {
	date := func(at int64) string { return time.Unix(at, 0).Format(time.DateOnly) }
	path, seen := s.low+strings.ToLower(filepath.ToSlash(n.path()))+"/", map[string]bool{}
	for _, w := range s.words {
		if !w.there || w.from > now || date(w.from) <= date(since) {
			continue
		}
		home := s.homes[w.by]
		if c.makers[w.by] || strings.HasPrefix(home, s.low) && (strings.HasPrefix(path, home) || strings.HasPrefix(home, path)) {
			seen[date(w.from)] = true
		}
	}
	return len(seen)
}

// named says that the user spoke of n, other than to make room.
func (s *scene) named(n *node) bool {
	is := func(d *node, all bool) bool {
		return slices.ContainsFunc(d.said, func(m mention) bool {
			return m.voice == shared && m.user && (m.exact || !all) && !s.tidy(m.session, m.at)
		})
	}
	found := false
	n.each(func(k *node) { found = found || is(k, false) })
	for d := n.parent; d != nil && d.parent != nil; d = d.parent {
		found = found || is(d, true)
	}
	return found
}

// known says that an agent spoke of n, or of the folder it is in.
func (n *node) known(by int) bool {
	for d := n; d != nil && d.parent != nil; d = d.parent {
		if slices.ContainsFunc(d.said, func(m mention) bool { return m.session == by && m.voice <= final }) {
			return true
		}
	}
	return false
}

// cut is how a film came of some takes.
type cut struct {
	films      []*node // all there are
	of         []*node // those that came of them
	mine       map[int]bool
	makers     map[int]bool // the sessions that made the film, of those that worked with the takes
	used       []span
	scripts    map[*node]bool // that go through them
	from, over int64          // the turns it was made in
}

// waits says that by what was said in these turns the film is not the last word.
func (s *scene) waits(by int, from, to int64) bool {
	return slices.ContainsFunc(s.words, func(w remark) bool { return w.waits && w.by == by && w.from <= to+slack && w.to >= from-slack })
}

// wanted says that somebody may still want the takes in n, however long ago that
// was.
func (s *scene) wanted(n *node, c cut) bool {
	if s.spares {
		return true
	}
	// They were handed over themselves, then or later. "All six are in temp/takes,
	// ready to be cut tomorrow" is for the agent itself, and one that explains the
	// project, or what takes up room, hands over nothing.
	if slices.ContainsFunc(n.handed(), func(g span) bool {
		return g.to >= n.first-slack && (c.makers[g.by] || s.heard(g, func(w remark) bool { return w.asks && w.speaks })) && !s.heard(g, func(w remark) bool { return w.tidies || w.waits && g.to < c.from })
	}) {
		return true
	}
	for d := n; d != nil && d.parent != nil; d = d.parent {
		// Something goes through all of the folder above, or the user named that.
		if d.aimed || slices.ContainsFunc(d.said, func(m mention) bool {
			return (m.voice == user && m.plain || m.voice == shared && m.user) && c.mine[m.session] && !s.tidy(m.session, m.at)
		}) {
			return true
		}
	}
	return slices.ContainsFunc(s.words, func(w remark) bool {
		return (w.waits || w.keeps) && s.asks(c, w) || w.live && c.mine[w.by] && (w.from <= c.over+slack || w.speaks)
	})
}

// asks says that w was said of the film once it was there, and is neither praise
// nor about other work. Where the agent did nothing at all, nobody can tell, unless
// it was a question that has its answer. In another conversation it has to name the film, or be
// about something from before.
func (s *scene) asks(c cut, w remark) bool {
	if w.from <= c.over+slack || !w.asks || w.job || w.tidies || w.pleased || c.answers(w) {
		return false
	}
	if c.makers[w.by] {
		return w.filmed || !s.busy(w) && (w.speaks || w.alters || w.back || !w.learns && !w.looked) || c.touched(w) || c.scripted(w)
	}
	return w.filmed && again.MatchString(w.again) || w.speaks && slices.ContainsFunc(c.of, func(f *node) bool { return strings.Contains(w.again, title(f)) })
}

// more says when the user last asked for more of the film, and when they last
// said something of which nobody can tell, and the agent only answered: it may
// still have it to do. A hint is not about the film as far as anybody can tell,
// but may be.
func (s *scene) more(c cut) (wish, doubt, hint int64) {
	for _, w := range s.words {
		switch makes := c.makers[w.by]; {
		case !s.asks(c, w):
			if w.from <= c.over+slack || !w.asks || w.tidies || w.pleased {
				continue
			}
			if c.answers(w) || makes && (w.speaks || w.sounds) || !makes && (w.filmed || c.titled(w)) && !s.busy(w) {
				hint = max(hint, w.to)
			}
		case makes && !w.speaks && !c.touched(w):
			doubt = max(doubt, w.to)
		default:
			wish = max(wish, w.to)
		}
	}
	return wish, doubt, hint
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
		return (len(name) >= 5 || utf8.RuneCountInString(name) >= 2 && name[0] >= 0x80) && strings.Contains(w.again, name)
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

// byHand says that somebody wrote something in there, other than a list of what
// is to be put together.
func (s *scene) byHand(n *node) bool {
	found := n.scripted()
	n.each(func(k *node) { found = found || !k.dir && k.own > 0 && !s.lists(k) })
	return found
}

func (s *scene) lists(n *node) bool {
	if !strings.EqualFold(filepath.Ext(n.name), ".txt") || n.bytes > 1<<16 {
		return false
	}
	b, err := os.ReadFile(filepath.Join(s.root, n.path()))
	if err != nil {
		return false
	}
	some := false
	for line := range strings.Lines(string(b)) {
		switch word, _, _ := strings.Cut(strings.TrimSpace(line), " "); word {
		case "":
		case "file", "duration", "ffconcat", "inpoint", "outpoint":
			some = true
		default:
			return false
		}
	}
	return some
}

func (t span) has(at int64) bool { return at >= t.from-slack && at <= t.to+slack }

// done is when a film was made last.
func (n *node) done() int64 { return max(n.born, n.write) }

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

// handed lists when an agent gave n to the user, a film in it, or a folder it is
// in.
func (n *node) handed() (out []span) {
	n.each(func(k *node) { out = append(out, k.gifts...) })
	for d := n.parent; d != nil && d.parent != nil; d = d.parent {
		out = append(out, d.gifts...)
	}
	return out
}

// visitors says that a file in n is not from the agent. One that arrived between
// two of its commands counts as its own if it is one of a series, 32-02.mp4
// among 32-01.mp4 and 32-03.mp4, and came between those.
func (n *node) visitors() bool {
	if n.alien == 0 {
		return false
	}
	series := map[string][]int64{}
	key := func(k *node) string { return k.parent.path() + "\x00" + shape(k.name) }
	n.each(func(k *node) {
		if !k.dir && k.alien == 0 && k.made > 0 {
			series[key(k)] = append(series[key(k)], k.born)
		}
	})
	found := false
	n.each(func(k *node) {
		if found || k.dir || k.alien == 0 {
			return
		}
		near := func(from, to int64) bool {
			return slices.ContainsFunc(series[key(k)], func(at int64) bool { return at >= from && at <= to })
		}
		found = k.made > 0 || k.ages > 0 || !near(0, 1<<62) || k.bytes >= 1e6 && !(near(k.born-pause, k.born) && near(k.born, k.born+pause))
	})
	return found
}

// shape is a name without its numbers, or nothing if it has none.
func shape(name string) string {
	out := strings.Map(func(r rune) rune {
		if unicode.IsDigit(r) {
			return '0'
		}
		return r
	}, strings.ToLower(name))
	if !strings.Contains(out, "0") {
		return "\x00" + name
	}
	return out
}
