package leftover

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"unicode"

	"github.com/zixin947/ajk/internal/safety/check"
)

// scene is a tree together with what the sessions say about it.
type scene struct {
	*tree
	turns, runs   []span                 // sorted by start
	edits         []span                 // when an agent wrote to a file
	last          int64                  // when an agent last worked on it
	ties          []tie                  // which texts name which places by a path that leads there
	bindings      []tie                  // resolved paths, including links in documents
	references    map[tie]string         // typed evidence, never an output or execution signal
	roams         []tie                  // which scripts go through which folders
	blind         []*node                // scripts and notes that could not be read
	trails        map[*node]projectTrail // decoded once per snapshot, never reused for cleaning
	words         []remark               // what was said of films
	batch         []*node                // see batches
	mute          bool                   // nobody knows what the user said: see unread
	judged        map[*node]judgement
	homes         map[int]string // where a session was opened, spelled as in low
	launches      map[*node][]span
	failedOutputs map[*node][]span // explicit failed destinations, for review only
	touches       map[*node][]activity
	scriptHints   map[*node]*scriptInfo
}

// lastly marks what an agent made last before the user spoke again, with all of
// that kind that lie next to it, and where that is. Most often this is what it
// was asked for, wherever it was put.
func (s *scene) lastly() {
	list := s.arrivals()
	after := func(at int64) int {
		i, _ := slices.BinarySearchFunc(list, at, func(n *node, at int64) int { return cmp.Compare(n.born, at) })
		return i
	}
	for _, t := range s.turns {
		made := list[after(t.from-slack):after(t.to+slack+1)]
		if len(made) == 0 {
			continue
		}
		latest := made[len(made)-1:]
		for len(latest) < len(made) && made[len(made)-len(latest)-1].born == latest[0].born {
			latest = made[len(made)-len(latest)-1:] // they came in the same second
		}
		for _, n := range made {
			if !slices.ContainsFunc(latest, func(l *node) bool { return n.parent == l.parent && kindOf(n.name) == kindOf(l.name) }) {
				continue
			}
			starts := kindOf(n.name) == program
			for ; n != nil; n = n.parent {
				n.lately, n.runs = n.lately || !starts, n.runs || starts
			}
		}
	}
}

// arrivals are the larger things made here, in order.
func (s *scene) arrivals() (out []*node) {
	s.top.each(func(n *node) {
		if n.dir || n.bytes < 1e6 || n.browsed() {
			return
		}
		switch kindOf(n.name) {
		case program:
			if n.by[fetch]+n.by[unpack] > 0 || !runs(n) {
				return
			}
		case source, text, archive:
			return
		}
		out = append(out, n)
	})
	slices.SortFunc(out, func(a, b *node) int { return cmp.Compare(a.born, b.born) })
	return out
}

// older says that a file was somebody's before it came here: it is old, and
// nothing that keeps the time of a file brought it.
func (n *node) older(by [workCount]bool) bool {
	if n.ages == 0 || by[unpack] || by[copying] || n.browsed() {
		return false
	}
	switch kindOf(n.name) {
	case media, picture, office, model:
		return true
	}
	return !by[fetch] && !by[build]
}

// browsed says that n is a part of what a browser keeps about somebody.
func (n *node) browsed() bool {
	for d := n.parent; d != nil; d = d.parent {
		if d.kids["local state"] != nil || d.kids["prefs.js"] != nil {
			return true
		}
	}
	return false
}

// slack covers the time between a command and its record.
const slack = 3

func sorted(list []span) []span {
	slices.SortFunc(list, func(a, b span) int { return int(a.from - b.from) })
	return list
}

// during reports the spans that hold t. The list is sorted by start.
func during(list []span, longest, t int64, f func(span)) {
	i, _ := slices.BinarySearchFunc(list, t+slack, func(s span, t int64) int {
		if s.from <= t {
			return -1
		}
		return 1
	})
	for i--; i >= 0 && list[i].from >= t-longest-slack; i-- {
		if t <= list[i].to+slack {
			f(list[i])
		}
	}
}

