package leftover

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/zixin947/ajk/internal/scan"
)

// voice says who named a path.
type voice uint8

const (
	command voice = iota // the agent, in a command
	wrote                // the agent, writing the file by hand
	told                 // the agent, while working
	final                // the agent, handing over
	user
	script // the agent, inside a file it wrote
	stay   // anyone who says that it must not go
	shared // the user told the agent of it, or the agent when it was done told the user
)

// work is what a command does to the disk.
type work uint8

const (
	fetch work = iota
	unpack
	build
	render
	copying
	packing
	workCount
)

const (
	renders = `ffmpeg|blender|playwright|screenshot|--headless|user-data-dir|msedge|chrome`
	copies  = `copy-item|robocopy|xcopy|\bcp +-|shutil\.copy|copytree`
)

var works = [workCount]*pattern{
	fetch: compile(`
		curl|wget|invoke-webrequest|\biwr\b|invoke-restmethod|\birm\b|bitstransfer
		|git(\.exe)? +(-c +\S+ +)*clone|aria2|urlretrieve|requests\.get|urlopen|downloadfile|webclient
		|pip3?(\.exe)? +(install|download)|npm +(i|install|ci)\b|nuget|huggingface|\byt-dlp\b|gh +release
	`),
	unpack: compile(`
		expand-archive|\btar(\.exe)? +-?x|7z[a-z]*(\.exe)?['"]? +x|\bunzip\b|extracttodirectory|unrar|extractall
		|unpack_archive|nuget restore
	`),
	build: compile(`
		\bcmake\b|msbuild|\bcl(\.exe)? +/|\bninja\b|dotnet(\.exe)? +(build|publish|run|restore)|\bgo build
		|\bcargo\b|\bmake\b|\bgcc\b|\bg\+\+|\bcsc(\.exe)?\b|npm run build|unrealbuildtool|vcvars|\bclang
	`),
	render:  compile(renders),
	copying: compile(copies),
	packing: compile(`
		compress-archive|7z[a-z]*(\.exe)?['"]? +a\b|\btar(\.exe)? +(-?[a-z]*c|--create)|\bzip(\.exe)? +-
		|make_archive|-m +zipfile +-c|zipfile[^\n]{0,80}['"]w['"]|writestr|createfromdirectory|makensis|\biscc\b
		|pyinstaller|electron-builder|npm +pack
	`),
}

// fetchesOwn is a command that gets things from a phone or another computer, or moves
// them from another place.
var fetchesOwn = compile(`
	\badb\b[^\n]{0,200}\bpull\b|\b(?:scp|sftp|rsync|rclone|gphoto2?)\b|robocopy[^\n]{0,300}/mov
	|\b(?:mv|move)\b[^\n;&|]{0,200}[\s"'=](?:/(?:mnt/)?[a-z]/|[a-z]:[\\/])
`)

func worksOf(text string) (out [workCount]bool) {
	for w := range works {
		out[w] = works[w].MatchString(text)
	}
	return out
}

type mention struct {
	voice      voice
	at         int64
	session    int
	works      [workCount]bool
	exact      bool // the path in full, or from the folder the command ran in; what stays, with all in it
	plain      bool // what the user says, or what stays by its full path
	user       bool // what stays because the user said so
	kept       bool // what stays only because an agent told that it did not delete it, or with user that they did not say yes to that
	inspection bool // simple read-only tool or command, retained for history
	argument   bool // passed to another script, not invoked itself
	future     bool // explicit statement of intended future use
}

// agent says that it was the agent that named it, and not the user or what it was
// told by them.
func (m mention) agent() bool { return m.voice != user && m.voice != stay && !m.user }

// span is a time an agent was at work, or one of its commands ran.
type span struct {
	from, to int64
	works    [workCount]bool
	brings   bool  // it takes something from elsewhere, which may be the only one now
	idle     bool  // it only looks around, or reads
	failed   bool  // an error, a refusal, or no matching result
	wait     bool  // only waits for the preceding command
	complete bool  // an explicit task completion, not EOF, a gap or cancellation
	reviewTo int64 // confirmed tool result; -1 while unconfirmed, never used by cleanup
	by       int   // the session
}

// talk is what one session says, already matched against the trees.
type talk struct {
	turns, runs []span
	edits       []span // when it wrote to a file
	uses        []used
	last        int64
	names       []named
	orders      []order
	touches     []touch   // exact command arguments for review only
	shown       []showing // folders an agent named when it was done
	words       []remark  // what was said of films
	gifts       []showing // the same and films, unless they are what the work was made of
	home        string    // the first folder it worked in
	cut         bool      // the end is missing, and nobody knows what was said there
	err         error
}

type showing struct {
	n  *node
	in span
}

type named struct {
	n *node
	mention
}

// Session is one conversation of an agent on disk.
type Session struct {
	Path, Agent string
	Folder      string // where it was opened, if that is known
	Near        string // where those kept next to it were opened, in case it cannot be read
}

const lineLimit = 64 << 20

// readers take a line of a session apart, and say whether they could. For another
// agent one is needed that calls stamp, begin, says, run, back and end.
var readers = map[string]func(h *hearer, line []byte) bool{"codex": (*hearer).codex, "claudecode": (*hearer).claude, "dsh": (*hearer).dsh}

// Hears says that the sessions of an agent can be read.
func Hears(agent string) bool { return readers[agent] != nil }

// trees lists the projects a session named something of.
func (t *talk) trees(w *woods) (out []*tree) {
	for _, m := range t.names {
		if in := w.tree(m.n); in != nil && !slices.Contains(out, in) {
			out = append(out, in)
		}
	}
	return out
}

