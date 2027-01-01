package leftover

import (
	"cmp"
	"context"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"time"
	"unicode"
)

// Review is evidence for inspection, never a Leaf. Path is a script or the
// base directory of the listed relative names, which may include subfolders.
// The directory itself is not a candidate.
type Review struct {
	Kind       string    `json:"kind"`
	Path       string    `json:"path"`
	Agent      string    `json:"agent"`
	Script     string    `json:"script,omitempty"`
	Launcher   string    `json:"launcher,omitempty"`
	Referenced bool      `json:"referenced,omitempty"`
	Index      string    `json:"index,omitempty"`
	At         time.Time `json:"at"`
	Names      []string  `json:"names,omitempty"`
	Bytes      int64     `json:"bytes"`
	Sidecars   int       `json:"sidecars,omitempty"`
	Evidence   string    `json:"evidence,omitempty"`
	Protection string    `json:"protection,omitempty"`
	Peer       string    `json:"peer,omitempty"` // observed counterpart, never a cleanup target
	Matched    int       `json:"matched,omitempty"`
	Mentioned  int       `json:"mentioned,omitempty"`
	Mentions   []string  `json:"mentions,omitempty"`
}

var shellSetup = compile(`(?i)^\s*(?:\$env:\w+\s*=\s*(?:'[^'\n]*'|"[^"$\n]*"|[\w.-]+)\s*[;\n]\s*)+`)
var pythonVersion = compile(`^-3\.[0-9]{1,2}$`)

func pythonArgs(rest []string) []string {
	for len(rest) > 0 {
		if len(rest) > 1 && rest[0] == "-X" && rest[1] == "utf8" {
			rest = rest[2:]
		} else if pythonVersion.MatchString(rest[0]) || slices.Contains([]string{"-3", "-u", "-B", "-I", "-O", "-E", "-s", "-S", "-Xutf8"}, rest[0]) {
			rest = rest[1:]
		} else {
			break
		}
	}
	return rest
}

// Only an interpreter's script position denotes execution. In particular a
// filename passed to -c, -m, -Command, a linter or another script is not one.
func invocation(exe string, args []string) string {
	rest := args[1:]
	ext := ""
	switch exe {
	case "py", "python", "python3", "pythonw":
		rest = pythonArgs(rest)
		ext = ".py"
	case "node", "nodejs", "bun":
		ext = ".js"
	case "pwsh", "powershell":
		for len(rest) > 0 {
			switch strings.ToLower(rest[0]) {
			case "-noprofile", "-noninteractive", "-nologo":
				rest = rest[1:]
				continue
			case "-executionpolicy", "-ep":
				if len(rest) < 2 || !slices.Contains([]string{"bypass", "remotesigned", "allsigned", "restricted", "unrestricted"}, strings.ToLower(rest[1])) {
					return ""
				}
				rest = rest[2:]
				continue
			case "-file":
				rest = rest[1:]
			}
			break
		}
		ext = ".ps1"
	case "cmd":
		if len(rest) > 0 && strings.EqualFold(rest[0], "/d") {
			rest = rest[1:]
		}
		if len(rest) < 2 || !strings.EqualFold(rest[0], "/c") {
			return ""
		}
		rest = rest[1:]
		ext = strings.ToLower(filepath.Ext(rest[0]))
		if ext != ".cmd" && ext != ".bat" {
			return ""
		}
	case "sh", "bash", "zsh":
		ext = ".sh"
	case "go":
		if len(rest) == 0 || rest[0] != "run" {
			return ""
		}
		rest, ext = rest[1:], ".go"
	default:
		if !strings.HasSuffix(exe, ".ps1") && !strings.HasSuffix(exe, ".cmd") && !strings.HasSuffix(exe, ".bat") {
			return ""
		}
		rest, ext = args, filepath.Ext(exe)
	}
	if len(rest) == 0 || strings.HasPrefix(rest[0], "-") || strings.ContainsAny(rest[0], "$*?%`") {
		return ""
	}
	name := strings.ToLower(rest[0])
	if suffix := filepath.Ext(name); suffix != ext && !(ext == ".js" && (suffix == ".mjs" || suffix == ".cjs")) {
		return ""
	}
	return name
}

func moduleBreak(r rune) bool {
	return r != '_' && r != '-' && !unicode.IsLetter(r) && !unicode.IsDigit(r)
}

