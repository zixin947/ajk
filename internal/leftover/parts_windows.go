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
// they carry a sign of their own, and nobody ticks them by ticking all.
const partsSettled = 7 * day // nobody changes the film by then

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
		if shed := n.shed(); shed != nil && !(shed == n && n.mixed()) && !used[n] && s.served(n, films, now) && (skip == nil || !skip(path)) {
			// Pictures the model found already, by itself or with what they are in.
			if !slices.ContainsFunc(out, func(l Leaf) bool { return l.Path == path || strings.HasPrefix(path, l.Path+`\`) }) {
				// It goes as a whole, with what was found inside.
				out = slices.DeleteFunc(out, func(l Leaf) bool { return strings.HasPrefix(l.Path, path+`\`) })
				out = append(out, Leaf{path, n.bytes, n.files, true, likely, []string{"made", "film", "redo"}, time.Unix(n.first, 0)})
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
// but the scripts next to it knows of n.
func (s *scene) served(n *node, films []*node, now int64) bool {
	x := s.facts(n)
	switch {
	case !n.dir, n.odd, n.repo, s.byHand(n), n.stays(false), x[fMedia]+x[fPicture] < 0.8, x[fMade] < 0.98:
		return false
	case n.talked(true): // the user knows of it
		return false
	case n.away > 0, n.cited > 0:
		return false
	case now-n.lastSaid() < rest, now-max(n.write, n.last) < partsSettled:
		return false
	case n.visitors(): // somebody else put something there
		return false
	case n.ages+n.by[fetch]+n.by[unpack] > 0, n.by[copying]*4 > n.bytes: // it came from elsewhere
		return false
	}
	// The film came in a turn in which they were made or worked with, by the same
	// agent, as another film has nothing to do with them. A sample is not the film.
	c := cut{films: films, makers: map[int]bool{}}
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
			for _, at := range []int64{f.born, f.write} {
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
		return false
	}
	// What was recorded later is for the next one, and so is what an agent did
	// with them, unless one came of that too. Who makes room looks at everything.
	late := false
	n.each(func(k *node) {
		late = late || !k.dir && k.bytes >= 1e6 && k.born > last+slack // and not a small picture to look something up
	})
	return !late && !slices.ContainsFunc(c.used, func(u span) bool {
		return u.from > c.over+slack && !slices.ContainsFunc(films, func(f *node) bool { return f.done() >= u.from-slack }) &&
			!slices.ContainsFunc(s.words, func(w remark) bool { return w.tidies && w.by == u.by && w.has(u.from) })
	})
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
	from, over int64 // the turns it was made in
}

// waits says that by what was said in these turns the film is not the last word.
func (s *scene) waits(by int, from, to int64) bool {
	return slices.ContainsFunc(s.words, func(w remark) bool { return w.waits && w.by == by && w.from <= to+slack && w.to >= from-slack })
}

// wanted says that somebody may still want the takes in n.
func (s *scene) wanted(n *node, c cut) bool {
	if s.spares {
		return true
	}
	// They were handed over themselves, then or later. "All six are in temp/takes,
	// ready to be cut tomorrow" is for the agent itself.
	if slices.ContainsFunc(n.handed(), func(at int64) bool {
		return at >= n.first-slack && !(at < c.from && slices.ContainsFunc(s.words, func(w remark) bool { return w.waits && w.has(at) }))
	}) {
		return true
	}
	for d := n; d != nil && d.parent != nil; d = d.parent {
		// Something goes through all of the folder above, or the user named that.
		if d.aimed || slices.ContainsFunc(d.said, func(m mention) bool { return (m.voice == user || m.voice == shared && m.user) && c.mine[m.session] }) {
			return true
		}
	}
	// Whatever the user said since to those who made the film was that it is good,
	// or a film came of it, or it was about other work: an agent that is asked for
	// more, and only answers, still has it to do.
	for _, w := range s.words {
		if c.mine[w.by] && w.live {
			return true
		}
		if w.from <= c.over+slack || !w.asks || w.job || w.tidies || w.pleased || c.answers(w) {
			continue
		}
		if c.makers[w.by] {
			if w.speaks || !s.busy(w) || c.touched(w) {
				return true
			}
		} else if w.again != "" && (again.MatchString(w.again) || slices.ContainsFunc(c.of, func(f *node) bool { return strings.Contains(w.again, title(f)) })) {
			return true
		}
	}
	return false
}

// busy says that an agent ran something then.
func (s *scene) busy(w remark) bool {
	return slices.ContainsFunc(s.runs, func(r span) bool { return r.by == w.by && w.has(r.from) })
}

// touched says that it had to do with the takes or the film then.
func (c cut) touched(w remark) bool {
	now := func(m mention) bool { return m.session == w.by && m.voice != user && w.has(m.at) }
	return slices.ContainsFunc(c.of, func(f *node) bool { return slices.ContainsFunc(f.said, now) }) || slices.ContainsFunc(c.used, func(u span) bool { return u.by == w.by && w.has(u.from) })
}

// answers says that the film was made anew when the user asked for that, or one
// that is called like it.
func (c cut) answers(w remark) bool {
	return slices.ContainsFunc(c.films, func(f *node) bool {
		return w.has(f.done()) && slices.ContainsFunc(c.of, func(o *node) bool { return strings.HasPrefix(title(f), title(o)) })
	})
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
	if len(mine) == 0 {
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
func (n *node) handed() (out []int64) {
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