func listen(ctx context.Context, id int, s Session, w *woods) (t talk) {
	defer Caught(&t.err)
	understand := readers[s.Agent]
	if understand == nil {
		return talk{err: errors.New("nobody can read " + s.Agent)}
	}
	f, err := os.Open(s.Path)
	if err != nil {
		return talk{err: err}
	}
	defer f.Close()
	r, done, err := scan.RecordReader(f)
	if err != nil {
		return talk{err: err}
	}
	defer done()
	h := hearer{ctx: ctx, t: &t, id: id, woods: w, cwd: s.Folder, open: map[string]int{}}
	if n := w.at(s.Folder); n != nil {
		h.home = w.tree(n)
	} else if s.Folder != "" {
		// What it calls temp is not the temp here.
		h.home = &tree{low: strings.ToLower(filepath.ToSlash(s.Folder)) + "/", top: &node{dir: true}}
	}
	// What a helper is asked to do, another agent wrote.
	h.person = !strings.Contains(strings.ToLower(s.Path), `\subagents\`) && !strings.HasPrefix(filepath.Base(s.Path), "agent-")
	lines := bufio.NewReaderSize(r, 256<<10)
	var line []byte
	for long := false; ; {
		part, e := lines.ReadSlice('\n')
		if long = long || len(line)+len(part) > lineLimit; !long {
			line = append(line, part...)
		}
		if ctx.Err() != nil {
			t.err = ctx.Err()
			return t
		}
		if e == bufio.ErrBufferFull {
			continue
		}
		known := false
		if whole := bytes.TrimSpace(line); len(whole) == 0 {
			known = true
		} else if !long && whole[0] == '{' && whole[len(whole)-1] == '}' {
			known = understand(&h, line)
		}
		if !known {
			h.broken(line)
		}
		if t.home == "" {
			t.home = h.cwd
		}
		if t.err != nil {
			return t
		}
		line, long = line[:0], false
		// One that is packed as it is written may end in the middle.
		if t.cut = e == io.ErrUnexpectedEOF && s.Agent == "dsh"; t.cut || e == io.EOF {
			break
		}
		if e != nil {
			t.err = e
			return t
		}
	}
	h.rest()
	for _, i := range h.open {
		t.runs[i].failed = true
	}
	for i := range t.runs {
		if t.runs[i].wait && (i == 0 || t.runs[i-1].failed) {
			t.runs[i].failed = true
		}
	}
	for i, m := range t.names {
		if m.voice == stay && m.n.parent == nil {
			// "Delete nothing" holds for as long as they work on it.
			t.names[i].at = max(m.at, t.last)
		}
	}
	if t.err = ctx.Err(); t.err != nil {
		return t
	}
	return t
}

// broken hears a line that was cut off, or that two programs wrote into. Who
// said it is not known, so what must stay is taken for the word of the user.
func (h *hearer) broken(line []byte) {
	defer func(alone bool) { h.alone = alone }(h.alone)
	h.alone = true // nor that anyone was there
	// Where the power went off, much of it is often nothing but zeros.
	low := strings.ToLower(raw.Replace(string(coded_.ReplaceAll(bytes.ReplaceAll(line, []byte{0}, nil), nil))))
	for low != "" && h.ctx.Err() == nil {
		cut := len(low)
		if cut > pieceSize {
			if cut = strings.LastIndexAny(low[:pieceSize], " \n") + 1; cut == 0 {
				cut = pieceSize
			}
		}
		h.words(user, low[:cut])
		low = low[cut:]
	}
}

// pieceSize is how much of a damaged line is heard at once. Nobody says more
// without a stop, and all of it at once would take long.
const pieceSize = 16 << 10

// coded_ is a picture or a program as text. Nobody says that.
var coded_ = compile(`[A-Za-z0-9+/=_\-]{1000,}`)

var raw = strings.NewReplacer(`\\`, `\`, `\n`, "\n", `\r`, "", `\t`, " ", `\"`, `"`)

// read fills v from a line, and says whether it is one. A field of another type
// than expected is left out.
func read(line []byte, v any) bool { return json.Unmarshal(line, v) == nil || json.Valid(line) }

type hearer struct {
	ctx     context.Context
	t       *talk
	id      int
	person  bool // it is the user who asks
	alone   bool // but not by hand: nobody has to be there
	woods   *woods
	home    *tree   // where the agent was started. Outside of all, it is a tree of its own
	guest   []*tree // others, where it made something
	after   handover
	offered handover          // the one before, which the user answered
	seen    map[saying]int    // where in names something is that is said again and again
	wiped   map[string]string // commands that delete, by id
	struck  string            // those of this turn
	cwd     string
	open    map[string]int  // commands that have not come back, by id
	pending map[int]int     // Codex process session -> original run, local to this conversation
	polls   map[string]int  // write_stdin call -> process session
	wrapped map[string]bool // a single process result in a Codex exec block
	last    string          // what the agent said, if it did nothing since
	lastAt  int64
	said    int  // the words before this turn
	wants   bool // the user spoke of takes, and may have asked for them
	offers  bool // the agent ended with the offer to cut another one
	asked   bool // it ended with a question, about no film, and not whether something may go
	turn    int64
	now     int64
	was     int64 // the line before

	// Of dsh, by the id of the call: what it asked the user, and what waits for a yes.
	questions map[string]map[string]string
	approvals map[string]string
	presents  string // the files it hands over at the end of this turn
}

const (
	// An agent that wrote nothing for so long was not at work, unless a command
	// of its own ran. A command may also have waited for a yes.
	pause    = 3600
	overlong = 12 * 3600
)

func (h *hearer) stamp(at time.Time) {
	if at.IsZero() {
		return
	}
	h.was, h.now = h.now, at.Unix()
	h.t.last = max(h.t.last, h.now)
	if gap := h.now - h.was; h.turn > 0 && (gap > overlong || gap > pause && len(h.open) == 0) {
		h.end(h.was + min(gap, pause))
		h.turn = h.now
	}
}

// begin starts a turn with what the user says. The one before was over with
// the last line of the agent: what came in between, somebody else put there.
func (h *hearer) begin() {
	h.handOver()
	h.end(h.was)
	h.turn = h.now
}

func (h *hearer) end(at int64) {
	if h.turn > 0 && at >= h.turn {
		h.t.turns = append(h.t.turns, span{from: h.turn, to: at, by: h.id})
	}
	for ; h.said < len(h.t.words); h.said++ {
		w := &h.t.words[h.said]
		w.to = max(w.to, at)
	}
	h.turn = 0
}

func (h *hearer) rest() {
	h.handOver()
	h.end(h.now)
}

func (h *hearer) complete() {
	before := len(h.t.turns)
	h.end(h.now)
	if len(h.t.turns) != before {
		h.t.turns[before].complete = true
	}
}

// says hears an agent at work. If it does nothing more before the user speaks
// again, that was how it handed over: not every session marks that.
func (h *hearer) says(low string) {
	so := h.last
	h.words(told, low)
	h.last, h.lastAt = so+"\n"+low, h.now
}

func (h *hearer) handOver() {
	if low := h.last; low != "" {
		now := h.now
		h.now = h.lastAt
		h.words(final, low)
		h.now = now
	}
	h.last = ""
}

func (h *hearer) run(id, text, cwd string, code bool) {
	h.last = ""
	low := strings.ToLower(text)
	keeps := keepsWork.MatchString(low)
	low = omits.ReplaceAllString(spoken.ReplaceAllString(low, " "), " ")
	h.latest(func(w *remark) { w.looked, w.took.tidies = true, w.took.tidies || weighs.MatchString(low) })
	w := worksOf(low)
	h.open[id] = len(h.t.runs)
	plain := unwrap(low)
	looking := glance(plain)
	h.t.runs = append(h.t.runs, span{from: h.now, to: h.now, works: w, brings: fetchesOwn.MatchString(low), idle: looking && !keeps, by: h.id})
	// Expansion rarely changes a command. Reuse the shell and pipeline
	// analysis unless a variable actually changed the text.
	if expanded := expand(low); expanded != low {
		low = expanded
		plain = unwrap(low)
		looking = glance(plain)
	}
	if wipes.MatchString(low) {
		if h.wiped == nil {
			h.wiped = map[string]string{}
		}
		h.wiped[id] = low
		h.struck += low + "\n"
		h.latest(func(w *remark) { w.tidies = w.tidies || w.clears })
	}
	first := len(h.t.names)
	h.hear(command, low, cwd, code, w)
	readOnly := !code && inventory(plain)
	if readOnly {
		h.markInspection(first)
	} else if !code && !strings.ContainsAny(low, ";&|><()`") {
		args := strings.Fields(low)
		if len(args) > 2 {
			exe := strings.TrimSuffix(filepath.Base(args[0]), ".exe")
			if src := invocation(exe, args); src != "" {
				for i := first; i < len(h.t.names); i++ {
					m := &h.t.names[i]
					if m.voice == command && runs(m.n) && !strings.EqualFold(filepath.Base(src), m.n.name) {
						m.argument = true
					}
				}
			}
		}
	}
	if !code {
		h.reviewTouches(h.t.names[first:], low)
	}
	if looking {
		return
	}
	low = plain
	heard := h.t.names[first:]
	if !code {
		h.outputs(len(h.t.runs)-1, text, cmp.Or(cwd, h.cwd))
	}
	if rest := busily(low); len(rest) < len(low) {
		low, heard = rest, nil
		h.woods.find(low, cmp.Or(cwd, h.cwd), code, func(n *node, exact bool) {
			heard = append(heard, named{n, mention{voice: command, exact: exact}})
		}, h.into(low, cwd)...)
	}
	h.orders(len(h.t.runs)-1, low, cmp.Or(cwd, h.cwd), code)
	start := len(h.t.uses)
	h.uses(low, cwd, code, heard)
	// Keep the cleanup model's conservative use signals unchanged.
	if readOnly {
		for i := start; i < len(h.t.uses); i++ {
			h.t.uses[i].inspection = true
		}
	}
}

