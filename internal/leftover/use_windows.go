package leftover

import (
	"encoding/json"
	"slices"
	"strings"
)

// Whether anybody used a place since is heard wider than what the model goes by:
// all it does is to start the days anew after which the takes of a film are
// ticked.
type use struct {
	at         int64
	by         int  // the session
	sure       bool // a path in full, or one that leads there from where they worked
	all        bool // everything below was meant
	did        bool // by a command that is about little else, and makes something of it
	inspection bool // do not mistake inventory for reuse in a review
}

type used struct {
	n *node
	use
}

// uses keeps what a command or a script names, unless it only looks at what is
// there.
func (h *hearer) uses(low, cwd string, code bool, heard []named) {
	// Who works on another project may look through this one, or write a program
	// that does.
	did := len(low) < 1000 && makes.MatchString(low)
	add := func(n *node, sure, all bool) {
		if u := (used{n, use{at: h.now, by: h.id, sure: sure, all: all, did: did}}); !slices.Contains(h.t.uses[max(0, len(h.t.uses)-8):], u) {
			h.t.uses = append(h.t.uses, u)
		}
	}
	for _, m := range heard {
		if m.voice == command || m.voice == script {
			add(m.n, m.exact, false)
		}
	}
	if cwd == "" {
		cwd = h.cwd
	}
	at := h.woods.at(cwd)
	if at != nil && at.shed() != nil {
		add(at, true, false) // *.mp4 is what lies there
	}
	low = slashes(low, code)
	if h.home != nil && h.home.top.kids != nil {
		// "$PWD/temp/takes"
		h.woods.inside(low, h.home, []*node{h.home.top}, func(n *node, exact bool, _ string) { add(n, exact, false) })
	}
	from := strings.TrimSuffix(strings.ToLower(slashes(cwd, false)), "/") + "/"
	for _, t := range h.woods.trees {
		// From the folder above, "cd film && play temp/takes/02.mp4", or from one
		// that is gone, "play ../temp/takes/02.mp4".
		above := strings.HasPrefix(t.low, from) && t.low != from && strings.Contains(low, strings.ToLower(t.top.name))
		if above || at == nil && strings.HasPrefix(from, t.low) {
			h.woods.find(strings.ReplaceAll(low, "../", ""), "", false, func(n *node, exact bool) { add(n, true, false) }, t.top)
		}
	}
	// "temp/*/02.mp4", or all of temp that some program is given one by one.
	for _, start := range []*node{at, h.top()} {
		if start == nil {
			continue
		}
		for name, k := range start.kids {
			if k.dir && k.shed() == k && swept(low, name) {
				add(k, false, true)
			}
		}
	}
}

// top is the folder of the project it works in.
func (h *hearer) top() *node {
	if h.home == nil {
		return nil
	}
	return h.home.top
}

// lists are commands that go through a folder, but only for the names.
var lists = compile(`get-childitem|\bgci\b|-recurse\b`)

// makes is a command that plays, copies or makes something.
var makes = compile(renders + `|` + copies + `|whisper|transcri|\b(?:start|open|cp|copy|mv|move) |move-item`)

// loops take what a command lists one by one, on the same line or the next ones.
var loops = compile("\\bfor \\w+ in (?:\\$\\(|`)|\\| *while (?:ifs= ?)?read\\b|\\bforeach ?\\(")

var oneByOne = compile(`-exec\b|\bxargs\b|foreach-object|\| *% *\{`)

// ownWalk is a script that goes through the folder it lies in.
var ownWalk = compile(`
	\bparent\.(?:r?glob|iterdir)\(|\b(?:walk|listdir|scandir|glob)\((?:os\.path\.)?dirname\(
	|\breaddir(?:sync)?\(__dirname\b|(?:get-childitem|\bgci)\s+(?:-path\s+)?["']?\$psscriptroot["'\s|]|%~dp0\*
`)

