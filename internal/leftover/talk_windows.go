package leftover

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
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

var works = [workCount]*regexp.Regexp{
	fetch:   regexp.MustCompile(`curl|wget|invoke-webrequest|\biwr\b|invoke-restmethod|\birm\b|bitstransfer|git(\.exe)? +(-c +\S+ +)*clone|aria2|urlretrieve|requests\.get|urlopen|downloadfile|webclient|pip3?(\.exe)? +(install|download)|npm +(i|install|ci)\b|nuget|huggingface|\byt-dlp\b|gh +release`),
	unpack:  regexp.MustCompile(`expand-archive|\btar(\.exe)? +-?x|7z[a-z]*(\.exe)?['"]? +x|\bunzip\b|extracttodirectory|unrar|extractall|unpack_archive|nuget restore`),
	build:   regexp.MustCompile(`\bcmake\b|msbuild|\bcl(\.exe)? +/|\bninja\b|dotnet(\.exe)? +(build|publish|run|restore)|\bgo build|\bcargo\b|\bmake\b|\bgcc\b|\bg\+\+|\bcsc(\.exe)?\b|npm run build|unrealbuildtool|vcvars|\bclang`),
	render:  regexp.MustCompile(`ffmpeg|blender|playwright|screenshot|--headless|user-data-dir|msedge|chrome`),
	copying: regexp.MustCompile(`copy-item|robocopy|xcopy|\bcp +-|shutil\.copy|copytree`),
	packing: regexp.MustCompile(`compress-archive|7z[a-z]*(\.exe)?['"]? +a\b|\btar(\.exe)? +(-?[a-z]*c|--create)|\bzip(\.exe)? +-|make_archive|-m +zipfile +-c|zipfile[^\n]{0,80}['"]w['"]|writestr|createfromdirectory|makensis|\biscc\b|pyinstaller|electron-builder|npm +pack`),
}

// takes is a command that gets things from a phone or another computer, or moves
// them from another place.
var takes = regexp.MustCompile(`\badb\b[^\n]{0,200}\bpull\b|\b(?:scp|sftp|rsync|rclone|gphoto2?)\b|robocopy[^\n]{0,300}/mov|\b(?:mv|move|move-item)\b[^\n;&|]{0,200}(?:^|[\s"'=])(?:/(?:mnt/)?[a-z]/|[a-z]:[\\/])`)

func worksOf(text string) (out [workCount]bool) {
	for w := range works {
		out[w] = works[w].MatchString(text)
	}
	return out
}

type mention struct {
	voice   voice
	at      int64
	session int
	works   [workCount]bool
	exact   bool // the path in full, or from the folder the command ran in; what stays, with all in it
	plain   bool // what the user says, or what stays by its full path
	user    bool // what stays because the user said so
	kept    bool // what stays only because an agent told that it did not delete it
}

// span is a time an agent was at work, or one of its commands ran.
type span struct {
	from, to int64
	works    [workCount]bool
	brings   bool // it takes something from elsewhere, which may be the only one now
	idle     bool // it only looks around, or reads
	by       int  // the session
}

// talk is what one session says, already matched against the trees.
type talk struct {
	turns, runs []span
	edits       []span // when it wrote to a file
	uses        []used
	last        int64
	names       []named
	shown       []showing // folders an agent named when it was done
	spares      bool      // the user wants the takes of films kept
	words       []remark  // what was said of films
	gifts       []showing // the same and films, unless they are what the work was made of
	home        string    // the first folder it worked in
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
type Session struct{ Path, Agent, Folder string }

const lineLimit = 64 << 20

func listen(ctx context.Context, id int, s Session, w *woods) (t talk) {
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
			if s.Agent == "codex" {
				known = h.codex(line)
			} else {
				known = h.claude(line)
			}
		}
		if !known {
			h.broken(line)
		}
		if t.home == "" {
			t.home = h.cwd
		}
		line, long = line[:0], false
		if e == io.EOF {
			break
		}
		if e != nil {
			t.err = e
			return t
		}
	}
	h.rest()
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
	h.hear(user, strings.ToLower(raw.Replace(string(coded_.ReplaceAll(line, nil)))), "", false, [workCount]bool{})
}