func (h *hearer) markInspection(first int) {
	for i := first; i < len(h.t.names); i++ {
		if h.t.names[i].voice == command {
			h.t.names[i].inspection = true
		}
	}
}

// into is the folder a command goes to before it does the rest. A name that is
// found there is not meant to be that of a file elsewhere. With more than one of
// them nobody can tell which it is.
func (h *hearer) into(low, cwd string) []*node {
	to, from := entered(low), h.woods.at(cmp.Or(cwd, h.cwd))
	if len(to) != 1 || from == nil {
		return nil
	}
	if n, rest := from.follow(slashes(to[0], false)); rest == "" {
		return []*node{n}
	}
	return nil
}

// edited notes that the agent changed a file.
func (h *hearer) edited() {
	h.latest(func(w *remark) { w.looked = true })
	h.t.edits = append(h.t.edits, span{from: h.now, to: h.now, by: h.id})
}

// spoken is the message of a commit, which names things and uses none.
var spoken = compile(`\bcommit\b[^\n;|&"']*?\s(?:-[a-z]*m|--message)[ =]*(?:\\"(?:[^\\]|\\[^"])*\\"|"(?:[^"\\]|\\.)*"|'[^']*')`)

// writes hears what an agent writes into a file.
func (h *hearer) writes(low string) {
	first := len(h.t.names)
	h.words(script, low)
	h.uses(low, "", false, h.t.names[first:])
}

// waits hears an agent that waits for a command. It still runs behind this.
func (h *hearer) waits(id string) {
	h.open[id] = len(h.t.runs)
	var w [workCount]bool
	if n := len(h.t.runs); n > 0 {
		w = h.t.runs[n-1].works
	}
	h.t.runs = append(h.t.runs, span{from: h.now, to: h.now, works: w, by: h.id, wait: true})
	h.again()
}

// file hears a tool that is given the path of one file, and says whether it was.
func (h *hearer) file(tool string, input map[string]any) bool {
	name, _ := input["file_path"].(string)
	if name == "" {
		return false
	}
	if tool = strings.ToLower(tool); tool == "read" || tool == "read_image" {
		if k := kindOf(name); k == media || k == picture {
			h.useOf(name)
		}
		first := len(h.t.names)
		h.words(command, strings.ToLower(name))
		if tool == "read" && kindOf(name) != media && kindOf(name) != picture {
			h.markInspection(first)
		}
	} else {
		h.edited()
		h.words(wrote, strings.ToLower(name))
	}
	for _, key := range []string{"content", "new_string"} {
		if body, _ := input[key].(string); body != "" {
			h.writes(strings.ToLower(body))
		}
	}
	return true
}

