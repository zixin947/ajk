package leftover

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// order is a place an agent worked on: a command names it, or a script it wrote.
type order struct {
	n      *node
	way    bool // only a place on the way there
	new    bool // it is only the name that is new
	exec   bool // this exact program was invoked
	launch bool // a script invocation, for review only
	at     int64
	run    int // the command, by its number in the session, or -1
	output bool
	work   [workCount]bool // the subcommand that named this output
}

var (
	// alien_ is the temporary folder of the system, which is not the one here.
	alien_ = compile(`\$\{?(?:env:)?te?mp(?:dir)?\b\}?|%te?mp%|(?:^|[\s"'=(])/tmp\b`)
	// working is a path from the folder a command runs in, written in full.
	working = compile(`(?i)(?:\$\{?pwd\}?(?:\.path)?|\$\(pwd\)|%cd%)[\\/]+`)
	// quoted is a name that a program puts into a path: Path("temp") / "pack".
	quoted = compile(`["']([^"'\n/]{1,200})["']`)
	// series is a name that goes on with a number.
	series = compile(`^([^/\s"'%${*]*)%0?([0-9]*)d((?:\.[a-z0-9]+)?)(?:["'\s]|$)`)
	// anyones is what people call the place for things they do not need for long. The
	// user may put something there as well.
	anyones = compile(`
		^[\d ._()\-]*(?:temp|tmp|temporary|tmpdir|caches?|scratch|staging|downloads?|临时|缓存|下载)
		(?:temp|tmp|files?|文件夹?|目录|[\d ._()\-])*$
	`)
	// renames is a command that gives something another name, or another place.
	renames = compile(`\b(?:mv|move|ren|rename)\b|\bos\.(?:rename|replace)\(`)
	// clears are commands that make room. What comes there later is not from them.
	clears = listed("rm del erase rd rmdir ri remove-item unlink mkdir md new-item ni")
)

// orders notes what the agent works on now, as a command or a script it wrote says.
func (h *hearer) orders(run int, low, cwd string, code bool) {
	into := []*node{} // folders it may put something into by a name alone
	add := func(n *node, way bool) {
		if n.parent != nil {
			h.t.orders = append(h.t.orders, order{n: n, way: way, at: h.now, run: run})
		}
		if n.dir && !way && !slices.Contains(into, n) {
			into = append(into, n)
		}
	}
	low = working.ReplaceAllLiteralString(alien_.ReplaceAllLiteralString(low, "?"), "./")
	// Where it runs, and where it goes first.
	from := h.woods.at(cwd)
	if from != nil {
		add(from, false)
	}
	for _, to := range entered(low) {
		if from != nil {
			if n := from.down(slashes(to, false)); n != nil {
				add(n, false)
			}
		}
	}
	here := slices.Clone(into)
	if top := h.top(); top != nil && !slices.Contains(here, top) {
		here = append(here, top)
	}
	low = slashes(placing(low), code && !strings.Contains(low, "string.raw"))
	names := func(n *node, exact bool, rest string) {
		// photos.zip is not the folder photos, and many commands say that word.
		if !exact || strings.HasPrefix(rest, ".") {
			return
		}
		add(n, goesOn(rest))
		// "temp/frame_%04d.png"
		if m := series.FindStringSubmatch(rest); m != nil {
			for name, k := range n.kids {
				if matchesNumber(name, m) {
					add(k, false)
				}
			}
		}
	}
	here = h.woods.look(low, cwd, here, names)
	h.woods.inside(low, h.home, here, names) // "$PWD/temp/pack"
	for _, part := range thens.Split(low, -1) {
		if renames.MatchString(part) {
			h.renamed(part, cwd, here)
		}
	}
	// "tar -C temp" and "--out photos" mean what is right there.
	for _, d := range here {
		h.woods.spoken(d, low, func(n *node) {
			if name := strings.ToLower(n.name); strings.Contains(strings.ReplaceAll(low, name+"/", ""), name) {
				add(n, false) // in Chinese, 临时/a.zip has the word 临时
			}
		})
	}
	// A download may keep the name it has at the other end, and a program puts a
	// path together from names.
	alone := slices.DeleteFunc(split(low), func(s string) bool { return !strings.Contains(s, ".") })
	for _, m := range quoted.FindAllStringSubmatch(low, 200) {
		alone = append(alone, m[1])
	}
	for _, d := range slices.Clone(into) {
		for _, name := range alone {
			if n := d.kids[name]; n != nil {
				add(n, false)
			}
		}
	}
}