// coded_ is a picture or a program as text. Nobody says that.
var coded_ = regexp.MustCompile(`[A-Za-z0-9+/=_\-]{1000,}`)

var raw = strings.NewReplacer(`\\`, `\`, `\n`, "\n", `\r`, "", `\t`, " ", `\"`, `"`)

// read fills v from a line, and says whether it is one. A field of another type
// than expected is left out.
func read(line []byte, v any) bool { return json.Unmarshal(line, v) == nil || json.Valid(line) }

type hearer struct {
	ctx    context.Context
	t      *talk
	id     int
	person bool // it is the user who asks
	alone  bool // but not by hand: nobody has to be there
	woods  *woods
	home   *tree   // where the agent was started. Outside of all, it is a tree of its own
	guest  []*tree // others, where it made something
	after  handover
	seen   map[saying]int    // where in names something is that is said again and again
	wiped  map[string]string // commands that delete, by id
	cwd    string
	open   map[string]int // commands that have not come back, by id
	last   string         // what the agent said, if it did nothing since
	lastAt int64
	said   int  // the words before this turn
	wants  bool // the user spoke of takes, and may have asked for them
	offers bool // the agent ended with the offer to cut another one
	turn   int64
	now    int64
	was    int64 // the line before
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

// says hears an agent at work. If it does nothing more before the user speaks
// again, that was how it handed over: not every session marks that.
func (h *hearer) says(low string) {
	so := h.last
	h.hear(told, low, "", false, [workCount]bool{})
	h.last, h.lastAt = so+"\n"+low, h.now
}

func (h *hearer) handOver() {
	if low := h.last; low != "" {
		now := h.now
		h.now = h.lastAt
		h.hear(final, low, "", false, [workCount]bool{})
		h.now = now
	}
	h.last = ""
}

func (h *hearer) run(id, text, cwd string, code bool) {
	h.last = ""
	h.latest(func(w *remark) { w.looked = true })
	low := spoken.ReplaceAllString(strings.ToLower(text), " ")
	w := worksOf(low)
	h.open[id] = len(h.t.runs)
	h.t.runs = append(h.t.runs, span{from: h.now, to: h.now, works: w, brings: takes.MatchString(low), idle: glance(unwrap(low)), by: h.id})
	low = expand(low)
	if wipes.MatchString(low) {
		if h.wiped == nil {
			h.wiped = map[string]string{}
		}
		h.wiped[id] = low
	}
	first := len(h.t.names)
	h.hear(command, low, cwd, code, w)
	if low = unwrap(low); glance(low) {
		return
	}
	heard := h.t.names[first:]
	if rest := busily(low); len(rest) < len(low) {
		low, heard = rest, nil
		h.woods.find(low, cmp.Or(cwd, h.cwd), code, func(n *node, exact bool) {
			heard = append(heard, named{n, mention{voice: command, exact: exact}})
		})
	}
	h.uses(low, cwd, code, heard)
}

// spoken is the message of a commit, which names things and uses none.
var spoken = regexp.MustCompile(`\bcommit\b[^\n;|&"']*?\s(?:-[a-z]*m|--message)[ =]*(?:\\"(?:[^\\]|\\[^"])*\\"|"(?:[^"\\]|\\.)*"|'[^']*')`)

// writes hears what an agent writes into a file.
func (h *hearer) writes(low string) {
	first := len(h.t.names)
	h.hear(script, low, "", false, [workCount]bool{})
	h.uses(low, "", false, h.t.names[first:])
}

func (h *hearer) back(id string) {
	if n, ok := h.open[id]; ok {
		h.t.runs[n].to = max(h.t.runs[n].to, min(h.now, h.t.runs[n].from+overlong))
		delete(h.open, id)
	}
}

func (h *hearer) hear(v voice, low, cwd string, code bool, w [workCount]bool) {
	if cwd == "" {
		cwd = h.cwd
	}
	person := v == user && h.person
	first := len(h.t.names)
	here := h.woods.find(low, cwd, code, func(n *node, exact bool) {
		h.t.names = append(h.t.names, named{n, mention{v, h.now, h.id, w, exact, person, false, false}})
		if v == command && exact && n.parent != nil && n.born >= h.now-slack && n.born <= h.now+600 {
			if t := h.woods.tree(n); t != h.home && !slices.Contains(h.guest, t) {
				h.guest = append(h.guest, t)
			}
		}
	})
	if v == command || v == script {
		for _, at := range registers.FindAllStringIndex(low, 20) {
			// What it is told of stands next to it.
			h.woods.find(low[max(0, at[0]-200):min(len(low), at[1]+300)], cwd, code, func(n *node, exact bool) {
				if exact {
					h.note(n, mention{stay, h.now, h.id, [workCount]bool{}, true, true, false, false})
				}
			})
		}
	}
	if v != told && v != final && v != user {
		return
	}
	h.last = ""
	unnamed := len(h.t.names) == first
	lost := false // something is to stay, and nobody can tell what
	for _, home := range h.homes() {
		here := here
		if home != nil && home != h.home {
			here = append(slices.Clone(here), home.top)
		}
		if v != told && h.person {
			// What one of them told the other of, both know. Whatever was said about
			// it, nobody forgot it there.
			h.woods.meant(low, here, home, func(n *node) {
				if v == user || plainly(n, low) {
					unnamed = false
					if v == final && n.dir {
						h.t.shown = append(h.t.shown, showing{n, span{from: cmp.Or(h.turn, h.now), to: h.now}})
					}
					h.note(n, mention{shared, h.now, h.id, [workCount]bool{}, false, person, person, false})
				}
			})
			if v == final {
				h.gave(low, here, home)
			}
			for _, line := range strings.Split(low, "\n") {
				for _, s := range sentences(line) {
					if v == final && delivers.MatchString(s) || v == user && brings.MatchString(s) {
						// "The film is in temp" does not say which of the files there it is.
						h.woods.meant(s, here, home, func(n *node) {
							if v == user || plainly(n, s) {
								h.note(n, mention{shared, h.now, h.id, [workCount]bool{}, true, person, person, false})
							}
						})
					}
				}
			}
		}
		for _, c := range claims(low, v) {
			if h.ctx.Err() != nil {
				return
			}
			places, words := h.woods.about(c, here, home, v)
			if len(places) == 0 && c.firm && h.home != nil && !home.elsewhere(c.parts[0]) {
				lost = true
			}
			for _, n := range places {
				h.note(n, mention{stay, h.now, h.id, [workCount]bool{}, !c.whole, person || h.woods.spelled(n, words), person, c.kept})
			}
		}
	}
	h.films(v, low)
	if v == user && !h.answer(low, unnamed) && lost {
		// What has no name is in the project they talk in. If nobody looks through
		// that one, it is where the agent worked.
		h.stay([]*node{h.home.top})
		if h.woods.tree(h.home.top) == nil {
			for _, t := range h.guest {
				h.stay([]*node{t.top})
			}
		}
	}
	if v != final {
		return
	}
	h.after = handover{names: slices.Clone(h.t.names[first:])}
	for _, line := range strings.Split(low, "\n") {
		for _, s := range sentences(line) {
			if asking.MatchString(s) && (question.MatchString(s) || mayGo.MatchString(s)) {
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
		if !all && (!h.wants && material.MatchString(paths.ReplaceAllString(line, " ")) || goes && !delivers.MatchString(line) || strings.Contains(line, "gitignore")) {
			continue
		}
		named := map[*node]bool{}
		h.woods.meant(line, here, home, func(n *node) { named[n] = true })
		way := map[*node]bool{} // the way to a picture is not about the folders on it
		for n := range named {
			for d := n.parent; d != nil && !way[d]; d = d.parent {
				way[d] = true
			}
		}
		for n := range named {
			if (all || !way[n]) && (n.dir || asked(n, line)) && plainly(n, line) {
				h.t.gifts = append(h.t.gifts, showing{n, span{to: h.now, by: h.id}})
			}
		}
	}
}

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
var registers = regexp.MustCompile(`jianying|剪映|capcut|com\.lveditor|createshortcut|\.lnk\b|schtasks|scheduledtask|\breg(?:\.exe)? +add\b|currentversion\\+run|\bsetx\b|setenvironmentvariable|\bmcp +add\b|new-service|\bsc(?:\.exe)? +create\b|\bnssm\b|mklink|symboliclink|-itemtype +junction|\bln +-s`)

// brings says that the user put something there.
var brings = regexp.MustCompile(`放(?:到|在|进|了|好)|拖(?:到|进)|丢(?:到|进)|拷(?:到|进|了)|存(?:到|在|进)|传(?:到|了)|我的|\b(?:put|copied|dropped|uploaded|placed|my)\b`)

// delivers says that a sentence of an agent tells where the work is.
var delivers = regexp.MustCompile(`成片|成品|最终|定稿|交付|(?:结果|输出|保存|导出|生成|放|存)(?:在|到|于)|(?:^|[，,：:是都就 ])在 ?["“\x60]|做好|\b(?:final|finished|deliver\w*|results?|outputs?|exported|saved|ready|done|(?:is|are|it['’]s) (?:in|at|under))\b`)

// material says that a line of an agent is about what a film is made of. The
// name of a folder does not: "the videos are in temp/takes" hands them over.
var material = regexp.MustCompile(`原始(?:素材|录|视频|文件|片|画面|数据)|素材|原片|分段|分镜|片段|单[帧段]|逐帧|序列帧|中间|试[录拍]|\b(?:raw|takes?|footage|segments?|source|frames?|intermediates?|unedited|originals?)\b`)

var paths = regexp.MustCompile("`[^`\n]*`" + `|\]\([^)\n]*\)|[^\s，。、：:；;（(]*[\\/][^\s，。、；;）)]*`)

// saying is one thing said of one place.
type saying struct {
	n                 *node
	voice             voice
	exact, user, kept bool
}

// note adds a mention. When the same was said before, only the time changes.
func (h *hearer) note(n *node, m mention) {
	key := saying{n, m.voice, m.exact, m.user, m.kept}
	if i, ok := h.seen[key]; ok {
		h.t.names[i].at = max(h.t.names[i].at, m.at)
		h.t.names[i].plain = h.t.names[i].plain || m.plain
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
	names []named
	about []*node // what it said may go, or asked about
}

var (
	question = regexp.MustCompile(`[?？吗]|要不要|需不需要|是否|需要我|\b(?:shall|should|want me|would you like|do you want)\b`)
	// "Do not delete it", without a name.
	thatStays = regexp.MustCompile(`留着|保留|先留|还要[用看留]|还有用|还没[看用]完|\bkeep (?:it|them|this|that|those|these)\b|\bstill need`)
)

// answer takes what the user says for an answer to the agent. It need not name
// the places again. It returns whether that says of something that it must stay.
func (h *hearer) answer(low string, unnamed bool) (said bool) {
	last := h.after
	h.after = handover{}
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
	return said
}

// stay notes that the user wants some places to stay.
func (h *hearer) stay(list []*node) {
	for _, n := range list {
		h.note(n, mention{stay, h.now, h.id, [workCount]bool{}, true, h.person, h.person, false})
	}
}

// wipes says that a command deletes something.
var wipes = regexp.MustCompile(`\b(?:rm|del|erase|rmdir|rd|unlink|rmtree)\b|remove-item|clear-content|clear-recyclebin|\.delete\(`)

// refused is a command the user did not allow. What it would have deleted, they
// want to keep.
func (h *hearer) refused(id string) {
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
	var none [workCount]bool
	switch e.Type + "/" + p.Type {
	case "event_msg/task_started":
		h.begin()
	case "event_msg/task_complete":
		if p.Last != "" {
			h.hear(final, strings.ToLower(p.Last), "", false, none)
		}
		h.handOver()
		h.end(h.now)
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
			h.hear(user, text, "", false, none)
		} else if p.Role == "user" && bytes.Contains(line, []byte(`"input_image"`)) {
			h.present()
		}
	case "response_item/custom_tool_call":
		if p.Name == "apply_patch" {
			h.patch(p.Input)
			return true
		}
		h.run(p.CallID, p.Input, "", true)
		if strings.Contains(p.Input, "*** Add File: ") || strings.Contains(p.Input, "*** Update File: ") {
			h.patch(strings.NewReplacer(`\r`, "", `\n`, "\n", `\\`, `\`).Replace(p.Input))
		}
	case "response_item/function_call":
		var a struct {
			Cmd, Command any
			Workdir      string
		}
		if p.Name == "sleep" || p.Name == "write_stdin" || p.Name == "wait" {
			// A command still runs behind these.
			h.open[p.CallID] = len(h.t.runs)
			var w [workCount]bool
			if n := len(h.t.runs); n > 0 {
				w = h.t.runs[n-1].works
			}
			h.t.runs = append(h.t.runs, span{from: h.now, to: h.now, works: w})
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
		h.back(p.CallID)
		if bytes.Contains(p.Output, []byte("rejected by user")) || bytes.Contains(p.Output, []byte("aborted by user")) {
			h.refused(p.CallID)
		}
	}
	return true
}

// tagged is what a program puts into a message: the state of the computer, or
// where a picture was. The user may write in the same way, so these are only the
// ones that are known.
var tagged = regexp.MustCompile(`(?s)^\s*<((?:task-|scheduled-|teammate-|agent-|cross-session-|channel-|user-prompt-|subagent[-_]|local-command-|command-|bash-|ide_|system-|environment_|turn_|app-|collaboration_|skills?_|plugins?_)[a-z_-]+|image|skill|external_browser_tabs|permissions)[^>]*>(?:.*?</([a-z_-]+)>)?`)

// given is what the user wrote behind a command.
var given = regexp.MustCompile(`(?s)<command-args>(.*?)</command-args>`)

// orders are what codex sends along out of AGENTS.md.
var orders = regexp.MustCompile(`(?s)^\s*# AGENTS\.md instructions.*?</INSTRUCTIONS>`)

// ran is a command the user gave by hand.
var ran = regexp.MustCompile(`(?s)<bash-input>(.*?)</bash-input>`)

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
	h.t.edits = append(h.t.edits, span{from: h.now, to: h.now, by: h.id})
	h.writes(strings.ToLower(input))
	for _, line := range strings.Split(input, "\n") {
		for _, mark := range []string{"*** Add File: ", "*** Update File: ", "*** Move to: "} {
			if name, ok := strings.CutPrefix(strings.TrimSpace(line), mark); ok {
				h.hear(wrote, strings.ToLower(name), "", false, [workCount]bool{})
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
	var none [workCount]bool
	if e.Type == "queue-operation" && e.Operation == "enqueue" && !strings.HasPrefix(strings.TrimSpace(e.Content), "<") {
		// What the user says while the agent is at work.
		// So does what repeats itself, with nobody there.
		h.stamp(e.Timestamp)
		was := h.alone
		h.alone = true
		h.hear(user, strings.ToLower(e.Content), "", false, none)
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
				h.hear(final, text, "", false, none)
				h.end(h.now)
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
			if name, _ := p.Input["file_path"].(string); name != "" {
				v := wrote
				if p.Name == "Read" {
					v = command
				}
				if v == command {
					if k := kindOf(name); k == media || k == picture {
						h.useOf(name)
					}
				} else {
					h.t.edits = append(h.t.edits, span{from: h.now, to: h.now, by: h.id})
				}
				h.hear(v, strings.ToLower(name), "", false, none)
				for _, key := range []string{"content", "new_string"} {
					if body, _ := p.Input[key].(string); body != "" {
						h.writes(strings.ToLower(body))
					}
				}
				continue
			}
			// This is how an agent hands over to the one that sent it.
			if text, _ := p.Input["message"].(string); text != "" && p.Name == "SubagentHandback" {
				h.hear(final, strings.ToLower(text), "", false, none)
				continue
			}
			if c, _ := p.Input["command"].(string); c != "" {
				h.run(p.ID, c, "", false)
			} else {
				h.tool(p.Name, p.Input)
			}
		case "tool_result":
			h.back(p.Use)
			said, denied := replied(p.Content)
			if denied {
				h.refused(p.Use)
			}
			if said != "" {
				h.hear(user, strings.ToLower(said), "", false, none)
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
		h.hear(user, strings.ToLower(text), "", false, [workCount]bool{})
	} else if command {
		h.present()
	}
}

// inbuilt are commands no agent hears of, and one that goes on by itself.
var inbuilt = regexp.MustCompile(`<command-name>/?(?:clear|compact|model|config|exit|quit|resume|login|logout|cost|usage|status|mcp|help|context|effort|fast|loop)</command-name>`)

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
var picked = regexp.MustCompile(`"([^"\n]+)" ?= ?"([^"\n]*)"`)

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
