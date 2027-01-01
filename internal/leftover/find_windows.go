package leftover

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Leaf is something an agent seems to have left behind.
type Leaf struct {
	Path  string
	Bytes int64
	Files int
	Dir   bool
	Score float64
	// Signs say in codes what spoke for it, the strongest first.
	Signs []string
	Born  time.Time
	// Of the takes of a film: when they were used or spoken of last, on how many days
	// the user worked on the project since, and whether that is long enough.
	Since  time.Time
	Days   int
	Rested bool
}

const (
	least = 10e6
	// What was written or spoken of within a day may still be in use.
	rest = day
)

// View is what was seen of some projects and heard in the sessions.
type View struct {
	v   *view
	now time.Time
}

// Look reads the projects and the sessions. It keeps nothing of what was said.
func Look(ctx context.Context, roots []string, sessions []Session) (*View, error) {
	v, err := look(ctx, roots, sessions)
	if err != nil {
		return nil, err
	}
	return &View{v, time.Now()}, nil
}

// Deaf names a session that could not be read to the end and may say something
// about a project: that a thing there must stay.
func (v *View) Deaf(root string) error {
	low := spelled(root)
	for _, m := range v.v.deaf {
		if m.home == "/" || strings.HasPrefix(m.home, low) || strings.HasPrefix(low, m.home) || slices.ContainsFunc(m.of, func(t *tree) bool { return t.low == low }) {
			return fmt.Errorf("读不出这个会话，相关的项目没有列出: %s", m.path)
		}
	}
	return nil
}

// Foreign lists the agents that worked in a project and whose sessions are in a
// format nobody here knows, or cut short. They may say that something is to stay.
func (v *View) Foreign(root string) (out []string) {
	for _, s := range v.v.foreign {
		if (s.home == "/" || Related(root, s.home)) && !slices.Contains(out, s.agent) {
			out = append(out, s.agent)
		}
	}
	return out
}

// Related says that one of two folders is the other, or lies in it.
func Related(a, b string) bool {
	a, b = spelled(a), spelled(b)
	return strings.HasPrefix(a, b) || strings.HasPrefix(b, a)
}

func (v *View) scene(root string) *scene {
	for _, s := range v.v.scenes {
		if strings.EqualFold(s.root, root) {
			return s
		}
	}
	return nil
}