// Keep only hints, never the script body. A path tie alone can also be an
// input, so look for a writer and an independently matching output pattern.
type scriptInfo struct {
	exports                 []string
	output                  *node
	referenced              atomic.Bool
	video                   bool
	images                  bool
	loggedVideo             bool
	checksVideo             bool
	logNames                []logName
	templates               [][]string
	concat                  string
	concatModule, concatDir string
	localDirs               map[string]string
	child                   string
	index                   string
}

var videoWriter = compile(`\b(?:videowriter|start_recording|record_video|capture_(?:screen|sequence|video))\s*\(`)
var imageWriter = compile(`\b(?:imwrite|save|savefig|screenshot|write_image|save_frame)\s*\(`)
var numberedOutput = compile(`(?:["'/])([\pL\pN_.-]*)(?:%0?([0-9]*)d|\{[\w.()]*:?(0?[0-9]*)d?\})([\pL\pN_.-]*\.[a-z0-9]+)["']`)
var localHelper = compile(`(?m)^\s*\$(\w+)\s*=\s*join-path\s+\$psscriptroot\s+['"]([^'"/\n]+\.(?:py|js|mjs|ps1|sh))['"]`)
var waited = compile(`(?m)^\s*(?:\$(\w+)\s*=\s*)?start-process\b[^\n]*-argumentlist\s+\$(\w+)\b([^\n]*)`)
var passArgs = compile(`(?m)^\s*\$(\w+)\s*=\s*@?\([ '"\t+]*\$(\w+)\b`)
var writesIndex = compile(`['"]([\pL\pN_.-]+\.json)['"]\s*\)?\s*\.write_text\(\s*json\.dumps\(`)
var recordingCall = compile(`\brecord\s*\([^\n]{0,400}['"][^'"\n]*\.(?:mp4|mov|m4v)['"]`)
var frameCheck = compile(`\bassert\b[^\n]{0,300}\[\s*['"](?:frames|frame_count)['"]\s*\]`)

func (i *scriptInfo) read(text string) {
	if calls := waited.FindAllStringSubmatch(text, 2); len(calls) == 1 {
		call := calls[0]
		if strings.Contains(call[3], " -wait") || call[1] != "" && strings.Contains(text, "$"+call[1]+".waitforexit(") {
			arg := call[2]
			for _, assign := range passArgs.FindAllStringSubmatch(text, 16) {
				if assign[1] == arg {
					arg = assign[2]
					break
				}
			}
			if m := localHelper.FindAllStringSubmatch(text, 2); len(m) == 1 && m[0][1] == arg {
				i.child = strings.Clone(m[0][2])
			}
		}
	}
	i.video = videoWriter.MatchString(text)
	i.images = imageWriter.MatchString(text)
	if strings.Contains(text, ".json") {
		i.loggedVideo = (i.video || recordingCall.MatchString(text)) && strings.Contains(text, "json.dumps(")
		i.checksVideo = strings.Contains(text, "json.loads(") && frameCheck.MatchString(text)
		if i.loggedVideo || i.checksVideo {
			i.logNames = logNames(text)
		}
	}
	if strings.Contains(text, "pipe:0") && strings.Contains(text, "rawvideo") && strings.Contains(text, "file '") {
		i.readConcat(text)
	}
	if strings.Contains(text, "__file__") {
		for _, m := range localDir.FindAllStringSubmatch(text, 32) {
			if i.localDirs == nil {
				i.localDirs = map[string]string{}
			}
			if _, exists := i.localDirs[m[1]]; exists {
				i.localDirs[m[1]] = ""
			} else {
				i.localDirs[strings.Clone(m[1])] = strings.Clone(cmp.Or(m[2], "."))
			}
		}
	}
	if i.images || i.video || i.concat != "" {
		for _, m := range numberedOutput.FindAllStringSubmatch(text, 64) {
			i.templates = append(i.templates, []string{"", strings.Clone(m[1]), strings.Clone(cmp.Or(m[2], m[3])), strings.Clone(m[4])})
		}
		if m := writesIndex.FindStringSubmatch(text); m != nil && i.images && len(i.templates) > 0 {
			i.index = strings.Clone(m[1])
		}
	}
}

func (i *scriptInfo) matches(name string) bool {
	for _, m := range i.templates {
		if matchesNumber(name, m) {
			return true
		}
	}
	return false
}