func matchesNumber(name string, pattern []string) bool {
	middle, prefix := strings.CutPrefix(name, pattern[1])
	digits, suffix := strings.CutSuffix(middle, pattern[3])
	width, _ := strconv.Atoi(pattern[2])
	return prefix && suffix && digits != "" && len(digits) >= width && strings.Trim(digits, "0123456789") == ""
}

// renamed notes a folder that got another name, with what was in it.
func (h *hearer) renamed(low, cwd string, here []*node) {
	h.woods.look(low, cwd, here, func(n *node, exact bool, rest string) {
		// Where something was moved into, it is there now.
		if exact && n.dir && !goesOn(rest) && !strings.Contains(low, "*") && !slices.ContainsFunc(split(low), func(name string) bool { return n.kids[name] != nil }) {
			h.t.orders = append(h.t.orders, order{n: n, at: h.now, run: -1, new: true})
		}
	})
}

// split lists the names in a text.
func split(low string) []string {
	return strings.FieldsFunc(low, func(r rune) bool { return r == '/' || r < utf8.RuneSelf && loose(byte(r)) })
}

// placing is a command without the parts that only make room.
func placing(low string) string {
	var out []string
	for _, part := range thens.Split(low, -1) {
		word, _, _ := strings.Cut(strings.TrimLeft(part[len(gives.FindString(part)):], " \t(&{"), " ")
		if !clears[word] {
			out = append(out, part)
		}
	}
	return strings.Join(out, "\n")
}

// again carries the orders of a command over to the next one, which only waits
// for it.
func (h *hearer) again() {
	run := len(h.t.runs) - 1
	for i := len(h.t.orders) - 1; i >= 0 && (h.t.orders[i].run < 0 || h.t.orders[i].run >= run-1); i-- {
		if o := h.t.orders[i]; o.run == run-1 && !o.launch {
			o.at, o.run = h.now, run
			h.t.orders = append(h.t.orders, o)
		}
	}
}

// obeys notes an order for n, and that it goes by the folders above.
func (n *node) obeys(o order, runs []span) {
	if o.run >= 0 && runs[o.run].failed {
		return
	}
	if o.new {
		n.named = max(n.named, o.at)
		return
	}
	in := span{from: o.at, to: o.at}
	if o.run >= 0 {
		in = runs[o.run]
	}
	if o.output {
		in.works = o.work
		n.outputs = append(n.outputs, in)
		return
	}
	if o.exec {
		n.executed = true
	}
	for d := range n.up() {
		if d == n && !o.way {
			d.orders = append(d.orders, in)
		} else {
			d.ways = append(d.ways, in.from)
		}
	}
}

// strays counts the files that nothing an agent did explains.
func (s *scene) strays() {
	// A script says where it puts things, and a command only that it runs.
	for _, t := range s.ties {
		for _, r := range t.from.orders {
			t.to.obeys(order{at: r.from, run: -1}, nil)
		}
	}
	s.top.each(func(n *node) {
		if n.dir {
			w := wordsOf(n.name)
			n.under = n.parent != nil && (n.parent.under || n.parent.shared)
			n.aside, n.built = w[passing] || w[building] || w[unpacked], w[building]
			n.shared = n.parent != nil && anyones.MatchString(strings.ToLower(n.name))
		}
		sorted(n.orders)
		slices.Sort(n.ways)
	})
	var executions func(*node) bool
	executions = func(n *node) bool {
		n.ran = n.executed
		for _, child := range n.kids {
			n.ran = executions(child) || n.ran
		}
		return n.ran
	}
	executions(s.top)
	s.top.each(func(d *node) {
		if !d.dir {
			return
		}
		var series map[string]int
		for _, n := range d.kids {
			if !n.dir && (kindOf(n.name) == picture || kindOf(n.name) == media) && strings.IndexAny(n.name, "0123456789") >= 0 {
				if series == nil {
					series = map[string]int{}
				}
				if n.outputAt(n.born) {
					series[shape(n.name)]++
				}
			}
		}
		for _, n := range d.kids {
			if n.dir || !n.stray(series) || n.own > 0 && s.lists(n) {
				continue
			}
			for d := n; d != nil; d = d.parent {
				d.strays++
			}
		}
	})
}