// swept says that a text goes through the folder of that name.
func swept(low, name string) bool {
	for i := 0; ; {
		at := strings.Index(low[i:], name)
		if at < 0 {
			return false
		}
		at += i
		i = at + len(name)
		if at > 0 && !loose(low[at-1]) && !(low[at-1] == '/' && (at == 1 || low[at-2] == '.' || loose(low[at-2]))) {
			continue
		}
		rest, line := low[i:], low[strings.LastIndexAny(low[:at], ";\n")+1:]
		if end := strings.IndexAny(line[len(line)-len(rest):], ";\n"); end >= 0 {
			line = line[:len(line)-len(rest)+end]
		}
		loop := loops.MatchString(line) && !glance(low)
		if first := strings.Fields(line); !loop && !leads[first[0]] && glance(line) {
			continue
		}
		all := loop || oneByOne.MatchString(line) || walks.MatchString(lists.ReplaceAllString(line, ""))
		if all && (rest == "" || loose(rest[0]) || rest == "/" || rest[0] == '/' && (loose(rest[1]) || rest[1] == '*')) {
			return true
		}
		if rest != "" && rest[0] == '/' {
			end := strings.IndexFunc(rest, func(r rune) bool { return r < 0x80 && r != '*' && r != '?' && loose(byte(r)) })
			if end < 0 {
				end = len(rest)
			}
			first, _, more := strings.Cut(rest[1:end], "/")
			if more && strings.ContainsAny(first, "*?") || strings.HasPrefix(first, "**") {
				return true
			}
		}
	}
}

// Commands that say what is there, how large it is, or what a text holds.
var (
	looks = listed(`ls dir du df tree stat wc sort uniq echo printf cd pushd popd pwd test true cls clear git grep rg findstr find where which file cut tr column date sleep exit return
		cat type get-content gc head tail less more sed awk jq get-childitem gci get-item gi get-itemproperty test-path resolve-path measure-object measure select-object select sort-object format-table ft format-list fl out-string out-null out-host
		group-object group where-object foreach-object write-host write-output set-location sl push-location pop-location get-location select-string get-date
		for foreach if elseif else do done then fi in while until function param begin process end try catch finally`)
	pieces = compile("[;|&\n(){}`]+") // of each the first word says what it is
	gives  = compile(`^\s*(?:(?:do|then|else|time|sudo|command)\s+|\$?[\w:]+\s*\+?=\s*)*`)
)

func listed(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(s) {
		out[w] = true
	}
	return out
}

// weighs is a command that says how large things are.
var weighs = compile(`\bdu -|\bncdu\b|measure-object[^|;\n]*-sum|sort-object[^|;\n]*\blength\b|git clean -\w*n|-whatif\b`)

// omits is what a command is told to pass over.
var omits = compile(`\s(?:--exclude(?:-dir)?[= ]|-xr?!)\S+|\s/x[df](?: +[^\s/;|&][^\s;|&]*)+`)

// busily is a command without the parts of it that only look around.
func busily(low string) string {
	var out []string
	for _, part := range thens.Split(low, -1) {
		word, _, _ := strings.Cut(strings.TrimSpace(part), " ")
		if !looks[word] || leads[word] || !glance(part) || loops.MatchString(part) {
			out = append(out, part)
		}
	}
	return strings.Join(out, "\n")
}

// keepsWork is git where it does more than to look, though it uses nothing.
var keepsWork = compile(`\bgit (?:-c \S+ )?(?:add|commit|push|pull|merge|rebase|switch|checkout|tag|stash|reset|revert|cherry-pick)\b`)

var (
	thens = compile(`\n|;|&&|\|\|`)
	leads = listed(`cd pushd popd sl set-location push-location pop-location for foreach if elseif else do then while until`) // what follows goes by it
)

// shells run what follows. Codex often sends every command through one.
var shells = compile(`
	(?:^|[\s;&|"'(])(?:[^\s"']*[\\/])?(?:cmd(?:\.exe)?(?: +/{1,2}[dsq])* +/{1,2}c
	|(?:powershell|pwsh)(?:\.exe)?(?: +-(?:noprofile|nop|nologo|noninteractive|noni
			|(?:executionpolicy|ep|ex) +\w+))* +-c(?:ommand)?|(?:ba|z)?sh(?:\.exe)? +-l?c)[ ]
`)

// unwrap is a command without the shell it was given to.
func unwrap(low string) string { return shells.ReplaceAllString(low, " ") }

// saves is where what a command says goes to.
var saves = compile(`(?:^|[^0-9&>=-])>{1,2}\s*["']?([^\s"'&>;|)]+)|\b(?:out-file|set-content|export-csv|tee)\b`)

// heads is what a column is called, as in @{n='MB';e={$_.Length/1MB}}.
var heads = compile(`@\{\s*(?:n|name|l|label)\s*=\s*(?:'[^']*'|"[^"]*")`)