func longest(list []span) (n int64) {
	for _, s := range list {
		n = max(n, s.to-s.from)
	}
	return n
}

// trace finds out which files arrived while an agent worked, and by what.
func (s *scene) trace() {
	turns, runs := longest(s.turns), longest(s.runs)
	type found struct {
		made    bool
		brought bool // from a phone, another computer or another drive
		by      [workCount]bool
	}
	seen := map[int64]found{}
	sizes := map[string]int{}
	key := func(n *node) string { return strings.ToLower(n.name) + "\x00" + string(rune(n.bytes%0x10ffff)) }
	s.top.each(func(n *node) {
		if !n.dir && n.bytes >= 1<<16 {
			sizes[key(n)]++
		}
	})
	then := map[int64]bool{}
	working := func(t int64) bool {
		on, ok := then[t]
		if !ok {
			during(s.turns, turns, t, func(span) { on = true })
			during(s.runs, runs, t, func(span) { on = true })
			then[t] = on
		}
		return on
	}
	s.top.each(func(n *node) {
		if n.dir {
			if pinning(n.name) && !library(n) {
				for d := n; d != nil; d = d.parent {
					d.pinned++
				}
			}
			return
		}
		f, ok := seen[n.born]
		if !ok {
			during(s.turns, turns, n.born, func(span) { f.made = true })
			during(s.runs, runs, n.born, func(r span) {
				if r.failed {
					return
				}
				f.made, f.brought = true, f.brought || r.brings
				for w, on := range r.works {
					f.by[w] = f.by[w] || on
				}
			})
			seen[n.born] = f
		}
		// A download in another command, even one on the same line, does
		// not make a data export a download.
		if kindOf(n.name) == data {
			for _, w := range []work{fetch, unpack} {
				f.by[w] = slices.ContainsFunc(n.outputs, func(r span) bool { return r.works[w] && r.has(n.born) })
			}
		}
		twin := n.bytes >= 1<<16 && sizes[key(n)] > 1
		// An unpacked file is older than its place here. One that is younger was
		// written again, and that has to have been the agent too. An old one that
		// nothing fetched is somebody's own.
		pinned := pinning(n.name) && !library(n)
		alien := n.bytes > 0 && !byItself(n.name) && (!f.made || n.write > n.born+slack && !working(n.write) || f.brought || n.older(f.by))
		// It may be the only one, whatever brought it. A browser has some of its own.
		key := !byItself(n.name) && (check.Entry(n.name, true) != "" || check.DatabaseName(n.name) != "" || check.Costly(n.name) || strings.HasSuffix(strings.ToLower(n.name), "model.bin")) && !library(n) && !n.browsed()
		for d := n; d != nil; d = d.parent {
			if key {
				d.keys++
			}
			if alien {
				d.alien++
			}
			if pinned {
				d.pinned++
				n.parent.signed = true
			}
			if f.made {
				d.made += n.bytes
			}
			for w, on := range f.by {
				if on {
					d.by[w] += n.bytes
				}
			}
			if twin {
				d.twin += n.bytes
			}
		}
	})
}

// The words folders are named by. They are general ones: a name from one
// person's projects would teach the model nothing about the next.
type word int

const (
	passing   word = iota // temp, cache, work
	trying                // probe, test, preview
	building              // build, obj, bin
	bygone                // old, backup, history
	equipment             // tools, sdk, deps
	unpacked              // raw, extracted, download
	handed                // final, release, report
	project               // src, docs, scripts, assets
	wordCount
)

var words = map[string]word{}
var embeddedWords []string