func (h *hearer) back(id string, failed bool) {
	if n, ok := h.open[id]; ok {
		h.t.runs[n].failed = h.t.runs[n].failed || failed
		h.t.runs[n].to = max(h.t.runs[n].to, min(h.now, h.t.runs[n].from+overlong))
		delete(h.open, id)
	}
}

// words hears what is no command.
func (h *hearer) words(v voice, low string) { h.hear(v, low, "", false, [workCount]bool{}) }

// hear notes the places a text names, and if somebody says it, what of them is to
// stay, was handed over, or is said of films.
func (h *hearer) hear(v voice, low, cwd string, code bool, w [workCount]bool) {
	if cwd == "" {
		cwd = h.cwd
	}
	first := len(h.t.names)
	var starts []*node
	if v == command {
		starts = h.into(low, cwd)
	}
	here := h.woods.find(low, cwd, code, func(n *node, exact bool) {
		h.t.names = append(h.t.names, named{n, mention{voice: v, at: h.now, session: h.id, works: w, exact: exact, plain: v == user && h.person}})
		if v == command && exact && n.parent != nil && n.born >= h.now-slack && n.born <= h.now+600 {
			if t := h.woods.tree(n); t != h.home && !slices.Contains(h.guest, t) {
				h.guest = append(h.guest, t)
			}
		}
	}, starts...)
	if v == script {
		h.orders(-1, low, cwd, code)
	}
	switch v {
	case command, script:
		h.registered(low, cwd, code)
	case told, final, user:
		h.last = ""
		named, lost := len(h.t.names) > first, false
		said := claims(low, v)
		for _, home := range h.homes() {
			here := here
			if home != nil && home != h.home {
				here = append(slices.Clone(here), home.top)
			}
			if v != told && h.person {
				named = h.shares(v, low, here, home) || named
			}
			lost = h.claimed(v, said, here, home) || lost
		}
		h.films(v, low)
		if v == user && !h.answer(low, !named) && lost {
			h.stayHere()
		}
	}
	if v == final {
		h.leaves(low, here, h.t.names[first:])
	}
}

// registered notes what something outside of the project is told of. It stands
// next to the word for that.
func (h *hearer) registered(low, cwd string, code bool) {
	for _, at := range registers.FindAllStringIndex(low, 20) {
		h.woods.find(low[max(0, at[0]-200):min(len(low), at[1]+300)], cwd, code, func(n *node, exact bool) {
			if exact {
				h.note(n, mention{voice: stay, exact: true, plain: true})
			}
		})
	}
}

// shares notes what one of them told the other of: both know it, and whatever was
// said about it, nobody forgot it there. It says whether there was anything.
func (h *hearer) shares(v voice, low string, here []*node, home *tree) (any bool) {
	means := func(text string, found func(n *node)) {
		h.woods.meant(text, here, home, func(n *node) {
			if v == user || plainly(n, text) {
				found(n)
			}
		})
	}
	means(low, func(n *node) {
		any = true
		if v == final && n.dir {
			h.t.shown = append(h.t.shown, showing{n, span{from: cmp.Or(h.turn, h.now), to: h.now}})
		}
		// "Call the folder handoff" is about the folder, and "film the host page" is not.
		h.note(n, mention{voice: shared, exact: v == user && inThere(low, strings.ToLower(n.name)), plain: v == user, user: v == user})
	})
	if v == final {
		h.gave(low, here, home)
	}
	for _, line := range strings.Split(low, "\n") {
		for _, s := range sentences(line) {
			if v == final && delivers.MatchString(s) || v == user && userPut.MatchString(s) {
				// "The film is in temp" does not say which of the files there it is.
				means(s, func(n *node) { h.note(n, mention{voice: shared, exact: true, plain: v == user, user: v == user}) })
			}
		}
	}
	return any
}

// claimed notes what is to stay by these words. It says whether something is that
// nobody can tell.
func (h *hearer) claimed(v voice, said []claim, here []*node, home *tree) (lost bool) {
	person := v == user && h.person
	for _, c := range said {
		if h.ctx.Err() != nil {
			return false
		}
		places, words := h.woods.about(c, here, home, v)
		lost = lost || len(places) == 0 && c.firm && h.home != nil && !home.elsewhere(c.parts[0])
		for _, n := range places {
			h.note(n, mention{voice: stay, exact: !c.whole, plain: person || h.woods.spelled(n, words), user: person, kept: c.kept, future: c.future})
		}
	}
	return lost
}

// stayHere keeps all of the project they talk in, as what has no name is there. If
// nobody looks through that one, it is where the agent worked.
func (h *hearer) stayHere() {
	h.stay([]*node{h.home.top})
	if h.woods.tree(h.home.top) == nil {
		for _, t := range h.guest {
			h.stay([]*node{t.top})
		}
	}
}

// leaves remembers what an agent handed over with these words, and what it said may
// go or asked about, as the user may answer to that.
func (h *hearer) leaves(low string, here []*node, names []named) {
	h.spared()
	h.after = handover{names: slices.Clone(names), text: low, at: h.now}
	h.latest(func(w *remark) { h.after.asks = w.tidies || w.clears }) // what takes room may go
	number := ""                                                      // of the item a line belongs to
	for _, line := range strings.Split(low, "\n") {
		if m := numbered.FindStringSubmatch(line); m != nil {
			number = m[1]
		}
		if number != "" {
			h.meant(line, here, func(n *node) { h.after.item(number, n) })
		}
		for _, s := range sentences(line) {
			if asking.MatchString(s) && (question.MatchString(s) || mayGo.MatchString(s)) {
				h.after.asks, h.after.offers = true, h.after.offers || question.MatchString(s)
				h.meant(s, here, func(n *node) { h.after.about = append(h.after.about, n) })
			}
		}
	}
}