// stray says that nothing an agent did explains how the file n came here. That it
// came while one worked is no proof: so may a file of the user.
func (n *node) stray(series map[string]int) bool {
	kind := kindOf(n.name)
	if library(n) {
		return false
	}
	// A second, unrelated job cannot vouch for a later change to this file.
	if n.write > n.born+slack && !n.outputAt(n.write) {
		return true
	}
	if n.outputAt(n.born) {
		return false
	}
	if n.inUnpackedWhole() {
		return false
	}
	parcel := kind == archive || kind == office // people put those anywhere
	if n.bytes == 0 || strings.HasSuffix(strings.ToLower(n.name), ".log") {
		return true
	}
	if byItself(n.name) && kind != program {
		return false
	}
	if n.parent.shared {
		return true
	}
	if n.sidecar() {
		return false
	}
	crossed := false
	for d := range n.above() {
		// An explicit output destination can account for a file immediately
		// inside that destination, but not every descendant of a shared temp
		// folder. A read or a later path mention is never creation evidence.
		fills := d == n.parent && !d.shared && slices.ContainsFunc(d.outputs, func(r span) bool {
			return r.has(n.born) && (r.works[fetch] || r.works[unpack] && kind != archive && kind != office)
		})
		switch {
		case d.shared:
			crossed = true
		case fills:
			return false
		case !d.under && (crossed || !d.aside): // a project, or a folder in one, where all of them put things
		case d.built && n.by[build] == 0:
		case kind == archive && !d.built:
		case (kind == picture || kind == media) && !fills && series[shape(n.name)] < 2:
		case kind == data && !fills && !d.built && !n.browsed():
		case (kind == other || kind == source || kind == text) && !fills && !d.built && !n.browsed():
		case kind == program && !fills && !d.built && !d.whole():
		case d.built && !parcel && kind != picture && kind != media:
			return false
		case (!parcel || d.built) && d.making(n.born):
			return false
		}
	}
	return true
}

// explained says that an agent worked on n in the day before that time.
func (n *node) explained(at int64) bool {
	i, _ := slices.BinarySearchFunc(n.orders, at+slack, func(s span, t int64) int { return cmp.Compare(s.from, t+1) })
	return i > 0 && n.orders[i-1].to >= at-day
}

func (n *node) outputAt(at int64) bool {
	return slices.ContainsFunc(n.outputs, func(r span) bool { return r.has(at) })
}

// inUnpackedWhole says that an unpack command put n inside a complete tool
// folder. The output destination may be shared (like temp), so require a
// non-shared subtree that arrived together and is mostly a program. A sibling
// that merely appeared in the same shared folder does not inherit that proof.
func (n *node) inUnpackedWhole() bool {
	if kind := kindOf(n.name); kind == archive || kind == office {
		return false
	}
	for d := n.parent; d != nil; d = d.parent {
		if d.shared || !d.whole() || d.kinds[program]*2 < d.bytes {
			continue
		}
		used := d.ran
		waiting := false
		for out := d; out != nil; out = out.parent {
			waiting = waiting || slices.ContainsFunc(out.outputs, func(r span) bool { return r.wait && r.works[unpack] })
		}
		if !used && !waiting {
			continue
		}
		for out := d; out != nil; out = out.parent {
			if slices.ContainsFunc(out.outputs, func(r span) bool { return r.works[unpack] && r.has(n.born) }) {
				return true
			}
		}
	}
	return false
}

// Only a matching picture or recording can account for its metadata.
func (n *node) sidecar() bool {
	base, ok := strings.CutSuffix(strings.ToLower(n.name), ".json")
	if !ok {
		return false
	}
	for _, ext := range []string{".mp4", ".webm", ".mov", ".mkv", ".png", ".jpg"} {
		k := n.parent.kids[base+ext]
		if k != nil && !k.dir && k.born == n.born && k.outputAt(n.born) {
			return true
		}
	}
	return false
}

// A folder named by a command may account for files in it, but paths merely
// mentioned inside it are kept in ways and cannot establish that the agent made
// anything there.
func (n *node) making(at int64) bool {
	const soon = 120
	if len(n.orders) == 0 || n.orders[0].from > n.born+soon {
		return false
	}
	return n.explained(max(at, n.born+soon))
}
