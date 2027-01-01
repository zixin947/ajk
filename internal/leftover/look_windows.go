package leftover

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf8"
)

// view is all that is known before anything is judged.
type view struct {
	scenes  []*scene
	agents  []string
	deaf    []unheard
	foreign []stranger
}

// stranger is a session of an agent whose format nobody here knows, or whose end
// is missing.
type stranger struct{ agent, home string }

// unheard is a session that could not be read to the end.
type unheard struct {
	path string
	home string  // the folder it was opened in, spelled as in low. "/" if nobody knows
	of   []*tree // what the part that was read names something of
}

var (
	coded  = compile(`(?:%[0-9A-Fa-f]{2})+`)
	escape = compile(`\\u[0-9A-Fa-f]{4}`)
)

// plain undoes the coding of links, where a blank is %20, and that of data,
// where a Chinese letter is \u5de5.
func plain(s string) string {
	if strings.Contains(s, `\u`) {
		s = escape.ReplaceAllStringFunc(s, func(c string) string {
			n, _ := strconv.ParseUint(c[2:], 16, 16)
			return string(rune(n))
		})
	}
	if !strings.Contains(s, "%") {
		return s
	}
	return coded.ReplaceAllStringFunc(s, func(c string) string {
		if p, err := url.PathUnescape(c); err == nil && utf8.ValidString(p) {
			return p
		}
		return c
	})
}

// report says that a file is written for people, and not a log of some step.
func report(n *node) bool {
	switch name := strings.ToLower(n.name); filepath.Ext(name) {
	case ".md", ".html", ".htm", ".txt", ".rst", ".tex":
	case "":
		if !strings.HasPrefix(name, "readme") {
			return false
		}
	default:
		return false
	}
	return !n.within(passing)
}

// within says that a folder n is in has such a name.
func (n *node) within(w word) bool {
	for d := range n.above() {
		if wordsOf(d.name)[w] {
			return true
		}
	}
	return false
}

// listing says that a file is data somebody made here: a cut of a film, or a
// table of what was handed over. It may name what it needs. So may a file of a
// kind nobody knows, if it holds a text.
func listing(n *node) bool {
	switch kindOf(n.name) {
	case data:
		return !mute(n.name) && n.ages == 0 && !n.within(passing) && !library(n)
	case other:
		return !n.within(passing)
	}
	return false
}

// asks says that what a file names is needed by it.
func asks(n *node) bool {
	return (kindOf(n.name) == source || setting(n.name) || listing(n)) && !leavesOut(n.name)
}

// leavesOut says that a file lists what others are to pass over, or which
// commands an agent may run.
func leavesOut(name string) bool {
	name = strings.ToLower(name)
	return strings.HasPrefix(name, ".") && strings.HasSuffix(name, "ignore") || name == "settings.local.json"
}

// runs says that a file is something to start: naming it is using it.
func runs(n *node) bool {
	switch strings.ToLower(filepath.Ext(n.name)) {
	case ".exe", ".cmd", ".bat", ".ps1", ".py", ".sh", ".js", ".mjs", ".com", ".jar":
		return !n.dir
	}
	return false
}

// byHand says that a file is of a kind people and agents write themselves.
func byHand(n *node) bool {
	return kindOf(n.name) == source || strings.EqualFold(filepath.Ext(n.name), ".md")
}

// library says that a file came with a package. To look at it is not to have
// written it.
func library(n *node) bool {
	for d := n.parent; d != nil; d = d.parent {
		if low := strings.ToLower(d.name); low == "site-packages" || low == "node_modules" {
			return true
		}
	}
	return false
}

// ending lists the files below n whose names end like that.
func (n *node) ending(tail string) (out []*node) {
	n.each(func(k *node) {
		if !k.dir && len(k.name) >= len(tail) && strings.EqualFold(k.name[len(k.name)-len(tail):], tail) && len(out) < 1000 {
			out = append(out, k)
		}
	})
	return out
}