// gave notes the folders and films an agent hands over in its last message, line
// by line, as other lines are about what a film was made of.
func (h *hearer) gave(low string, here []*node, home *tree) {
	lines := strings.Split(low, "\n")
	all := len(low) > 20_000 || len(lines) > 400
	if all {
		lines = []string{low} // it takes too long to tell, so all that it names counts
	}
	goes := false
	for _, line := range lines {
		// A list of what may go hands nothing over. What a film was made of is not
		// for the user either, unless they asked for it, nor is what git passes over.
		goes = goes || mayGo.MatchString(line)
		if !all && (!h.wants && material.MatchString(paths.ReplaceAllString(line, " ")) || goes && !delivers.MatchString(line) || ignored.MatchString(line)) {
			continue
		}
		named := map[*node]bool{}
		h.woods.meant(line, here, home, func(n *node) { named[n] = true })
		files := false          // it says where a film is, and "host guide" is no folder called host
		way := map[*node]bool{} // the way to a picture is not about the folders on it
		for n := range named {
			files = files || kindOf(n.name) == media
			for d := n.parent; d != nil && !way[d]; d = d.parent {
				way[d] = true
			}
		}
		for n := range named {
			if !all && (way[n] || files && aWord.MatchString(n.name) && !inThere(line, strings.ToLower(n.name))) {
				continue
			}
			if (n.dir || asked(n, line)) && plainly(n, line) {
				h.t.gifts = append(h.t.gifts, showing{n, span{to: h.now, by: h.id}})
			}
		}
	}
}

// ignored is what git passes over.
var ignored = compile(`gitignore|忽略|\bignor(?:e|es|ed|ing)\b`)

// asked says that a file is of a kind people ask for. A picture that is shown in
// the message was seen there.
func asked(n *node, line string) bool {
	switch kindOf(n.name) {
	case media:
		return true
	case picture, office, archive, model:
		return !strings.Contains(line, "![")
	}
	return false
}

// homes are the projects a short name may be in.
func (h *hearer) homes() []*tree { return append([]*tree{h.home}, h.guest...) }

// meant looks for a name in all of them.
func (h *hearer) meant(low string, here []*node, found func(n *node)) {
	for _, home := range h.homes() {
		if home != nil && home != h.home {
			here = append(slices.Clone(here), home.top)
		}
		h.woods.meant(low, here, home, found)
	}
}

// registers says that something outside of the project is told where things are:
// a shortcut, a task, the registry, the environment or another agent.
var registers = compile(`
	jianying|剪映|capcut|com\.lveditor|createshortcut|\.lnk\b|schtasks|scheduledtask|\breg(?:\.exe)? +add\b
	|currentversion\\+run|\bsetx\b|setenvironmentvariable|\bmcp +add\b|new-service|\bsc(?:\.exe)? +create\b
	|\bnssm\b|mklink|symboliclink|-itemtype +junction|\bln +-s
`)

// userPut says that the user put something there.
var userPut = compile(`
	放(?:到|在|进|了|好)|拖(?:到|进)|丢(?:到|进)|拷(?:到|进|了)|存(?:到|在|进)|传(?:到|了)|我的
	|\b(?:put|copied|dropped|uploaded|placed|my)\b
`)

// delivers says that a sentence of an agent tells where the work is.
var delivers = compile(`
	成片|成品|最终|定稿|交付|(?:结果|输出|保存|导出|生成|放|存)(?:在|到|于)|(?:^|[，,：:是都就 ])在 ?["“\x60]
	|做好|\b(?:final|finished|deliver\w*|results?|outputs?|exported|saved|ready|done
		|(?:is|are|it['’]s) (?:in|at|under))\b
`)

// material says that a line of an agent is about what a film is made of. The
// name of a folder does not: "the videos are in temp/takes" hands them over.
var material = compile(`
	原始(?:素材|录|视频|文件|片|画面|数据)|素材|原片|分段|分镜|片段|单[帧段]|逐帧|序列帧|中间|试[录拍]
	|\b(?:raw|takes?|footage|segments?|source|frames?|intermediates?|unedited|originals?)\b
`)

var paths = compile("`[^`\n]*`" + `|\]\([^)\n]*\)|[^\s，。、：:；;（(]*[\\/][^\s，。、；;）)]*`)

// saying is one thing said of one place.
type saying struct {
	n                 *node
	voice             voice
	exact, user, kept bool
}

// note adds a mention, made now. When the same was said before, only the time changes.
func (h *hearer) note(n *node, m mention) {
	m.at, m.session = h.now, h.id
	key := saying{n, m.voice, m.exact, m.user, m.kept}
	if i, ok := h.seen[key]; ok {
		h.t.names[i].at = max(h.t.names[i].at, m.at)
		h.t.names[i].plain = h.t.names[i].plain || m.plain
		h.t.names[i].future = h.t.names[i].future || m.future
		return
	}
	if h.seen == nil {
		h.seen = map[saying]int{}
	}
	h.seen[key] = len(h.t.names)
	h.t.names = append(h.t.names, named{n, m})
}

// handover is what an agent said last, for the user to answer.
type handover struct {
	text   string
	at     int64
	names  []named
	about  []*node            // what it said may go, or asked about
	items  map[string][]*node // what it named in a list, by the number there
	asks   bool               // whether something may go
	offers bool               // it asked whether to delete something
}

// spared notes what an agent had asked about, whether to delete it, and what it had
// said may go if it went on to delete something else of that list. That is still
// there, so whatever the user said, it was no yes.
func (h *hearer) spared() {
	o, struck := h.offered, h.struck
	h.offered, h.struck = handover{}, ""
	if !o.offers && (len(o.about) == 0 || !slices.ContainsFunc(strings.Fields(struck), func(w string) bool {
		w = strings.Trim(w, "\"'`./\\,;")
		return len(w) > 3 && strings.Contains(o.text, w)
	})) {
		return
	}
	list := o.about
	if len(list) == 0 { // "shall I delete them?"
		for _, m := range o.names {
			list = append(list, m.n)
		}
	}
	for _, n := range list {
		if n.first < o.at { // it was not made anew
			h.note(n, mention{voice: stay, exact: true, user: true, kept: true})
		}
	}
}

// item notes what the agent named under a number.
func (o *handover) item(number string, n *node) {
	if o.items == nil {
		o.items = map[string][]*node{}
	}
	o.items[number] = append(o.items[number], n)
}