func init() {
	for w, list := range map[word]string{
		passing:   "temp tmp cache caches scratch staging intermediate intermediates partial tmpdir temporary 临时 缓存 中间",
		trying:    "probe probes test tests testing trial trials try check checks verify verification validation debug demo sample samples smoke preview previews review compare comparison experiment experiments bench draft drafts work working wip 测试 试跑 预览 对比 验证 检查 试",
		building:  "build builds obj bin binout debug x64 target cmakefiles 编译 构建",
		bygone:    "old bak backup backups history previous prev obsolete deprecated archive archived superseded orig original 旧 旧版 备份 历史",
		equipment: "tool tools toolchain sdk compiler dep deps dependency dependencies vendor thirdparty runtime lib libs packages pkg nuget plugin plugins ffmpeg blender python cmake 工具 依赖",
		unpacked:  "raw extract extracted extraction decoded decode dump dumps unpacked unpack download downloads export exports pak paks frames 原始 解包 提取 导出 下载",
		handed:    "final deliver deliverable deliverables delivery out result results report reports output outputs publish release evidence record records audit 成品 交付 最终 成片 报告 结果 可查看 输出 证据 记录 留档",
		project:   "src source sources docs doc scripts script assets content app internal config 源码 文档 脚本 资源 移植 说明",
	} {
		for _, x := range strings.Fields(list) {
			words[x] = w
			if x[0] > 0x7f {
				embeddedWords = append(embeddedWords, x)
			}
		}
	}
}

// begun are names for what a job began with. It may be the only one there is, and
// so may what an agent put aside before it changed something.
var begun = map[string]bool{}

func init() {
	for _, x := range strings.Fields("orig original originals footage material materials input inputs backup backups bak old previous history archive archived 原视频 原片 原图 原件 原稿 原文 原素材 源视频 源文件 素材 备份 旧版 历史 归档 存档") {
		begun[x] = true
	}
}

// given says that n, or a folder it is in, has such a name.
func (n *node) given() bool {
	for d := range n.up() {
		if inputName(d.name) {
			return true
		}
	}
	return false
}

func inputName(name string) bool {
	name = strings.ToLower(name)
	for p := range strings.FieldsFuncSeq(name, func(r rune) bool { return !unicode.IsLetter(r) }) {
		if begun[p] {
			return true
		}
	}
	for x := range begun {
		if x[0] > 0x7f && strings.Contains(name, x) {
			return true
		}
	}
	return false
}

// wordsOf lists the kinds of words in a name: temp-build2 holds two.
func wordsOf(name string) (out [wordCount]bool) {
	name = strings.ToLower(name)
	nonASCII := false
	for p := range strings.FieldsFuncSeq(name, func(r rune) bool {
		nonASCII = nonASCII || r > 0x7f
		return !unicode.IsLetter(r)
	}) {
		if w, ok := words[p]; ok {
			out[w] = true
		}
	}
	if nonASCII {
		for _, x := range embeddedWords {
			if strings.Contains(name, x) {
				out[words[x]] = true
			}
		}
	}
	return out
}

// facts are what the model weighs. All are between 0 and 1.
type facts [factCount]float64

type fact int

const (
	fMade fact = iota
	fFetch
	fUnpack
	fBuild
	fRender
	fCopying
	fSelfWord  // one for each kind of word, then again for the folders above
	fAboveWord = fSelfWord + fact(wordCount)
	fProgram   = fAboveWord + fact(wordCount) + iota - 8
	fMedia
	fPicture
	fModel
	fData
	fSource
	fText
	fArchive
	fOffice
	fAged
	fTwin
	fSize
	fMany
	fDeep
	fBurst
	fFinal
	fFinalNear
	fFinalInside
	fUser
	fUserInside
	fNamed
	fLater
	fSessions
	fQuiet
	fOwn
	fDocs
	fNeeds
	fCited
	fAboveNeeds
	fAboveLater
	fNearNeeds
	fSuccessor
	fNever
	fStay
	factCount
)

func share(part, whole int64) float64 {
	if whole <= 0 {
		return 0
	}
	return min(1, float64(part)/float64(whole))
}