// Completed turns are distinct from silence at EOF and aborted jobs. A
// process can only explain files from its own session and execution interval.
func (s *scene) finished() func(span) (span, bool) {
	by := map[int][]span{}
	for _, t := range s.turns {
		if t.complete {
			by[t.by] = append(by[t.by], t)
		}
	}
	return func(r span) (span, bool) {
		turns := by[r.by]
		at, _ := slices.BinarySearchFunc(turns, r.from, func(t span, from int64) int { return cmp.Compare(t.to, from) })
		if at == len(turns) || turns[at].from > r.from || turns[at].to < r.to || r.failed || r.wait || r.brings {
			return span{}, false
		}
		return turns[at], true
	}
}

// Review only inspects individual files. Keep lastSaid (cleanup's clock)
// conservative even when a recent read explains no new work.
func (n *node) reviewActivity() (at int64) {
	for _, m := range n.said {
		if m.voice != script && !m.inspection && !m.argument {
			at = max(at, m.at)
		}
	}
	return at
}

// Reviews do not feed back into commands, origin proofs, scores or cleanup.
// File-level checks let a series coexist with unrelated files in one folder.
func (v *View) Reviews(ctx context.Context, root string, skip func(string) bool) []Review {
	s := v.scene(root)
	if s == nil || v.Deaf(root) != nil || len(v.Foreign(root)) != 0 || len(s.blind) > 0 {
		return nil
	}
	finished := s.finished()
	now := v.now.Unix()
	path := func(n *node) string { return filepath.Join(root, n.path()) }
	observable := func(n *node) bool {
		return n.bytes > 0 && n.born > 0 && !n.far && n.keys == 0 && n.ages == 0 &&
			!library(n) && !slices.ContainsFunc(n.said, func(m mention) bool { return m.voice == shared }) &&
			now-max(n.write, n.born, n.reviewActivity()) >= rest && (skip == nil || !skip(path(n)))
	}
	available := func(n *node) bool { return n.alien == 0 && observable(n) }
	eligible := func(n *node) bool {
		if !available(n) {
			return false
		}
		if !n.stays(true) {
			return true
		}
		// Keep already attributable batches visible with an explicit
		// retention label, but never list an individually protected file.
		if scope, ok := processScope(n); !ok || scope != "ancestor" {
			return false
		}
		return retainedBatch(n.parent)
	}
	var out []Review
	claimed := map[*node]bool{}
	launches := map[*node][]launch{}
	history := map[*node][]launch{}
	for n, runs := range s.launches {
		info := s.scriptHints[n]
		if info == nil || n.late || library(n) || n.far {
			continue
		}
		var last, task span
		for _, r := range runs {
			if r.reviewTo < 0 {
				continue
			}
			r.to = max(r.to, r.reviewTo)
			t, ok := finished(r)
			if !ok || n.born > r.from+slack {
				continue
			}
			if r.to > last.to {
				last, task = r, t
			}
			if info.video {
				history[n] = append(history[n], launch{r, nil})
			}
			if n.write <= r.from+slack {
				if info.video || info.images {
					launches[n] = append(launches[n], launch{r, nil})
				}
				if child := n.parent.kids[info.child]; child != nil {
					if next := s.scriptHints[child]; next != nil && (next.video || next.images) && child.born <= r.from+slack {
						if next.video {
							history[child] = append(history[child], launch{r, n})
						}
						if child.write <= r.from+slack {
							launches[child] = append(launches[child], launch{r, n})
						}
					}
				}
			}
		}
		// A reusable script run in a later task is not a one-off. Even
		// very small scripts count, but only after a week of inactivity.
		if last.to == 0 || n.original || n.shed() == nil || n.own == 0 || !task.has(n.born) || n.write > last.to+slack || n.opened() ||
			now-max(task.to, n.reviewActivity()) < untouched || n.docs+n.needs+n.lone+n.away+n.cited > 0 || n.talked(false) || info.referenced.Load() ||
			slices.ContainsFunc(n.uses, func(u use) bool { return !u.inspection && u.at > task.to+slack }) || !eligible(n) {
			continue
		}
		out = append(out, Review{Kind: "script", Path: path(n), Agent: v.v.agents[last.by], At: time.Unix(last.to, 0), Bytes: n.bytes})
		claimed[n] = true
	}
	writers := map[*node][]*node{}
	indexed := s.indexedFrames(ctx, finished)
	parts := s.concatParts(ctx, finished, eligible)
	movies, tasks := s.movieLinks(finished, history)
	budget := movieBudget{files: 4096, bytes: noteRoom}
	for _, t := range s.ties {
		if len(launches[t.from]) > 0 && s.top.holds(t.to) && !slices.Contains(writers[t.to], t.from) {
			writers[t.to] = append(writers[t.to], t.from)
		}
	}
	type batch struct {
		dir, script, launcher, index *node
		agent, kind, shape, evidence string
	}
	groups := map[batch]*Review{}
	anchors := map[*node]recordingTask{}
	s.top.each(func(n *node) {
		if n.dir || ctx.Err() != nil || strings.IndexAny(strings.TrimSuffix(n.name, filepath.Ext(n.name)), "0123456789") < 0 {
			return
		}
		name, kind := strings.ToLower(n.name), ""
		switch filepath.Ext(name) {
		case ".mp4", ".webm", ".mov", ".mkv", ".avi", ".m4v":
			kind = "recordings"
		case ".png", ".jpg", ".jpeg", ".webp", ".bmp", ".exr", ".tif", ".tiff":
			kind = "frames"
		default:
			return
		}
		if n.shed() == nil && !(kind == "frames" && (n.isIn("frames") || n.isIn("抽帧"))) {
			return
		}
		links := movies[n.parent]
		if kind != "recordings" || !slices.Contains([]string{".mp4", ".mov", ".m4v"}, filepath.Ext(name)) {
			links = nil
		}
		if len(n.outputs)+len(writers[n])+len(writers[n.parent])+len(links) == 0 && indexed[n].index == nil && parts[n].index == nil || !eligible(n) {
			return
		}
		var script, launcher *node
		var run span
		ambiguous, paired := false, false
		side := n.parent.kids[strings.TrimSuffix(name, filepath.Ext(name))+".json"]
		match := func(r span, src, via *node) {
			if !r.has(n.born) || !r.has(n.write) {
				return
			}
			hasPair := side != nil && !side.dir && side.bytes > 0 && !side.far && r.has(side.born) && r.has(side.write)
			if src != nil {
				i := s.scriptHints[src]
				if kind == "recordings" && !i.video || kind == "frames" && !i.images || !(kind == "recordings" && hasPair) && !i.matches(name) {
					return
				}
			}
			if run.to != 0 && (script != src || launcher != via || run.by != r.by) {
				ambiguous = true
				return
			}
			run, script, launcher, paired = r, src, via, hasPair
		}
		for _, r := range n.outputs {
			if r.reviewTo < 0 {
				continue
			}
			r.to = max(r.to, r.reviewTo)
			if _, ok := finished(r); ok && r.works[render] {
				match(r, nil, nil)
			}
		}
		for _, dest := range []*node{n, n.parent} {
			for _, src := range writers[dest] {
				for _, r := range launches[src] {
					match(r.span, src, r.launcher)
				}
			}
		}
		var index *node
		if hit := indexed[n]; kind == "frames" && run.to == 0 && hit.index != nil && hit.script != nil {
			run, script, index = hit.task, hit.script, hit.index
		}
		evidence, series := "", shape(name)
		if hit := parts[n]; kind == "recordings" && run.to == 0 && hit.script != nil {
			run, script, index, evidence = hit.task, hit.script, hit.index, "concat"
		}
		if run.to == 0 && len(links) > 0 && side != nil && !side.dir && eligible(side) {
			if hit, ok := linkedMovie(n, side, links); ok && budget.agrees(s, n, side) {
				run, script, launcher = hit.span, hit.src, hit.launcher
				evidence, paired = hit.evidence, true
				if evidence != "history" {
					stem := strings.TrimSuffix(name, filepath.Ext(name))
					template := s.scriptHints[script].logSeries(stem, evidence == "check", side, eligible)
					if template == "" {
						return
					}
					series = template + filepath.Ext(name)
				}
			}
		}
		if ambiguous {
			claimed[n] = true
			return
		}
		if run.to == 0 {
			return
		}
		key := batch{n.parent, script, launcher, index, v.v.agents[run.by], kind, series, evidence}
		g := groups[key]
		if g == nil {
			g = &Review{Kind: kind, Path: path(n.parent), Agent: key.agent, Evidence: evidence}
			if script != nil {
				g.Script = path(script)
			}
			if key.launcher != nil {
				g.Launcher = path(key.launcher)
			}
			if index != nil {
				g.Index = path(index)
			}
			groups[key] = g
		}
		if paired {
			g.Sidecars++
			if script != nil && kind == "recordings" && (evidence == "" || evidence == "history") {
				if task, ok := finished(run); ok {
					anchors[n] = recordingTask{script, task}
				}
			}
		}
		g.Referenced = g.Referenced || n.referenced()
		if at := time.Unix(run.to, 0); g.At.Before(at) {
			g.At = at
		}
		g.Bytes += n.bytes
		g.Names = append(g.Names, n.name)
	})
	for key, g := range groups {
		// Historical code isn't available. Require independent, current
		// examples from the same writer, launcher and numbered series.
		if g.Evidence == "history" {
			key.evidence = ""
			if anchor := groups[key]; anchor == nil || anchor.Sidecars < 2 {
				continue
			}
		}
		if len(g.Names) >= 2 {
			slices.Sort(g.Names)
			out = append(out, *g)
			for _, name := range g.Names {
				claimed[key.dir.kids[strings.ToLower(name)]] = true
			}
		}
	}
	for n := range anchors {
		if !claimed[n] {
			delete(anchors, n)
		}
	}
	inputs := s.listedInputs(ctx, tasks, anchors, eligible, &budget)
	listed := map[indexEntry]*Review{}
	for n, hit := range inputs {
		if hit.script == nil || claimed[n] {
			continue
		}
		g := listed[hit]
		if g == nil {
			g = &Review{Kind: "recordings", Evidence: "inputs", Path: path(n.parent), Agent: v.v.agents[hit.task.by],
				Script: path(hit.script), Index: path(hit.index), At: time.Unix(hit.task.to, 0), Referenced: true}
			listed[hit] = g
		}
		g.Names = append(g.Names, n.name)
		g.Sidecars++
		g.Bytes += n.bytes
	}
	for hit, g := range listed {
		if len(g.Names) >= 2 {
			slices.Sort(g.Names)
			out = append(out, *g)
			for _, name := range g.Names {
				claimed[hit.index.parent.kids[strings.ToLower(name)]] = true
			}
		}
	}
	out = append(out, v.lifecycle(ctx, s, finished, observable, claimed, &budget)...)
	out = append(out, v.processFiles(ctx, s, finished, available, skip, claimed)...)
	// A one-off helper can still be the only way to reproduce an output.
	helpers := map[string]*Review{}
	w := woods{trees: []*tree{s.tree}}
	for i := range out {
		g := &out[i]
		if g.Protection == "" && (len(g.Names) > 0 || g.Kind == "script") {
			if dir := w.at(g.Path); dir != nil {
				switch {
				case retainedBatch(dir):
					g.Protection = "retained"
				case dir.original || dir.hasSource && slices.ContainsFunc(g.Names, func(name string) bool {
					k := dir.down(strings.ToLower(filepath.ToSlash(name)))
					return k != nil && k.original
				}):
					g.Protection = "source"
				}
			}
		}
		if g.Kind == "script" && g.Protection == "" {
			helpers[g.Path] = g
		}
	}
	for _, link := range s.ties {
		if link.to.dir || s.scriptHints[link.from] == nil || !s.top.holds(link.to) || s.references[link] == "ambiguous" {
			continue
		}
		if g := helpers[path(link.from)]; g != nil && (link.to.delivered || link.to.shownBy()) && (g.Peer == "" || path(link.to) < g.Peer) {
			g.Protection, g.Peer = "reproduce", path(link.to)
		}
	}
	for src, info := range s.scriptHints {
		if dst := info.output; dst != nil {
			if g := helpers[path(src)]; g != nil {
				g.Protection = "reproduce"
				if skip == nil || !skip(path(dst)) {
					g.Peer = path(dst)
				}
			}
		}
	}
	slices.SortFunc(out, func(a, b Review) int {
		return cmp.Or(cmp.Compare(b.Bytes, a.Bytes), strings.Compare(a.Path, b.Path), slices.Compare(a.Names, b.Names))
	})
	return out
}

func retainedBatch(dir *node) bool {
	for d := range dir.up() {
		if slices.ContainsFunc(d.said, func(m mention) bool { return m.voice == stay && m.future && m.exact }) {
			return true
		}
	}
	return false
}