// pack is the largest folder a file is in that arrived in one piece and holds
// too much to be somebody's own.
func (n *node) pack() (out *node) {
	for d := range n.above() {
		if d.files >= 300 && d.whole() {
			out = d
		}
	}
	return out
}

const (
	noteSize = 256 << 10 // a longer text is data
	pageSize = 2 << 20   // unless it is written for people, and holds its pictures
	noteRoom = 48 << 20  // for the texts of one root, and as much again for its data, its packages and its libraries
)

// shelf sorts the texts of a project: its own, its data, what came as a
// package, and libraries. None may crowd out another.
func shelf(n *node) int {
	switch {
	case library(n):
		return 3
	case n.pack() != nil:
		return 2
	case kindOf(n.name) == source || setting(n.name) || report(n):
		return 0
	}
	return 1
}

func look(ctx context.Context, roots []string, sessions []Session) (*view, error) {
	w := &woods{trees: make([]*tree, len(roots))}
	links := make([][]string, len(roots))
	each(len(roots), func(i int) {
		root := roots[i]
		t := &tree{root: root, low: spelled(root), top: &node{name: filepath.Base(root), dir: true}}
		grow(ctx, root, t.top, new(int), &links[i])
		w.trees[i] = t
	})
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// Something that a link leads to is in use where the link is.
	for _, to := range slices.Concat(links...) {
		if n := w.at(to); n != nil && n.parent != nil {
			n.signed = true
			for d := n; d != nil; d = d.parent {
				d.pinned++
			}
		}
	}
	w.index()
	talks := make([]talk, len(sessions))
	each(len(sessions), func(i int) { talks[i] = listen(ctx, i, sessions[i], w) })
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	v := &view{}
	for _, t := range w.trees {
		v.scenes = append(v.scenes, &scene{tree: t, homes: map[int]string{}})
	}
	for i, t := range talks {
		v.agents = append(v.agents, sessions[i].Agent)
		// An agent works in the folder it was started in, and where it made
		// what it named. One that only looked around in another project says
		// little about it: not what was handed over there, nor what is in use.
		about := map[*tree]bool{}
		home := spelled(strings.TrimPrefix(cmp.Or(sessions[i].Folder, t.home), `\\?\`))
		if t.err == errForeign || t.err == nil && t.cut {
			v.foreign = append(v.foreign, stranger{sessions[i].Agent, home})
		} else if t.err != nil && !errors.Is(t.err, os.ErrNotExist) {
			if home == "/" {
				home = spelled(sessions[i].Near)
			}
			v.deaf = append(v.deaf, unheard{path: sessions[i].Path, home: home, of: t.trees(w)})
		}
		for _, s := range v.scenes {
			about[s.tree] = strings.HasPrefix(home, s.low)
		}
		for _, m := range t.names {
			if m.exact && m.voice != final && m.voice != user && m.voice < stay && m.n.parent != nil && m.n.born >= m.at-slack && m.n.born <= m.at+600 {
				about[w.tree(m.n)] = true
			}
		}
		for _, m := range t.names {
			// From elsewhere, only a program that was started here counts, and
			// what is said of a place by its full path or by the user. An agent
			// there means folders of its own.
			if !about[w.tree(m.n)] && !(m.voice == stay && m.plain) && !(m.exact && (m.voice == command && runs(m.n) || m.voice == user && m.plain)) {
				continue
			}
			m.argument = m.argument && !about[w.tree(m.n)]
			m.n.said = append(m.n.said, m.mention)
			if m.voice == wrote && m.exact && !m.n.dir {
				for d := m.n; d != nil; d = d.parent {
					d.own++
				}
			}
		}
		for _, m := range t.names {
			if m.voice == user && m.plain && m.exact && !about[w.tree(m.n)] {
				m.n.uses = append(m.n.uses, use{at: m.at, by: m.session}) // the user means to do something with it there
			}
		}
		for _, u := range t.uses {
			if here := about[w.tree(u.n)]; here || u.sure && u.did {
				u.sure = u.sure && here // from elsewhere, it may only have been looked into
				u.n.uses = append(u.n.uses, u.use)
			}
		}
		var scripts []order
		var failed []order
		for _, o := range t.orders {
			if o.output && o.run >= 0 && t.runs[o.run].failed {
				failed = append(failed, o)
			}
			if o.launch {
				scripts = append(scripts, o)
				continue // review evidence must never contribute to cleanup
			}
			o.n.obeys(o, t.runs)
		}
		for _, x := range t.shown {
			if about[w.tree(x.n)] {
				x.n.shown = append(x.n.shown, x.in)
			}
		}
		for _, x := range t.gifts {
			if about[w.tree(x.n)] {
				x.n.gifts = append(x.n.gifts, x.in)
			}
		}
		for _, s := range v.scenes {
			if about[s.tree] {
				for _, o := range failed {
					if s.top.holds(o.n) {
						if s.failedOutputs == nil {
							s.failedOutputs = make(map[*node][]span)
						}
						s.failedOutputs[o.n] = append(s.failedOutputs[o.n], t.runs[o.run])
					}
				}
				s.homes[i] = home
				if at := strings.Index(home, "/.claude/worktrees/"); at >= 0 {
					s.homes[i] = home[:at+1]
				}
				s.turns = append(s.turns, t.turns...)
				s.runs = append(s.runs, t.runs...)
				s.edits = append(s.edits, t.edits...)
				s.last = max(s.last, t.last)
				s.words = append(s.words, t.words...)
				for _, a := range t.touches {
					if s.top.holds(a.n) {
						if s.touches == nil {
							s.touches = make(map[*node][]activity)
						}
						s.touches[a.n] = append(s.touches[a.n], activity{t.runs[a.run], a.capture})
					}
				}
				for _, o := range scripts {
					if s.top.holds(o.n) {
						if s.launches == nil {
							s.launches = make(map[*node][]span)
						}
						s.launches[o.n] = append(s.launches[o.n], t.runs[o.run])
					}
				}
			}
		}
	}
	// A script an agent wrote with a command is named where it is written and run.
	for _, s := range v.scenes {
		s.top.each(func(n *node) {
			if n.dir || n.own > 0 || n.ages > 0 || !byHand(n) || library(n) || !slices.ContainsFunc(n.said, func(m mention) bool { return m.voice <= final }) {
				return
			}
			for d := n; d != nil; d = d.parent {
				d.own++
			}
		})
	}
	for _, s := range v.scenes {
		sorted(s.turns)
		sorted(s.runs)
		s.trace()
		s.lastly()
	}
	for _, s := range v.scenes {
		s.read(ctx, w)
		s.strays()
	}
	v.retainLaunchers()
	return v, ctx.Err()
}

// spelled writes a folder as low has it.
func spelled(folder string) string {
	return strings.TrimRight(strings.ToLower(filepath.ToSlash(folder)), "/") + "/"
}

// each calls f for every number below n, several at a time. If one of them
// panics, so does each: only there somebody can deal with it.
func each(n int, f func(int)) {
	var wait sync.WaitGroup
	var next atomic.Int64
	broke := make(chan any, 1)
	stopped := make(chan struct{})
	var stop sync.Once
	for range min(n, max(2, runtime.NumCPU()-1), 12) {
		wait.Go(func() {
			defer func() {
				if p := recover(); p != nil {
					select {
					case broke <- p:
					default:
					}
					stop.Do(func() { close(stopped) })
				}
			}()
			for {
				select {
				case <-stopped:
					return
				default:
				}
				i := int(next.Add(1)) - 1
				if i >= n {
					return
				}
				f(i)
			}
		})
	}
	wait.Wait()
	select {
	case p := <-broke:
		panic(p)
	default:
	}
}

// Caught turns a panic into an error, for use with defer. A mistake in here that
// one file brings out must not end the whole program.
func Caught(err *error) {
	if p := recover(); p != nil {
		fmt.Fprintf(os.Stderr, "%v\n%s", p, debug.Stack())
		*err = fmt.Errorf("内部错误: %v", p)
	}
}

var errAway = errors.New("不在本机")

// open reads a file, unless that would fetch it from somewhere else.
func (s *scene) open(n *node) (*os.File, error) {
	if n.far {
		return nil, errAway
	}
	return os.Open(filepath.Join(s.root, n.path()))
}

// unread are the files that could not be read, and so may name anything. One
// that is gone names nothing, nor does what a program keeps for itself while it
// runs.
func unread(list []*node, errs []error) (out []*node) {
	for i, err := range errs {
		if err != nil && !errors.Is(err, os.ErrNotExist) && !list[i].browsed() && !list[i].isIn(".vs") {
			out = append(out, list[i])
		}
	}
	return out
}

// isIn says that a folder n is in has that name.
func (n *node) isIn(name string) bool {
	for d := n.parent; d != nil; d = d.parent {
		if strings.EqualFold(d.name, name) {
			return true
		}
	}
	return false
}

// read looks for names in the texts and scripts of the project itself. What
// they name may be needed by them.
func (s *scene) read(ctx context.Context, w *woods) {
	var notes []*node
	names := map[string]int{}
	s.top.each(func(n *node) {
		if !n.dir {
			names[strings.ToLower(n.name)]++
		}
		if n.dir || n.bytes == 0 || n.bytes > pageSize || n.bytes > noteSize && !report(n) && !manifest(n.name) {
			return
		}
		if asks(n) || kindOf(n.name) == text || report(n) || manifest(n.name) {
			notes = append(notes, n)
		}
	})
	// Those near the top say more about the whole.
	slices.SortFunc(notes, func(a, b *node) int {
		if c := cmp.Or(a.depth()-b.depth(), strings.Compare(a.name, b.name)); c != 0 {
			return c
		}
		return strings.Compare(a.path(), b.path())
	})
	var room [4]int64
	notes = slices.DeleteFunc(notes, func(n *node) bool {
		on := shelf(n)
		if room[on] += n.bytes; room[on] <= noteRoom {
			return false
		}
		n.late = true
		return true
	})
	type way struct {
		from *node
		ends string
	}
	var ways sync.Map // many scripts say the same
	endings := func(from *node, ends string) []*node {
		if list, ok := ways.Load(way{from, ends}); ok {
			return list.([]*node)
		}
		list := from.ending(ends)
		ways.Store(way{from, ends}, list)
		return list
	}
	type link struct {
		from, to    *node
		exact, lone bool
		partial     bool // prefix of a different, longer name
		open        bool // it goes on to something nobody can tell, or is all that is in there
	}
	found := make([][]link, len(notes))
	refs := make([]map[*node]string, len(notes))
	firm := make([][]*node, len(notes)) // what a note says must stay
	blind := make([]error, len(notes))
	s.scriptHints = make(map[*node]*scriptInfo, len(s.launches))
	modules := map[string][]*node{}
	for n := range s.launches {
		s.scriptHints[n] = &scriptInfo{}
	}
	// A launcher can call a local helper which was never a shell argument.
	// Inspect the already-budgeted source, without a second file read.
	for _, n := range notes {
		if n.own > 0 && kindOf(n.name) == source && n.shed() != nil && s.scriptHints[n] == nil {
			s.scriptHints[n] = &scriptInfo{}
		}
	}
	for n := range s.scriptHints {
		stem := strings.ToLower(strings.TrimSuffix(n.name, filepath.Ext(n.name)))
		modules[stem] = append(modules[stem], n)
	}
	each(len(notes), func(i int) {
		defer Caught(&blind[i])
		if ctx.Err() != nil {
			return
		}
		n := notes[i]
		f, err := s.open(n)
		if err != nil {
			blind[i] = err
			return
		}
		b, err := io.ReadAll(f)
		if f.Close(); err != nil {
			blind[i] = err
			return
		}
		var text string
		if strings.EqualFold(filepath.Ext(n.name), ".lnk") {
			text = shortcut(b)
		} else if text = readings(b); strings.IndexByte(text[:min(len(text), 4096)], 0) >= 0 {
			return
		}
		low := slashes(strings.ToLower(plain(text)), false)
		record := func(k *node, kind string) {
			if refs[i] == nil {
				refs[i] = map[*node]string{}
			}
			refs[i][k] = kind
		}
		if !library(n) {
			if n.pack() == nil {
				switch strings.ToLower(filepath.Ext(n.name)) {
				case ".py", ".pyw":
					pythonImports(n, s.top, low, record)
				case ".js", ".mjs", ".cjs", ".ts", ".tsx", ".jsx":
					jsImports(n, s.top, low, record)
				}
				if manifest(n.name) {
					deliveries(n, s.top, text, record)
				}
			}
			if info := s.scriptHints[n]; info != nil {
				info.read(low)
				info.exports = exports(low)
			}
			// An import need not include an extension or a path. A bare
			// module name can veto a review, never authorize cleanup.
			if len(modules) > 0 {
				for word := range strings.FieldsFuncSeq(low, moduleBreak) {
					for _, module := range modules[word] {
						if module != n {
							s.scriptHints[module].referenced.Store(true)
						}
					}
				}
			}
		}
		sure := map[*node]int{}
		var enteredDirs []*node
		// A link label and its target can have the same basename. Resolve
		// each occurrence separately, not by searching the entire document.
		local := kindOf(n.name) == source || setting(n.name) || Edited(n.name)
		resolved := map[*node]bool{}
		qualify := func(to *node, prefix string) {
			if to.dir || names[strings.ToLower(to.name)] < 2 || resolved[to] || refs[i][to] != "" && refs[i][to] != "ambiguous" {
				return
			}
			near := n.parent == to.parent
			if strings.HasSuffix(prefix, "/") || local && (near || slices.Contains(enteredDirs, to.parent)) && !strings.HasSuffix(prefix, ">") ||
				near && localTarget.MatchString(prefix[max(0, len(prefix)-100):]) {
				resolved[to] = true
				delete(refs[i], to)
			} else {
				record(to, "ambiguous")
			}
		}
		add := func(to *node, exact bool, rest string) {
			if exact && to.dir && rest != "" && goesOn(rest) {
				to, rest = w.into(to, rest)
			}
			partial := goesOn(rest) || to.dir && rest == "."
			if !to.dir && strings.HasPrefix(rest, ".") && (len(rest) == 1 || loose(rest[1])) {
				partial = false
			}
			if exact && !partial && !to.dir {
				qualify(to, low[:max(0, len(low)-len(rest)-len(strings.ToLower(to.name)))])
			}
			// Another project counts when the text gives the full path.
			if at, ok := sure[to]; !ok && (exact || s.top.holds(to)) || ok && exact && !found[i][at].exact {
				sure[to] = len(found[i])
				found[i] = append(found[i], link{from: n, to: to, exact: exact, partial: partial})
			} else if ok && exact && !partial {
				found[i][at].partial = false
			}
			// "temp/*.dll", or a setting that gives the folder.
			if exact && to.dir && (rest != "" && strings.IndexByte("*?{%", rest[0]) >= 0 || !goesOn(rest) && (setting(n.name) || carried(low, len(low)-len(rest)))) {
				found[i] = append(found[i], link{from: n, to: to, open: true})
			}
		}
		w.full(low, nil, add)
		if library(n) {
			return // it knows nothing else of the project
		}
		// What came as a package names its own parts.
		pack := n.pack()
		put := func(to *node, exact bool, rest string) {
			if pack == nil || pack.holds(to) {
				add(to, exact, rest)
			}
		}
		// A script is run from its own folder, from the project's, or from one
		// between them.
		dir := filepath.Dir(filepath.Join(s.root, n.path()))
		var starts []*node
		for d := n.parent; d != nil; d = d.parent {
			starts = append(starts, d)
		}
		code := kindOf(n.name) == source || setting(n.name) || kindOf(n.name) == other
		if code {
			low = steps(low, func(word string) bool { return w.heads[word] }, func(value string) bool {
				return slices.ContainsFunc(starts, func(from *node) bool {
					to, _ := from.follow(value)
					return to != from
				})
			})
		}
		// Preserve leading slashes on site-root URLs before interpreting
		// the same syntax as relative file-system paths.
		unplaced := low
		low = placed(embeds.ReplaceAllString(low, "$1./"))
		for _, to := range entered(low) {
			for _, from := range starts {
				if k := from.down(to); k != nil && k.dir {
					starts = append(starts, k)
					enteredDirs = append(enteredDirs, k)
					break
				}
			}
		}
		if code && n.parent != s.top && ownWalk.MatchString(low) {
			found[i] = append(found[i], link{from: n, to: n.parent, open: true})
		}
		if code && pack == nil {
			pathHints(n, starts, enteredDirs, unplaced, func(k *node, walk bool) {
				if refs[i][k] == "" || refs[i][k] == "ambiguous" {
					record(k, "path")
				}
				if walk {
					found[i] = append(found[i], link{from: n, to: k, open: true})
				}
			})
		}
		w.look(low, dir, starts, put)
		one := joined(low)
		original := low
		low = one
		if pack == nil {
			w.inside(one, s.tree, starts, put)
		}
		if one != original {
			// Any list looks like that, so all of it has to be there.
			w.look(one, dir, starts, func(to *node, exact bool, rest string) {
				if exact && !goesOn(rest) {
					put(to, true, rest)
				}
			})
		}
		low = original
		if report(n) {
			for _, m := range quote.FindAllStringSubmatch(low, -1) {
				for _, name := range m[1:] {
					if k := s.top.down(strings.Trim(strings.TrimPrefix(name, "./"), "/")); k != nil && name != "" {
						qualify(k, name[:max(0, len(name)-len(strings.ToLower(k.name)))])
						found[i] = append(found[i], link{from: n, to: k, exact: true, partial: k.dir && !strings.Contains(name, "/")})
					}
				}
			}
			if n.depth() <= 2 && n.bytes <= pageSize/32 {
				firm[i] = w.asked(low, n, s.tree)
			}
		}
		if !code && kindOf(n.name) != data {
			return
		}
		literals(low, quoting(n.name), func(word string, at int) {
			if !w.heads[head(word)] {
				return
			}
			for _, from := range starts {
				if k := from.kids[word]; k != nil {
					if pack == nil || pack.holds(k) {
						qualify(k, low[:at])
						plain := k.dir && !quoting(n.name) && messageLine(low, at)
						found[i] = append(found[i], link{from: n, to: k, exact: true, partial: plain, open: !plain && (setting(n.name) || k.dir && carried(low, at))})
					}
					break
				}
			}
		})
		if !code {
			return
		}
		for path, nexts := range partly(one) {
			for _, from := range starts {
				to, rest := from.follow(path)
				if to == from {
					continue
				}
				for _, next := range nexts {
					if rest != "" {
						// The rest is not there, or stands for something.
						if next = (onward{ends: tail(rest)}); next.ends == "" {
							next.any = blank_.MatchString(rest)
						}
					}
					reach := []*node{to}
					if next.ends != "" {
						reach = append(reach, endings(to, next.ends)...)
					}
					for at, k := range reach {
						if pack == nil || pack.holds(k) {
							found[i] = append(found[i], link{from: n, to: k, lone: true, open: next.any && at == 0})
						}
					}
				}
				break
			}
		}
	})
	s.blind = unread(notes, blind)
	s.references = make(map[tie]string)
	for i, list := range refs {
		for k, kind := range list {
			s.references[tie{notes[i], k}] = kind
			switch kind {
			case "import":
				k.imported = true
			case "manifest":
				k.delivered = true
			}
		}
	}
	s.correlateExports()
	for _, list := range firm {
		for _, n := range list {
			n.said = append(n.said, mention{voice: stay, at: n.last, exact: true, plain: true, user: true})
		}
	}
	for _, list := range found {
		for _, l := range list {
			if l.open && !l.to.holds(l.from) {
				l.to.open = true
			}
			if l.exact && asks(l.from) {
				s.ties = append(s.ties, tie{l.from, l.to})
			}
			if l.exact && !l.partial && (asks(l.from) || report(l.from)) && !library(l.from) &&
				s.references[tie{l.from, l.to}] != "ambiguous" {
				s.bindings = append(s.bindings, tie{l.from, l.to})
			}
			if l.open && l.to.dir && asks(l.from) {
				s.roams = append(s.roams, tie{l.from, l.to})
			}
			// A folder's own texts do not make it needed elsewhere.
			away := l.from.shed() != l.to.shed()
			l.to.aimed = l.to.aimed || away && l.open && l.to.dir && l.to.parent != nil
			for d := l.to; d != nil && !d.holds(l.from); d = d.parent {
				if away {
					d.away++
				}
				if l.exact {
					if asks(l.from) {
						d.needs++
					}
					if report(l.from) {
						d.cited++
					}
				} else if l.lone {
					d.lone++
				} else if !l.open {
					d.docs++
				}
			}
		}
	}
}

// embeds is how Go takes a file or a folder into a program.
var embeds = compile(`(//go:embed +(?:all:)?)\b`)

// walks is how a script goes through all of a folder, or a server hands it out.
var walks = compile(`
	\br?glob\b|\biterdir\b|\bos\.walk\b|\blistdir\b|\bscandir\b|\breaddir|\bwalkdir\b|\bstatic(?:files)?\(
	|get-childitem|\bgci\b|-recurse\b|\bfor /r\b
`)

// carried says that the line around a place in a text copies or packs things, or
// goes through all of them.
func carried(low string, at int) bool {
	if at < 0 || at > len(low) {
		return false
	}
	from := max(strings.LastIndexByte(low[:at], '\n')+1, at-400)
	line, _, _ := strings.Cut(low[from:min(len(low), at+400)], "\n")
	return works[copying].MatchString(line) || works[packing].MatchString(line) || walks.MatchString(line)
}

// quoting says that a language puts its texts in quotes. In others, such as
// that of a batch file, a word stands for itself.
func quoting(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".py", ".pyw", ".js", ".mjs", ".cjs", ".ts", ".tsx", ".jsx", ".mts", ".cts", ".cs", ".go", ".rs", ".c", ".cc", ".cpp", ".h", ".hpp", ".java", ".kt", ".lua", ".rb", ".php", ".sql",
		".html", ".htm", ".css", ".scss", ".less", ".vue", ".svelte", ".ipynb", ".shader", ".json", ".jsonl", ".xml", ".spec":
		return true
	}
	return false
}

// literals lists the words a text gives as they are: those in quotes, or all
// where nothing needs them, and where they are. A key before a colon is only a
// name.
func literals(low string, quoted bool, found func(word string, at int)) {
	if !quoted {
		for from := 0; from < len(low); {
			if loose(low[from]) || low[from] == '/' {
				from++
				continue
			}
			to := from
			for to < len(low) && !loose(low[to]) {
				to++
			}
			// "./temp" and "%~dp0temp" are paths, and found as such.
			if from == 0 || low[from-1] != '/' {
				if to-from >= 2 && to-from < nameLimit && !strings.Contains(low[from:to], "/") {
					found(low[from:to], from)
				}
			}
			from = to
		}
		return
	}
	for i := 0; i < len(low); i++ {
		c := low[i]
		if c != '"' && c != '\'' && c != '`' {
			continue
		}
		end := strings.IndexByte(low[i+1:min(len(low), i+1+nameLimit)], c)
		if end < 0 || strings.IndexByte(low[i+1:i+1+end], '\n') >= 0 {
			continue
		}
		word := low[i+1 : i+1+end]
		after := strings.TrimLeft(low[i+end+2:min(len(low), i+end+6)], " ")
		if word = strings.Trim(word, "/"); len(word) >= 2 && !strings.Contains(word, "/") && !strings.HasPrefix(after, ":") {
			found(word, i+1)
		}
		i += end + 1
	}
}