var (
	numbered = compile(`^\s*(?:[-*|] *)?\**(\d{1,2})\** *[.)、）:：|]`)
	counted  = compile(`\d+|第[一二三四五六七八九]|\b(?:first|second|third|fourth|fifth)\b`)
	ordinals = strings.Fields("一 二 三 四 五 六 七 八 九 first second third fourth fifth")
	agrees   = compile(`删|清|扔|可以|行|好|随便|\b(?:ok|okay|yes|sure|go|fine|delete|remove|drop)\b`)
	denies   = compile(`不行|不可以|不要|\b(?:no|not)\b`)
	question = compile(`[?？吗]|要不要|[行好对]不[行好对]|可不可以|需不需要|是否|需要我|\b(?:shall|should|want me|would you like|do you want)\b`)
	// "Do not delete it", without a name.
	thatStays = compile(`还要[看留]|还没[看用]完|\bkeep (?:it|them|this|that|those|these)\b|\bstill need|` + staying)
)

// answer takes what the user says for an answer to the agent. It need not name
// the places again. It returns whether that says of something that it must stay.
func (h *hearer) answer(low string, unnamed bool) (said bool) {
	last := h.after
	h.after, h.offered = handover{}, last
	low = which.ReplaceAllString(simple.Replace(low), "，")
	if declined(low) {
		h.stay(last.about)
		said = len(last.about) > 0
	}
	if unnamed && utf8.RuneCountInString(low) <= short && (forbids(low) && asking.MatchString(low) || thatStays.MatchString(low)) {
		for _, m := range last.names {
			h.stay([]*node{m.n})
			said = true
		}
	}
	if !last.asks {
		return said
	}
	low = strings.ReplaceAll(low, "要不要", "") // a question, or whatever they like
	// Something of the list is to stay, and no number says which.
	if (forbids(low) || denies.MatchString(low)) && !counted.MatchString(low) {
		for _, m := range last.names {
			h.stay([]*node{m.n})
			said = true
		}
	}
	// "1、3 删，2 等我看完": what nobody says yes to stays.
	for _, s := range sentences(low) {
		for _, c := range clauses(s) {
			if agrees.MatchString(c) && !forbids(c) && !keeps.MatchString(c) && !denies.MatchString(c) && !except.MatchString(s) {
				continue
			}
			for _, d := range counted.FindAllString(c, 20) {
				if at := slices.Index(ordinals, strings.TrimPrefix(d, "第")); at >= 0 {
					d = strconv.Itoa(at%9 + 1)
				}
				if list := last.items[d]; len(list) > 0 {
					h.stay(list)
					said = true
				}
			}
		}
	}
	return said
}

// stay notes that the user wants some places to stay.
func (h *hearer) stay(list []*node) {
	for _, n := range list {
		h.note(n, mention{voice: stay, exact: true, plain: h.person, user: h.person})
	}
}

// wipes says that a command deletes something.
var wipes = compile(`\b(?:rm|del|erase|rmdir|rd|unlink|rmtree)\b|remove-item|clear-content|clear-recyclebin|\.delete\(`)

// refused is a command the user did not allow. What it would have deleted, they
// want to keep.
func (h *hearer) refused(id string) {
	if n, ok := h.open[id]; ok {
		h.t.runs[n].failed = true
	}
	if text := h.wiped[id]; text != "" {
		var list []*node
		add := func(n *node) { list = append(list, n) }
		here := h.woods.find(text, h.cwd, false, func(n *node, exact bool) { add(n) })
		h.meant(text, here, add) // a name may be short
		h.stay(list)
	}
}

