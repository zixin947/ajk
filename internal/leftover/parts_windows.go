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

// shed is the outermost temporary folder n is in, or is. In Chinese the word for
// it has to be most of the name: "how caches work" is no such folder.
func (n *node) shed() (out *node) {
	for d := range n.up() {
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
				signs := []string{"film", "redo"}
				switch {
				case c.undone:
					signs[0] = "undone"
				case now-c.since >= untouched: // which says more than the days of work
					signs = append(signs, "untouched")
				}
				out = append(out, Leaf{Path: path, Bytes: n.bytes, Files: n.files, Dir: true, Score: likely, Signs: signs, Born: time.Unix(n.first, 0),
					Since: time.Unix(c.since, 0), Days: c.days, Tick: c.enough})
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

// served says that n holds takes nobody needs any more, and for how long.
func (s *scene) served(n *node, films []*node, now int64) (calm, bool) {
	if !s.takes(n, now) {
		return calm{}, false
	}
	c := s.cut(n, films)
	if s.wanted(n, c) {
		return calm{}, false
	}
	u := s.usage(n, c, films, now)
	if c.bytes*20 < n.bytes || s.waiting(n, c) {
		// Nothing came of them yet, or not all that was to come. Once they were left
		// alone for a week the user may look at them, and decide.
		return calm{since: u.last, undone: true}, now-u.last >= untouched
	}
	if u.sure > now-rest || u.busy { // the agent may still be at it
		return calm{}, false
	}
	// Used, or wished for, they are out of the list until they were left alone again.
	if _, enough := s.rested(n, c, u.sure, now); u.again && !enough {
		return calm{}, false
	}
	out := calm{since: u.last}
	out.days, out.enough = s.rested(n, c, out.since, now)
	return out, true
}

// usage is when somebody last had to do with the takes of a film.
type usage struct {
	sure  int64 // when they were used, or the user asked for more of the film
	last  int64 // the same, or when that may have been
	again bool  // they were, after the film was done, and none came of it
	busy  bool  // the user said something just now that may be about them
}

func (s *scene) usage(n *node, c cut, films []*node, now int64) usage {
	out := usage{sure: max(n.write, n.last, c.last), last: s.through(n)}
	for _, f := range c.of {
		out.last = max(out.last, f.done())
	}
	for _, u := range n.taken() {
		switch {
		case s.tidy(u.by, u.at) && !s.made(u.by, u.at): // who makes room looks at everything
		case !u.sure:
			out.last = max(out.last, u.at)
		default:
			out.sure = max(out.sure, u.at)
			out.again = out.again || u.at > c.over+slack && !slices.ContainsFunc(films, func(f *node) bool { return f.done() >= u.at-slack })
		}
	}
	for _, w := range s.words {
		switch s.bears(c, w) {
		case wished:
			out.sure, out.again = max(out.sure, w.to), true
		case doubted:
			out.last, out.again, out.busy = max(out.last, w.to), true, out.busy || now-w.to < pause
		case hinted:
			out.last = max(out.last, w.to)
		}
	}
	out.last = max(out.last, out.sure)
	return out
}

// takes says that a folder holds what an agent recorded, that it is not at work
// there, and that nothing but the scripts next to it knows of it.
func (s *scene) takes(n *node, now int64) bool {
	x := s.facts(n)
	switch {
	case n.odd, n.repo, n.keys > 0, s.byHand(n), n.stays(false), x[fMedia]+x[fPicture] < 0.8, x[fMade] < 0.98:
		return false
	case s.named(n): // the user knows of it
		return false
	case n.away > 0, n.cited > 0:
		return false
	case now-n.lastSaid() < pause:
		return false
	case n.visitors(): // somebody else put something there
		return false
	case n.ages+n.by[fetch]+n.by[unpack] > 0, n.by[copying]*4 > n.bytes: // it came from elsewhere
		return false
	}
	return true
}

// heard says that something of that kind was said when an agent handed over.
func (s *scene) heard(g span, is func(w remark) bool) bool {
	return slices.ContainsFunc(s.words, func(w remark) bool { return w.by == g.by && w.has(g.to) && is(w) })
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
	for d := range n.above() {
		found = found || is(d, true)
	}
	return found
}

// known says that an agent spoke of n, or of the folder it is in.
func (n *node) known(by int) bool {
	for d := range n.up() {
		if slices.ContainsFunc(d.said, func(m mention) bool { return m.session == by && m.voice <= final }) {
			return true
		}
	}
	return false
}

// wanted says that somebody wants the takes in n themselves, however long ago that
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
	for d := range n.up() {
		// Something goes through all of the folder above, or the user named that.
		if d.aimed || slices.ContainsFunc(d.said, func(m mention) bool {
			return (m.voice == user && m.plain || m.voice == shared && m.user) && c.mine[m.session] && !s.tidy(m.session, m.at)
		}) {
			return true
		}
	}
	return slices.ContainsFunc(s.words, func(w remark) bool {
		return w.keeps && s.bears(c, w) >= doubted || w.live && c.mine[w.by] && (w.from <= c.over+slack || w.speaks)
	})
}

// waiting says that another film was to come: the user put it off, or more was
// recorded. A small picture to look something up is no take.
func (s *scene) waiting(n *node, c cut) bool {
	late := false
	n.each(func(k *node) { late = late || !k.dir && k.bytes >= 1e6 && k.born > c.last+slack })
	return late || slices.ContainsFunc(s.words, func(w remark) bool { return w.waits && s.bears(c, w) >= doubted })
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

// handed lists when an agent gave n to the user, a film in it, or a folder it is
// in.
func (n *node) handed() (out []span) {
	n.each(func(k *node) { out = append(out, k.gifts...) })
	for d := range n.above() {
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
		if !k.dir && k.made > 0 {
			series[key(k)] = append(series[key(k)], k.born)
		}
	})
	found := false
	n.each(func(k *node) {
		if k.dir || k.alien == 0 {
			return
		}
		near := func(from, to int64) bool {
			return slices.ContainsFunc(series[key(k)], func(at int64) bool { return at >= from && at <= to })
		}
		fits := near(k.born-pause, k.born) && near(k.born, k.born+pause) || k.bytes < 1e6 && near(0, 1<<62)
		found = found || k.made > 0 || k.ages > 0 || !fits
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