// inPlace is sed where it writes to the file it reads.
var inPlace = compile(`\bsed (?:[^|;\n]* )?-(?:[a-z]*i\b|-in-place)`)

// glance says that a command does no more than that. A list that goes into a file
// is for the next one.
func glance(low string) bool {
	if inPlace.MatchString(low) || oneByOne.MatchString(low) && strings.Contains(low, "find") || strings.Contains(low, " -delete") {
		return false
	}
	for _, m := range saves.FindAllStringSubmatch(low, 20) {
		if to := m[1]; to != "/dev/null" && to != "$null" && to != "nul" {
			return false
		}
	}
	for _, part := range pieces.Split(heads.ReplaceAllString(low, "@{"), -1) {
		part = part[len(gives.FindString(part)):]
		word, _, _ := strings.Cut(strings.TrimLeft(part, " \t\r"), " ")
		word = strings.Trim(word, "\"'\r\t,")
		if word == "" || strings.HasPrefix(word, "$_") || strings.IndexByte("$[@-.#<>0123456789/%*:=+!?~^\\", word[0]) >= 0 && !strings.Contains(word, "/") && !strings.Contains(word, `\`) {
			continue // a value, or an option
		}
		if !looks[word] {
			return false
		}
	}
	return true
}

// Only simple read pipelines qualify. In particular, glance also accepts
// control flow and git, and is too broad to discount a script mention.
var inventoryCommands = listed(`rg rg.exe grep findstr select-string cat type head tail get-content gc
	get-filehash sha256sum get-childitem gci dir ls get-item gi stat
	test-path resolve-path measure-object select-object select sort-object format-table out-string`)

func inventory(low string) bool {
	low = strings.TrimSpace(low)
	if low == "" || strings.Contains(low, "--pre") || strings.Contains(low, "$(") || strings.Contains(low, "`") {
		return false
	}
	// A quoted pattern such as 'foo|bar' is not a shell pipeline.
	low = quotedArgument.ReplaceAllString(low, "arg")
	if strings.ContainsAny(low, ";&><(){}\n") {
		return false
	}
	for part := range strings.SplitSeq(low, "|") {
		word, _, _ := strings.Cut(strings.TrimSpace(part), " ")
		if !inventoryCommands[strings.Trim(word, `"'`)] {
			return false
		}
	}
	return true
}

var quotedArgument = compile(`'[^'\n]*'|"[^"\n]*"`)

// lister is a tool that only says what is there, or passes on words.
var lister = compile(`(?:^|_)(?:web)?(?:glob|grep|search|list|tree|stat|info|exists|task|agent|send|message|start_session|plan|todo)`)
var inventoryTool = compile(`(?:^|[_.])ajk_(?:evidence|group_files|project_overview|file_history|find_references|list_sessions|read_session|read_file|media_preview|submit_analysis)$`)

// tool hears one that is given a path, such as one that looks at a video.
func (h *hearer) tool(tool string, input any) {
	if low := strings.ToLower(tool); lister.MatchString(low) || inventoryTool.MatchString(low) {
		return
	}
	var hand func(v any)
	hand = func(v any) {
		switch v := v.(type) {
		case string:
			if len(v) < 1000 && strings.ContainsAny(v, `/\`) {
				h.useOf(v)
				h.orders(-1, strings.ToLower(v), h.cwd, false)
			}
		case []any:
			for _, x := range v {
				hand(x)
			}
		case map[string]any:
			for _, x := range v {
				hand(x)
			}
		}
	}
	hand(input)
}

func (h *hearer) useOf(text string) {
	low := strings.ToLower(text)
	var heard []named
	h.woods.find(low, h.cwd, false, func(n *node, exact bool) {
		heard = append(heard, named{n, mention{voice: command, exact: exact}})
	})
	h.uses(low, "", false, heard)
}

// arguments are those of a tool of codex.
func arguments(s string) (out map[string]any) {
	if json.Unmarshal([]byte(s), &out) != nil {
		return nil
	}
	return out
}

// taken lists when n was used, or something in it, or all of a folder it is in.
func (n *node) taken() (out []use) {
	n.each(func(k *node) { out = append(out, k.uses...) })
	for d := range n.above() {
		for _, u := range d.uses {
			if u.all {
				out = append(out, u)
			}
		}
	}
	return out
}