// Named lists the files that give a path to a place below root, or to something
// in it. Those in a temporary folder are left out: like the takes themselves,
// they were for the work that is done.
func (v *View) Named(path string) []string {
	out := []string{}
	var n *node
	for _, s := range v.v.scenes {
		n = cmp.Or(n, (&woods{trees: []*tree{s.tree}}).at(path))
	}
	if n == nil {
		return out
	}
	for _, s := range v.v.scenes {
		add := func(t tie) {
			if (t.to != n && !n.holds(t.to)) || t.from == n || n.holds(t.from) || t.from.shed() != nil {
				return
			}
			if name := t.from.path(); s.top.holds(n) {
				out = append(out, name)
			} else {
				out = append(out, filepath.Join(s.root, name)) // in another project
			}
		}
		for _, t := range s.ties {
			add(t)
		}
		for t, kind := range s.references {
			if kind == "path" {
				add(t)
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// CopyBlock distinguishes a known dependency from missing evidence.
type CopyBlock uint8

const (
	CopyUsed CopyBlock = iota + 1
	CopyUnknown
)

// CheckCopies checks just the side that would go. A byte-for-byte duplicate
// does not preserve a link, a project input, or the contents of a glob.
// Check larger project files once for the entire set, including on recheck.
func (v *View) CheckCopies(ctx context.Context, root string, paths []string) (map[string]CopyBlock, error) {
	s := v.scene(root)
	blocked := map[string]CopyBlock{}
	if s == nil {
		for _, p := range paths {
			blocked[p] = CopyUnknown
		}
		return blocked, fmt.Errorf("没有读取项目：%s", root)
	}
	w := woods{trees: []*tree{s.tree}}
	var inspect []Leaf
	for _, p := range paths {
		n := w.at(p)
		if n == nil {
			blocked[p] = CopyUnknown
		} else if n.copyProtection() != "" {
			blocked[p] = CopyUsed
		} else if n.bytes >= least {
			inspect = append(inspect, Leaf{Path: p})
		}
	}
	blind := s.blind
	if len(inspect) > 0 {
		_, unread := s.heavy(ctx, inspect)
		blind = slices.Concat(blind, unread)
		for _, l := range inspect {
			if w.at(l.Path).pathUsed {
				blocked[l.Path] = CopyUsed
			}
		}
	}
	var err error
	for _, n := range blind {
		from := filepath.Join(root, n.path())
		for _, p := range paths {
			if blocked[p] == 0 && s.together(p, from) {
				blocked[p] = CopyUnknown
				if err == nil {
					err = fmt.Errorf("读不出这个文件，无法确认相关副本是否在用：%s", from)
				}
			}
		}
	}
	return blocked, err
}

func (n *node) copyProtection() string {
	// A complete copy of a project may itself contain a folder called
	// "inputs". Protect dedicated input/backup paths, not every ancestor.
	if n.original || n.hasSource && (strings.EqualFold(n.name, "raw") || n.isIn("raw")) {
		return "source"
	}
	if n.pathUsed {
		return "retained"
	}
	for d := range n.up() {
		if slices.ContainsFunc(d.walkers, func(from *node) bool { return !n.holds(from) }) {
			return "retained"
		}
	}
	return ""
}

func (v *View) CopyProtection(path string) string {
	for _, s := range v.v.scenes {
		if n := (&woods{trees: []*tree{s.tree}}).at(path); n != nil {
			return n.copyProtection()
		}
	}
	return ""
}

// Find lists what looks left behind below root. skip is true for what other
// rules clean or nothing may touch. With an error, it lists what that has
// nothing to do with.
func (v *View) Find(ctx context.Context, root string, skip func(path string) bool) ([]Leaf, error) {
	s := v.scene(root)
	if s == nil {
		return nil, nil
	}
	if err := v.Deaf(root); err != nil {
		return nil, err
	}
	leaves := s.find(v.now.Unix(), skip)
	if len(leaves) == 0 {
		return nil, nil
	}
	named, blind := s.heavy(ctx, leaves)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if named {
		leaves = s.find(v.now.Unix(), skip)
	}
	// What could not be read may name anything in its project.
	blind = append(slices.Clone(s.blind), blind...)
	sure := []Leaf{}
	for _, l := range leaves {
		if !slices.ContainsFunc(blind, func(n *node) bool { return s.together(l.Path, filepath.Join(s.root, n.path())) }) {
			sure = append(sure, l)
		}
	}
	if len(sure) == len(leaves) {
		return leaves, nil
	}
	first, more := filepath.Join(s.root, blind[0].path()), ""
	if len(blind) > 1 {
		more = fmt.Sprintf(" (+%d)", len(blind)-1)
	}
	return sure, fmt.Errorf("读不出这个文件，它的项目没有判断剩余: %s%s", first, more)
}

// together says that two places may belong to one project. A folder of projects
// is looked at as one when somebody opened a conversation there, and then those
// next to each other in it are still projects of their own.
func (s *scene) together(a, b string) bool {
	project := func(low string) string {
		in := s.low
		for _, home := range s.homes {
			if len(home) > len(in) && strings.HasPrefix(low, home) {
				in = home
			}
		}
		return in
	}
	a, b = spelled(a), spelled(b)
	return strings.HasPrefix(a, project(b)) || strings.HasPrefix(b, project(a))
}

// Stays says that somebody said so, of a place or of something in it, or that
// the user spoke of it at all.
func (v *View) Stays(path string) bool {
	return v.reserved(path, true)
}

// Promised is the explicit part of Stays. A verified copy must also pass
// CheckCopies, which tests path dependencies relative to what would go.
func (v *View) Promised(path string) bool {
	return v.reserved(path, false)
}

func (v *View) reserved(path string, dependencies bool) bool {
	for _, s := range v.v.scenes {
		if n := (&woods{trees: []*tree{s.tree}}).at(path); n != nil {
			return n.reserved(true, dependencies) || n.talked(true)
		}
	}
	return false
}

// Shown says that one of them told the other of a place.
func (v *View) Shown(path string) bool {
	for _, s := range v.v.scenes {
		if n := (&woods{trees: []*tree{s.tree}}).at(path); n != nil {
			return n.talked(false)
		}
	}
	return false
}

// ForNow says that a folder is called like one where nothing is kept for long.
func ForNow(name string) bool {
	w := wordsOf(name)
	return w[passing] || w[trying] || w[building]
}

// Bygone says that a folder of that name holds what was put aside.
func Bygone(name string) bool { return wordsOf(name)[bygone] }

type judged struct {
	x     facts
	score float64
	low   float64 // the lowest score of a piece inside, or its own
	kids  []*node
}

func (s *scene) find(now int64, skip func(string) bool) []Leaf {
	marks := map[*node]*judged{}
	var top []*node
	// judge scores every piece, and tells each which pieces it holds.
	var judge func(n *node, holder *judged)
	judge = func(n *node, holder *judged) {
		if n.bytes < 1e6 {
			return
		}
		named := n.parent != nil && n.piece()
		in := n.parent
		if named || in != nil && in.parent != nil && n.dir && in.piece() && in.held() && !in.whole() {
			j := &judged{x: s.facts(n)}
			j.score = score(j.x)
			j.low = j.score
			marks[n] = j
			if holder == nil {
				top = append(top, n)
			} else {
				holder.kids = append(holder.kids, n)
			}
			defer func() {
				if holder != nil {
					holder.low = min(holder.low, j.low)
				}
			}()
			holder = j
		}
		for _, k := range n.kids {
			judge(k, holder)
		}
	}
	judge(s.top, nil)
	// A folder programs are looked for in is in use, whatever it looks like.
	paths := &woods{trees: []*tree{s.tree}}
	used := map[*node]bool{}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if dir != "" {
			for n := paths.at(dir); n != nil; n = n.parent {
				used[n] = true
			}
		}
	}

	out := []Leaf{}
	// part says that n is only a part of something. Then it counts for nothing
	// by itself.
	var down func(n *node, part bool)
	down = func(n *node, part bool) {
		j := marks[n]
		path := filepath.Join(s.root, n.path())
		// A folder that has to stay for one thing inside may still hold others.
		if !part && j.score >= likely && j.low >= likely*0.6 && !used[n] && free(n, j.x, now) && !n.films(j.x) && (skip == nil || !skip(path)) {
			out = append(out, Leaf{Path: path, Bytes: n.bytes, Files: n.files, Dir: n.dir, Score: j.score, Signs: signs(j.x), Born: time.Unix(n.first, 0)})
			return
		}
		wanted := j.x[fCited] > 0 || j.x[fNeeds] > 0
		for _, k := range j.kids {
			// One file out of a folder that is needed is not left behind, and no
			// part of one that was made in one go. The package of something that
			// was unpacked elsewhere is.
			needed := wanted && (!k.dir || n.last-n.first <= 3600) && marks[k].x[fArchive] < 0.5
			// A folder nobody named follows from the one it is in: that one was
			// left behind too, and only its scripts are worth keeping.
			down(k, part || n.whole() && !(n.shared && n.strays > 0) || needed || !k.piece() && j.score < likely)
		}
	}
	for _, n := range top {
		down(n, false)
	}
	slices.SortFunc(out, func(a, b Leaf) int { return cmp.Or(cmp.Compare(b.Bytes, a.Bytes), cmp.Compare(a.Path, b.Path)) })
	return s.parts(now, out, used, skip)
}

// films says that n holds videos that were not fetched. Nobody can tell from the
// files whether they can be made again, so they have a rule of their own.
func (n *node) films(x facts) bool {
	return x[fMedia] >= 0.5 || n.kinds[media] >= least && n.by[fetch]+n.by[unpack] < n.bytes
}

// held says that somebody wrote something in there by hand.
func (n *node) held() bool { return n.own > 0 || n.scripted() }

// free is what the score cannot outweigh. In doubt, nothing is listed.
func free(n *node, x facts, now int64) bool {
	// A kind of file nobody knows is no rubbish either. Data and programs are if
	// they came from elsewhere, or lie where things are built.
	result := x[fMedia] + x[fModel] + x[fPicture] + x[fOffice] + share(n.kinds[other], n.bytes)
	aside := x[fSelfWord+fact(passing)] + x[fAboveWord+fact(passing)]
	built := x[fSelfWord+fact(building)] + x[fAboveWord+fact(building)]
	fetched := x[fSelfWord+fact(unpacked)] + x[fAboveWord+fact(unpacked)]
	if x[fFetch] < 0.5 && x[fUnpack] < 0.5 {
		result += x[fData]
		if built == 0 {
			result += x[fProgram]
		}
	}
	switch {
	case n.bytes < least, n.odd, n.repo, n.keys > 0, n.own > 0, x[fStay] > 0:
		return false
	case x[fMade] < 0.98, n.alien > 0, n.strays > 0: // somebody else had a hand in it
		return false
	case n.talked(false): // both know of it
		return false
	case now-max(n.write, n.last, n.lastSaid()) < rest:
		return false
	case x[fCited] > 0 || x[fNeeds] > 0: // one script that leads there will do
		return false
	case n.lone > 0 || n.opened() || n.copyProtection() != "":
		return false
	case n.scripted(), n.hasSource, n.given(), x[fSelfWord+fact(handed)] > 0: // its name says it was meant for somebody
		return false
	case aside+built+fetched == 0: // it has a name of its own, as what was asked for has
		return false
	case (n.lately || n.near()) && result+x[fData] >= 0.5: // the last thing that was made, or one of those they spoke of
		return false
	case n.runs: // and so has a program that was built
		return false
	case aside == 0 && (result >= 0.5 || result*float64(n.bytes) >= least): // looks like what was asked for
		return false
	case x[fArchive] > 0.5 && (x[fFetch] == 0 || n.by[packing] > 0) && aside == 0: // packed to be handed over
		return false
	}
	return true
}

// opened says that a script goes on from n, or from a folder it is in, to
// something nobody can tell.
func (n *node) opened() bool {
	for d := n; d != nil; d = d.parent {
		if d.open {
			return true
		}
	}
	return false
}

func (n *node) lastSaid() (t int64) {
	n.each(func(k *node) {
		for _, m := range k.said {
			if m.voice != script {
				t = max(t, m.at)
			}
		}
	})
	return t
}

// signs picks the reasons a person can check.
func signs(x facts) []string {
	list := []struct {
		on   bool
		code string
	}{
		{x[fSelfWord+fact(passing)]+x[fAboveWord+fact(passing)] > 0, "temp"},
		{x[fSelfWord+fact(bygone)]+x[fAboveWord+fact(bygone)] > 0, "old"},
		{x[fArchive] > 0.5 && x[fFetch] > 0, "download"},
		{x[fSelfWord+fact(building)]+x[fAboveWord+fact(building)] > 0 && x[fProgram] > 0.3, "build"},
		{x[fProgram] > 0.5 && x[fFetch]+x[fUnpack] > 0, "tool"},
		{x[fSuccessor] > 0, "newer"},
		{x[fSelfWord+fact(trying)]+x[fAboveWord+fact(trying)] > 0, "trial"},
		{true, "untold"},
		{x[fNeeds] == 0 && x[fDocs] == 0, "unneeded"},
		{x[fLater] == 0, "unused"},
	}
	var out []string
	for _, l := range list {
		if l.on {
			out = append(out, l.code)
		}
	}
	return out
}