func one(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

// some grows from 0 to 1 with a count, quickly at first.
func some(n, full float64) float64 {
	return min(1, math.Log1p(n)/math.Log1p(full))
}

func (s *scene) facts(n *node) (x facts) {
	x[fMade] = share(n.made, n.bytes)
	for w := range packing {
		x[fFetch+fact(w)] = share(n.by[w], n.bytes)
	}
	for w, on := range wordsOf(n.name) {
		x[fSelfWord+fact(w)] = one(on)
	}
	for d := range n.above() {
		for w, on := range wordsOf(d.name) {
			if on {
				x[fAboveWord+fact(w)] = 1
			}
		}
	}
	for k := program; k <= office; k++ {
		x[fProgram+fact(k-program)] = share(n.kinds[k], n.bytes)
	}
	x[fAged] = share(n.ages, n.bytes)
	x[fTwin] = share(n.twin, n.bytes)
	x[fSize] = min(1, max(0, (math.Log10(float64(n.bytes)+1)-5)/5))
	x[fMany] = some(float64(n.files), 10000)
	x[fDeep] = min(1, float64(n.depth()-1)/6)
	x[fBurst] = 1 - some(float64(n.last-n.first)/3600, 24*14)

	var before, later, inside, finals, userInside float64
	sessions := map[int]bool{}
	lastSaid := n.last
	hear := func(m mention, self bool) {
		if m.voice >= script {
			return
		}
		lastSaid = max(lastSaid, m.at)
		sessions[m.session] = true
		switch m.voice {
		case final:
			if self {
				x[fFinal] = 1
			} else {
				finals++
			}
		case user:
			if self {
				x[fUser] = 1
			} else {
				userInside++
			}
		}
		if self && (n.dir || kindOf(n.name) != data) {
			for w, on := range m.works[:packing] {
				// What names the folder while it fills is what made it.
				if on && m.at >= n.first-60 && m.at <= n.last+60 {
					x[fFetch+fact(w)] = max(x[fFetch+fact(w)], 0.5)
				}
			}
		}
		if m.at > n.last+600 {
			later++
		} else {
			before++
		}
		inside++
	}
	n.each(func(k *node) {
		for _, m := range k.said {
			hear(m, k == n)
		}
	})
	for d := range n.above() {
		for _, m := range d.said {
			if m.voice == final {
				x[fFinalNear] = 1
			}
		}
	}
	x[fFinalInside] = some(finals, 20)
	x[fUserInside] = some(userInside, 10)
	x[fNamed] = some(before, 100)
	x[fLater] = some(later, 100)
	x[fSessions] = some(float64(len(sessions)), 10)
	if life := s.last - n.first; life > 0 {
		x[fQuiet] = min(1, max(0, float64(s.last-lastSaid)/float64(life)))
	}
	x[fNever] = one(inside == 0)
	x[fOwn] = some(float64(n.own), 10)
	x[fDocs] = some(float64(n.docs), 20)
	x[fNeeds] = some(float64(n.needs), 20)
	x[fCited] = some(float64(n.cited), 5)
	// A program speaks for its parts. A folder of many things does not.
	for d := range n.above() {
		if !d.whole() {
			continue
		}
		for _, m := range d.said {
			if m.exact && m.voice < stay && m.at > d.last+600 {
				x[fAboveLater] = 1
			}
		}
		x[fAboveNeeds] = max(x[fAboveNeeds], some(float64(d.needs), 20))
	}
	if p := n.parent; p != nil && p.depth() >= 2 {
		x[fNearNeeds] = some(float64(p.needs), 20)
	}
	x[fSuccessor] = one(successor(n))
	x[fStay] = one(n.stays(true))
	return x
}

// stays says that it must not go, or something in it. Nobody takes that back.
func (n *node) stays(kept bool) bool {
	return n.reserved(kept, true)
}

// When comparing complete copies, internal dependencies travel with the
// tree. CheckCopies handles references entering it from the outside.
func (n *node) reserved(kept, dependencies bool) bool {
	if n.pinned > 0 {
		return true
	}
	top := n
	for ; top.parent != nil; top = top.parent {
		if top.told(top != n, kept) || top.signed || dependencies && (top.delivered || top.imported) || pinning(top.name) {
			return true
		}
	}
	// "Delete nothing" is said of what was there.
	if slices.ContainsFunc(top.said, func(m mention) bool { return m.voice == stay && m.at >= n.first && (kept || !m.kept) }) {
		return true
	}
	held := false
	n.each(func(d *node) { held = held || dependencies && (d.delivered || d.imported) || d.told(false, kept) })
	return held
}

// told says that somebody said so of n, and if all is set, of all that is in it.
func (n *node) told(all, kept bool) bool {
	return slices.ContainsFunc(n.said, func(m mention) bool { return m.voice == stay && (m.exact || !all) && (kept || !m.kept) })
}

// talked says that the user and the agent talked about n, or about something in
// it. What an agent only did for itself, it never mentions. With user set, only
// what the user said counts.
func (n *node) talked(user bool) bool {
	is := func(d *node, all bool) bool {
		return slices.ContainsFunc(d.said, func(m mention) bool { return m.voice == shared && (m.user || !user) && (m.exact || !all) })
	}
	found := false
	n.each(func(k *node) { found = found || is(k, false) })
	for d := range n.above() {
		found = found || is(d, true)
	}
	return found
}

// shownBy says that the agent told of n, or of what it is in, by itself.
func (n *node) shownBy() bool {
	for d := range n.up() {
		if slices.ContainsFunc(d.said, func(m mention) bool { return m.voice == shared && !m.user && (m.exact || d == n) }) {
			return true
		}
	}
	return false
}

// near says that n was made before an agent named the folder it is in as it
// handed over. It may be what that was about.
func (n *node) near() bool {
	for d := range n.above() {
		if slices.ContainsFunc(d.shown, func(t span) bool { return n.first <= t.to && n.last >= t.from-slack }) {
			return true
		}
	}
	return false
}

// pin is a name that asks for the thing to stay.
var pin = compile(`
	[勿别]删|不[要能可准许]删|[勿别]动|不要动|保留|留着|重要|do[ _-]?not[ _-]?(?:delete|remove|touch)
	|^[ _-]*(?:to[ _-]?)?keep(?:[ _-](?:this|me|it|safe|forever))?[ _!-]*(?:\.[a-z0-9]+)?$
`)

func pinning(name string) bool { return pin.MatchString(strings.ToLower(name)) }

// stem is a name without its number, version or last addition.
func stem(name string) string {
	name = strings.ToLower(name)
	return strings.TrimRight(name, "0123456789.-_ v")
}

// line is what a later one of the same name has in common with it.
type line struct {
	dir  bool
	kind kind
	name string
}

// heirs remembers for each folder when the last of each line was made.
func (n *node) heirs() map[line]int64 {
	if n.lines == nil {
		n.lines = map[line]int64{}
		for _, k := range n.kids {
			of := line{k.dir, kindOf(k.name), stem(k.name)}
			if k.dir {
				of.kind = 0
			}
			for i, r := range of.name {
				if r == '-' || r == '_' {
					n.lines[line{of.dir, of.kind, of.name[:i]}] = max(n.lines[line{of.dir, of.kind, of.name[:i]}], k.born)
				}
			}
			n.lines[of] = max(n.lines[of], k.born)
		}
	}
	return n.lines
}

// successor says that a later sibling carries the name on: build and
// build-fix, take1 and take2.
func successor(n *node) bool {
	own := line{n.dir, kindOf(n.name), stem(n.name)}
	if n.dir {
		own.kind = 0
	}
	return n.parent != nil && len(own.name) >= 3 && n.parent.heirs()[own] > n.born
}