// codex hears a line, and says whether it could be read.
func (h *hearer) codex(line []byte) bool {
	// Most lines are measurements and repeat what others say.
	if !bytes.Contains(line, []byte(`"response_item"`)) && !bytes.Contains(line, []byte(`"session_meta"`)) && !bytes.Contains(line, []byte(`"task_`)) && !bytes.Contains(line, []byte(`"turn_`)) {
		return true
	}
	var e struct {
		Timestamp time.Time
		Type      string
		Payload   struct {
			Type, Role, Name, Input, Arguments string
			Cwd                                string
			Source                             json.RawMessage
			CallID                             string `json:"call_id"`
			Last                               string `json:"last_agent_message"`
			Content                            []struct{ Text string }
			Output                             json.RawMessage
		}
	}
	if !read(line, &e) {
		return false
	}
	h.stamp(e.Timestamp)
	p := e.Payload
	if e.Type == "turn_context" && p.Cwd != "" {
		h.cwd = p.Cwd
	}
	if e.Type == "session_meta" {
		// Another agent asks a helper, and a program what runs without anybody.
		h.person = h.person && !bytes.Contains(p.Source, []byte(`"subagent"`))
		h.alone = h.alone || bytes.Equal(p.Source, []byte(`"exec"`))
		return true
	}
	switch e.Type + "/" + p.Type {
	case "event_msg/task_started":
		h.begin()
	case "event_msg/task_complete":
		if p.Last != "" {
			h.words(final, strings.ToLower(p.Last))
		}
		h.handOver()
		h.complete()
	case "event_msg/turn_aborted":
		h.end(h.now)
	case "response_item/message":
		var b strings.Builder
		for _, c := range p.Content {
			if p.Role == "user" {
				c.Text = typed(c.Text)
			}
			b.WriteString(c.Text)
			b.WriteByte('\n')
		}
		if text := strings.ToLower(b.String()); p.Role == "assistant" {
			h.says(text)
		} else if p.Role == "user" && strings.TrimSpace(text) != "" {
			h.handOver()
			h.words(user, text)
		} else if p.Role == "user" && bytes.Contains(line, []byte(`"input_image"`)) {
			h.present()
		}
	case "response_item/custom_tool_call":
		if p.Name == "apply_patch" {
			h.patch(p.Input)
			return true
		}
		h.run(p.CallID, p.Input, "", true)
		if p.Name == "exec" {
			h.watchWrapper(p.CallID, p.Input)
			if cmd, dir := scan.LiteralCommand(p.Input); cmd != "" {
				// Resolve only the command itself, never paths in wrapper
				// options or comments, and respect its working directory.
				low, cwd := expand(strings.ToLower(cmd)), cmp.Or(dir, h.cwd)
				var args []named
				h.woods.find(low, cwd, false, func(n *node, exact bool) {
					args = append(args, named{n, mention{voice: command, exact: exact}})
				}, h.into(low, cwd)...)
				h.reviewTouches(args, low)
				// A display wrapper can itself succeed without yielding a
				// process result. Wait for the exit header or tool envelope.
				if strings.HasPrefix(strings.TrimSpace(p.Input), "text") {
					h.t.runs[len(h.t.runs)-1].reviewTo = -1
				}
				h.destinations(len(h.t.runs)-1, cmd, cmp.Or(dir, h.cwd), true)
			}
		}
		if strings.Contains(p.Input, "*** Add File: ") || strings.Contains(p.Input, "*** Update File: ") {
			h.patch(strings.NewReplacer(`\r`, "", `\n`, "\n", `\\`, `\`).Replace(p.Input))
			if p.Name == "exec" && h.wrapped[p.CallID] {
				for line := range strings.Lines(scan.PatchBeforeCommand(p.Input)) {
					if name, ok := strings.CutPrefix(line, "*** Add File: "); ok {
						h.woods.find(strings.ToLower(strings.TrimSpace(name)), h.cwd, false, func(n *node, exact bool) {
							if exact && !n.dir && kindOf(n.name) == source {
								h.t.touches = append(h.t.touches, touch{n, h.open[p.CallID], false})
							}
						})
					}
				}
			}
		}
	case "response_item/function_call":
		var a struct {
			Cmd, Command any
			Workdir      string
		}
		if p.Name == "sleep" || p.Name == "write_stdin" || p.Name == "wait" {
			if p.Name == "write_stdin" && len(h.pending) > 0 {
				var poll struct {
					ID int `json:"session_id"`
				}
				if json.Unmarshal([]byte(p.Arguments), &poll) == nil && poll.ID > 0 {
					if h.polls == nil {
						h.polls = map[string]int{}
					}
					h.polls[p.CallID] = poll.ID
				}
			}
			h.waits(p.CallID)
			return true
		}
		if json.Unmarshal([]byte(p.Arguments), &a) == nil {
			if a.Cmd == nil && a.Command == nil {
				h.tool(p.Name, arguments(p.Arguments))
			}
			h.run(p.CallID, flat(a.Cmd)+"\n"+flat(a.Command), a.Workdir, false)
		} else {
			h.run(p.CallID, p.Arguments, "", true)
		}
	case "response_item/custom_tool_call_output", "response_item/function_call_output":
		denied := bytes.Contains(p.Output, []byte("rejected by user")) || bytes.Contains(p.Output, []byte("aborted by user"))
		failed := denied || commandFailed(p.Output)
		h.processResult(p.CallID, p.Output, failed)
		h.back(p.CallID, failed)
		if denied {
			h.refused(p.CallID)
		}
	}
	return true
}

// Codex records either a text header or a JSON envelope, sometimes itself
// encoded as a string. Never take an exit code out of the command's stdout.
func commandFailed(raw json.RawMessage) bool {
	var text string
	if len(raw) > 0 && raw[0] == '"' && json.Unmarshal(raw, &text) == nil {
		for line := range strings.Lines(text) {
			line = strings.TrimSpace(line)
			if line == "Output:" {
				break
			}
			for _, prefix := range []string{"Process exited with code ", "Exit code: "} {
				if code, ok := strings.CutPrefix(line, prefix); ok {
					return code != "0"
				}
			}
		}
		raw = bytes.TrimSpace([]byte(text))
	}
	if len(raw) == 0 || raw[0] != '{' {
		return false
	}
	var result struct {
		Exit     int `json:"exit_code"`
		Metadata struct {
			Exit int `json:"exit_code"`
		}
	}
	return json.Unmarshal(raw, &result) != nil || result.Exit != 0 || result.Metadata.Exit != 0
}

// tagged is what a program puts into a message: the state of the computer, or
// where a picture was. The user may write in the same way, so these are only the
// ones that are known.
var tagged = compile(`
	(?s)^\s*<((?:task-|scheduled-|teammate-|agent-|cross-session-|channel-|user-prompt-|subagent[-_]
		|local-command-|command-|bash-|ide_|system-|environment_|turn_|app-|collaboration_|skills?_
		|plugins?_)[a-z_-]+|image|skill|external_browser_tabs|permissions)[^>]*>(?:.*?</([a-z_-]+)>)?
`)

// given is what the user wrote behind a command.
var given = compile(`(?s)<command-args>(.*?)</command-args>`)

// orders are what codex sends along out of AGENTS.md.
var orders = compile(`(?s)^\s*# AGENTS\.md instructions.*?</INSTRUCTIONS>`)

// ran is a command the user gave by hand.
var ran = compile(`(?s)<bash-input>(.*?)</bash-input>`)

// typed is a message without what a program put before it.
func typed(s string) string {
	s = given.ReplaceAllString(orders.ReplaceAllString(s, ""), "$1")
	if strings.HasPrefix(strings.TrimSpace(s), "[Request interrupted") {
		return ""
	}
	for {
		m := tagged.FindStringSubmatchIndex(s)
		if m == nil {
			return s
		}
		if end := "</" + s[m[2]:m[3]] + ">"; m[4] >= 0 && s[m[2]:m[3]] != s[m[4]:m[5]] {
			_, rest, ok := strings.Cut(s, end) // others are in there
			if !ok {
				return s
			}
			s = rest
			continue
		}
		s = s[m[1]:]
	}
}

func (h *hearer) patch(input string) {
	h.edited()
	h.writes(strings.ToLower(input))
	for _, line := range strings.Split(input, "\n") {
		for _, mark := range []string{"*** Add File: ", "*** Update File: ", "*** Move to: "} {
			if name, ok := strings.CutPrefix(strings.TrimSpace(line), mark); ok {
				h.words(wrote, strings.ToLower(name))
			}
		}
	}
}

func flat(v any) string {
	switch v := v.(type) {
	case string:
		return v
	case []any:
		var out []string
		for _, x := range v {
			out = append(out, flat(x))
		}
		return strings.Join(out, " ")
	}
	return ""
}

// claude does the same.
func (h *hearer) claude(line []byte) bool {
	queued := bytes.Contains(line, []byte(`"queue-operation"`))
	if !queued && !bytes.Contains(line, []byte(`"message"`)) {
		return true
	}
	var e struct {
		Timestamp time.Time
		Operation string
		Content   string
		Type, Cwd string
		IsMeta    bool
		Aside     bool   `json:"isSidechain"`
		Entry     string `json:"entrypoint"`
		Origin    json.RawMessage
		Summary   bool `json:"isCompactSummary"`
		Message   struct {
			Content json.RawMessage
			Stop    string `json:"stop_reason"`
		}
	}
	if !read(line, &e) {
		return false
	}
	if e.Type == "queue-operation" && e.Operation == "enqueue" && !strings.HasPrefix(strings.TrimSpace(e.Content), "<") {
		// What the user says while the agent is at work.
		// So does what repeats itself, with nobody there.
		h.stamp(e.Timestamp)
		was := h.alone
		h.alone = true
		h.words(user, strings.ToLower(e.Content))
		h.alone = was
	}
	if e.Type != "user" && e.Type != "assistant" {
		return true
	}
	h.stamp(e.Timestamp)
	if e.Cwd != "" {
		h.cwd = e.Cwd
	}
	if e.Summary {
		return true // it repeats what others said
	}
	h.alone = strings.HasPrefix(e.Entry, "sdk")
	if e.Type == "user" && (e.Aside || !human(e.Origin)) {
		defer func(person bool) { h.person = person }(h.person)
		h.person = false
	}
	var plain string
	if json.Unmarshal(e.Message.Content, &plain) == nil {
		if e.Type == "user" && !e.IsMeta {
			h.begin()
			h.typed(plain)
		}
		return true
	}
	var parts []struct {
		Type, Text, Name, ID string
		Use                  string `json:"tool_use_id"`
		Error                bool   `json:"is_error"`
		Content              json.RawMessage
		Input                map[string]any
	}
	if json.Unmarshal(e.Message.Content, &parts) != nil && len(parts) == 0 {
		return true
	}
	for _, p := range parts {
		switch p.Type {
		case "text":
			switch text := strings.ToLower(p.Text); {
			case e.Type == "user" && !e.IsMeta:
				h.begin()
				h.typed(p.Text)
			case e.Type == "assistant" && e.Message.Stop == "end_turn":
				h.words(final, text)
				h.complete()
			case e.Type == "assistant":
				h.says(text)
			}
		case "image":
			if e.Type == "user" && !e.IsMeta {
				h.present()
			}
		case "tool_use":
			h.last = ""
			h.latest(func(w *remark) { w.looked = true })
			if h.turn == 0 {
				h.turn = h.now
			}
			if h.file(p.Name, p.Input) {
				continue
			}
			// This is how an agent hands over to the one that sent it.
			if text, _ := p.Input["message"].(string); text != "" && p.Name == "SubagentHandback" {
				h.words(final, strings.ToLower(text))
				continue
			}
			if c, _ := p.Input["command"].(string); c != "" {
				h.run(p.ID, c, "", false)
			} else {
				h.tool(p.Name, p.Input)
			}
		case "tool_result":
			said, denied := replied(p.Content)
			h.back(p.Use, denied || p.Error)
			if denied {
				h.refused(p.Use)
			}
			if said != "" {
				h.words(user, strings.ToLower(said))
			}
			h.chosen(strings.ToLower(said))
		}
	}
	return true
}

// typed hears a message of the user. Programs send some in the same way, and
// these are no answer to anything.
func (h *hearer) typed(text string) {
	for _, m := range ran.FindAllStringSubmatch(text, 20) {
		h.useOf(m[1])
	}
	command := ran.MatchString(text) || strings.Contains(text, "<command-name>") && !inbuilt.MatchString(text)
	if text = typed(text); strings.TrimSpace(text) != "" {
		h.words(user, strings.ToLower(text))
	} else if command {
		h.present()
	}
}

// inbuilt are commands no agent hears of, and one that goes on by itself.
var inbuilt = compile(`
	<command-name>/?(?:clear|compact|model|config|exit|quit|resume|login|logout|cost|usage|status|mcp|help
	|context|effort|fast|loop)</command-name>
`)

// present notes that the user was there, and said nothing in words.
func (h *hearer) present() {
	if h.person && !h.alone {
		h.t.words = append(h.t.words, remark{span: span{from: h.now, to: h.now, by: h.id}, there: true})
	}
}

// human says that somebody typed a message, going by where it says it is from.
func human(origin json.RawMessage) bool {
	var o struct{ Kind string }
	return json.Unmarshal(origin, &o) != nil || o.Kind == "" || o.Kind == "human"
}

// picked is a question an agent asked, with what the user chose.
var picked = compile(`"([^"\n]+)" ?= ?"([^"\n]*)"`)

// chosen looks for a no to a question about deleting.
func (h *hearer) chosen(said string) {
	for _, m := range picked.FindAllStringSubmatch(said, 20) {
		if asking.MatchString(m[1]) && declined(m[2]) {
			var list []*node
			h.meant(m[1], h.around(), func(n *node) { list = append(list, n) })
			h.stay(list)
		}
	}
}

// around is where the agent works.
func (h *hearer) around() (list []*node) {
	if n := h.woods.at(h.cwd); n != nil {
		list = append(list, n)
	}
	return list
}

// replied is what the user wrote when asked for a yes, or for a choice. It
// comes back as what the tool said.
func replied(content json.RawMessage) (said string, denied bool) {
	var text string
	var parts []struct{ Text string }
	if json.Unmarshal(content, &text) != nil && json.Unmarshal(content, &parts) == nil {
		for _, p := range parts {
			text += p.Text + "\n"
		}
	}
	text = text[:min(len(text), 20000)]
	if strings.HasPrefix(text, "The user doesn't want") {
		_, said, _ = strings.Cut(text, "the user said:")
		return said, true
	}
	if head := text[:min(len(text), 200)]; strings.Contains(head, "answered your question") || strings.Contains(head, "questions have been answered") {
		return text, false
	}
	return "", false
}
