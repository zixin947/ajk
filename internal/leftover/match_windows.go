package leftover

import (
	"net/netip"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// woods are the trees of all roots, and where each name is found in them.
type woods struct {
	trees []*tree
	names map[string][]*node // all that is called so
	heads map[string]bool    // how names begin, to pass over most words quickly
	short map[string][]*node // names that are too short for that, and names without what comes after the dot
	sizes sync.Map           // see lengths
}

type tree struct {
	root string // as on disk
	low  string // lower case, with slashes, ending in one
	top  *node
}

const (
	places = 3   // a name that is found in more tells nothing by itself
	crowds = 200 // nor does this one when somebody says that it must stay
)

// stems are the ways to write the root: as Windows does, and as the shells
// that came from Unix do.
func (t *tree) stems() []string {
	win := t.low[:len(t.low)-1]
	drive, rest, ok := strings.Cut(win, ":")
	if !ok || len(drive) != 1 {
		return []string{win}
	}
	return []string{win, "/" + drive + rest, "/mnt/" + drive + rest, "/cygdrive/" + drive + rest}
}

// tree returns the tree a node is in.
func (w *woods) tree(n *node) *tree {
	for n.parent != nil {
		n = n.parent
	}
	for _, t := range w.trees {
		if t.top == n {
			return t
		}
	}
	return nil
}

func (w *woods) index() {
	w.names, w.heads, w.short = map[string][]*node{}, map[string]bool{}, map[string][]*node{}
	for _, t := range w.trees {
		t.top.each(func(n *node) {
			if n.parent == nil {
				return
			}
			key := strings.ToLower(n.name)
			first := head(key)
			w.heads[first] = true
			if n.parent.childHeads == nil {
				n.parent.childHeads = make(map[string]bool)
			}
			n.parent.childHeads[first] = true
			// Deep down, some file is called like every other word.
			if at := strings.LastIndexByte(key, '.'); at >= 2 && !n.dir && n.depth() <= 2 {
				w.brief(key[:at], n)
			}
			if !telling(key) {
				if n.depth() <= 3 {
					w.brief(key, n)
				}
				return
			}
			w.names[key] = append(w.names[key], n)
		})
	}
}

func (w *woods) brief(key string, n *node) {
	if list := w.short[key]; len(key) >= 2 && len(list) < 100 {
		w.short[key] = append(list, n)
	}
}

// ends says that a name in a text may be over before this letter.
func ends(r rune) bool {
	return r < utf8.RuneSelf && (loose(byte(r)) || r == '.') || r > 0x3000 && r < 0x3003 || r > 0xff00 && r < 0xff20
}

// head is how a name, or the rest of a text, begins.
func head(s string) string {
	if i := strings.IndexFunc(s, func(r rune) bool { return ends(r) || r == '/' }); i >= 0 {
		return s[:i]
	}
	return s
}

// begins says that a name may start at i. In Chinese no blank is before it.
func begins(s string, i int) bool {
	if i == 0 || s[i-1] < utf8.RuneSelf {
		return i == 0 || loose(s[i-1]) || s[i-1] == '@'
	}
	if s[i] < utf8.RuneSelf {
		return true
	}
	r, _ := utf8.DecodeLastRuneInString(s[:i])
	return utf8.RuneStart(s[i]) && unicode.IsPunct(r)
}

// telling says that a name alone may point to something.
func telling(name string) bool {
	n := utf8.RuneCountInString(name)
	return n >= 5 || n >= 2 && len(name) > n
}

// slashes turns a text in lower case into one with plain slashes. In code,
// backslashes are written twice or more, and one alone begins an escape.
func slashes(s string, code bool) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		if s[i] != '\\' {
			b.WriteByte(s[i])
			i++
			continue
		}
		n := 1
		for i+n < len(s) && s[i+n] == '\\' {
			n++
		}
		for i += n; i < len(s) && s[i] == '/'; i++ { // data has it as \/
		}
		if !code || n > 1 {
			b.WriteByte('/')
			continue
		}
		if i < len(s) {
			switch s[i] {
			case 'n', 'r', 't':
				b.WriteByte('\n')
				i++
			}
		}
	}
	return b.String()
}

func stop(c byte) bool {
	switch c {
	case '\'', '"', '`', '\n', '\r', '\t', '<', '>', '|', '*', '?':
		return true
	}
	return false
}

func loose(c byte) bool {
	switch c {
	case ' ', ',', ';', '(', ')', '[', ']', '{', '}', '=', '$', '&', ':', '#', '!':
		return true
	}
	return stop(c)
}

// find reports the files and folders a text in lower case names.
// Shorter paths start in cwd, or else in one of the starts. It returns all the
// folders they may start from.
func (w *woods) find(low, cwd string, code bool, found func(n *node, exact bool), starts ...*node) (here []*node) {
	if low == "" {
		return nil
	}
	once := func() func(n *node, exact bool, rest string) {
		seen := map[*node]bool{}
		return func(n *node, exact bool, _ string) {
			if !seen[n] {
				seen[n] = true
				found(n, exact)
			}
		}
	}
	raw := code && strings.Contains(low, "string.raw")
	here = w.look(slashes(low, code), cwd, starts, once())
	if raw {
		w.look(slashes(low, false), cwd, starts, once())
	}
	return here
}

// look reports each place as often as it is named, with what follows it in the
// text: a path may go on to something that is no longer there.
func (w *woods) look(s, cwd string, here []*node, tell func(n *node, exact bool, rest string)) []*node {
	if cwd != "" {
		if n := w.at(cwd); n != nil {
			here = append([]*node{n}, here...)
		}
	}
	here = w.full(s, here, tell)
	// Shorter ones, from the folder it ran in, from one the text names, or
	// by a name that is found in few places.
	for i := 0; i < len(s); i++ {
		if loose(s[i]) || s[i] == '/' || !begins(s, i) {
			continue
		}
		rest := strings.TrimPrefix(s[i:], "./")
		path := len(rest) < len(s)-i // even a short name is one then
		if up, ok := strings.CutPrefix(rest, "../"); ok {
			if from := w.at(cwd); from != nil && from.parent != nil {
				from = from.parent
				for ok && from != nil {
					if rest, ok = strings.CutPrefix(up, "../"); ok {
						from, up = from.parent, rest
					}
				}
				if from != nil {
					if n, rest := from.follow(up); n != from {
						tell(n, true, rest)
					}
				}
			}
			continue
		}
		most := min(len(rest), nameLimit+1)
		end := strings.IndexFunc(rest[:most], func(r rune) bool { return r == '/' || r < utf8.RuneSelf && loose(byte(r)) })
		if end < 0 {
			end = most
		}
		if end == 0 {
			continue
		}
		prefix := head(rest[:min(len(rest), nameLimit)])
		if !w.heads[prefix] {
			continue // no name begins like that
		}
		hit := false
		if path || end < len(rest) && rest[end] == '/' || strings.Contains(rest[:end], ".") || telling(rest[:end]) {
			for _, h := range here {
				// follow walks back over every possible word boundary. A
				// name elsewhere in the project need not be tried here.
				if h.childHeads != nil && !h.childHeads[prefix] {
					continue
				}
				if n, after := h.follow(rest); n != h {
					// A single word, such as build, is not yet a path.
					tell(n, path || end < len(rest) && rest[end] == '/' || strings.Contains(rest[:end], "."), after)
					hit = true
					break
				}
			}
		}
		if hit {
			continue
		}
		first := strings.TrimRight(rest[:end], ".")
		list := w.names[first]
		if len(list) > places {
			continue
		}
		for _, n := range list {
			if end < len(rest) && rest[end] == '/' {
				k, after := n.follow(rest[end+1:])
				tell(k, k != n, after) // two names in a row are no chance
			} else {
				tell(n, false, "")
			}
		}
	}
	return here
}

// full reports the places a text names by their full paths. Their folders are
// added to those that shorter paths may start from.
func (w *woods) full(s string, here []*node, tell func(n *node, exact bool, rest string)) []*node {
	// A root is a prefix, and the rest is followed by name.
	for _, t := range w.trees {
		for _, stem := range t.stems() {
			for at := 0; ; {
				i := strings.Index(s[at:], stem)
				if i < 0 {
					break
				}
				before := at + i
				at = before + len(stem)
				if stem[0] == '/' && before > 0 && !loose(s[before-1]) {
					continue
				}
				if (at == len(s) || loose(s[at])) && len(here) < 8 {
					here = append(here, t.top)
				}
				if at < len(s) && s[at] == '/' {
					n, rest := t.top.follow(s[at+1:])
					if n != t.top {
						tell(n, true, rest)
					}
					if n.dir && len(here) < 8 {
						here = append(here, n)
					}
				}
			}
		}
	}
	return here
}

var httpAuthority = compile(`^//(\[[0-9a-f:.]+\]|[a-z0-9._-]+)(?::[0-9]+)?/`)

// inside reports paths that begin somewhere in a word: -Itemp/pack, or
// res://temp/pack. Two names in a row that are there are no chance. The first
// may also be the name of another project.
func (w *woods) inside(s string, own *tree, here []*node, tell func(n *node, exact bool, rest string)) {
	try := func(i, first int) bool {
		name := s[i:first]
		for _, h := range here {
			if h.kids[name] != nil {
				if n, rest := h.follow(s[i:]); n.depth() >= h.depth()+2 {
					tell(n, true, rest)
					return true
				}
			}
		}
		for _, t := range w.trees {
			if t != own && strings.EqualFold(t.top.name, name) {
				if n, rest := t.top.follow(s[first+1:]); n != t.top {
					tell(n, true, rest)
					return true
				}
			}
		}
		return false
	}
	for at := 0; at < len(s); {
		if loose(s[at]) {
			at++
			continue
		}
		if strings.HasPrefix(s[at:], "//") && (strings.HasSuffix(s[:at], "https:") || strings.HasSuffix(s[:at], "http:")) {
			if m := httpAuthority.FindStringSubmatch(s[at:]); m != nil {
				at += len(m[0]) - 1
				host := strings.TrimSuffix(m[1], ".")
				ip, _ := netip.ParseAddr(strings.Trim(host, "[]"))
				if host != "localhost" && !ip.IsLoopback() {
					for at < len(s) && !loose(s[at]) {
						at++
					}
					continue
				}
			}
		}
		end := at
		for end < len(s) && !loose(s[end]) {
			end++
		}
		word := s[at:end]
		if len(word) > 1 && word[0] == '/' && word[1] != '/' && at > 1 && s[at-1] == ':' {
			at = end
			continue // what follows a drive is a full path
		}
		bare := word[0] != '/'
		at += len(word) - len(strings.TrimLeft(word, "/"))
		word = s[at:end]
		first := strings.IndexByte(word, '/')
		if first < 0 || bare && slices.ContainsFunc(here, func(h *node) bool { return h.kids[word[:first]] != nil }) {
			at = end
			continue
		}
		hit := false
		for i := 0; i < first && i <= 16 && !hit; i++ {
			hit = utf8.RuneStart(word[i]) && try(at+i, at+first)
		}
		for i := first + 1; !hit; {
			next := strings.IndexByte(word[i:], '/')
			if next < 0 {
				break
			}
			hit = next > 0 && try(at+i, at+i+next)
			i += next + 1
		}
		at = end
	}
}

// quotes are those of Chinese, and a name in them ends there as well.
var quotes = strings.NewReplacer("“", `"`, "”", `"`, "「", `"`, "」", `"`, "『", `"`, "』", `"`, "《", `"`, "》", `"`)

// meant reports what a few words are about: all that they may mean, since they
// say that it must stay. Even a short name is heard, and one that runs into the
// next word, as in Chinese. A name alone is looked for in home, or everywhere
// if that is not known. What is said of a file that is gone is not said of its
// folder.
func (w *woods) meant(low string, here []*node, home *tree, found func(n *node)) (hit bool) {
	// What lies on drive C is not here, whatever its name is.
	low = quotes.Replace(low)
	low = slashes(drive.ReplaceAllStringFunc(low, func(s string) string {
		if home == nil || strings.HasPrefix(home.low, s[:1]+":") {
			return s
		}
		return ""
	}), false)
	tell := func(n *node) {
		if n.parent != nil {
			hit = true
			found(n)
		}
	}
	w.look(low, "", here, func(n *node, exact bool, rest string) {
		if n, rest = w.into(n, rest); goesOn(rest) || !exact && home != nil && w.tree(n) != home {
			return
		}
		tell(n)
	})
	for i, h := range here {
		if !slices.Contains(here[:i], h) {
			w.spoken(h, low, tell)
		}
	}
	// The index leaves out short names, and those with more than a few places.
	common := map[string]bool{}
	for _, at := range token.FindAllStringIndex(low, 200) {
		if at[0] > 0 && low[at[0]-1] == '/' || at[1] < len(low) && low[at[1]] == '/' && goesOn(low[at[1]+1:]) {
			continue // a part of a path
		}
		name := strings.Trim(low[at[0]:at[1]], ".-")
		if strings.Trim(name, "0123456789.-_") == "" {
			continue // a number
		}
		for _, n := range w.short[name] {
			if home == nil || w.tree(n) == home {
				tell(n)
			}
		}
		common[name] = true
	}
	for _, m := range quote.FindAllStringSubmatch(low, 200) {
		for _, name := range m[1:] {
			common[strings.TrimSuffix(name, "/")] = true
		}
	}
	if !hit {
		for name := range common {
			if list := w.names[name]; len(list) > places && len(list) <= crowds {
				for _, n := range list {
					if home == nil || w.tree(n) == home {
						tell(n)
					}
				}
			}
		}
	}
	return hit
}

var token = compile(`[a-z0-9_][a-z0-9_.\-]+`)

// down follows a path to its end, or nowhere.
func (n *node) down(path string) *node {
	for _, part := range strings.Split(path, "/") {
		if n = n.kids[part]; n == nil {
			return nil
		}
	}
	return n
}

// lengths tells how long the names in a folder are, by the letter they begin
// with. So all of them can be looked for at one place in a text.
func (w *woods) lengths(n *node) map[rune][]int {
	if l, ok := w.sizes.Load(n); ok {
		return l.(map[rune][]int)
	}
	out := map[rune][]int{}
	for name := range n.kids {
		if r, one := utf8.DecodeRuneInString(name); one < len(name) && !slices.Contains(out[r], len(name)) {
			out[r] = append(out[r], len(name))
		}
	}
	w.sizes.Store(n, out)
	return out
}

// into goes on from n where a name runs into the next word.
func (w *woods) into(n *node, rest string) (*node, string) {
	for {
		first, _ := utf8.DecodeRuneInString(rest)
		longest := 0
		for _, size := range w.lengths(n)[first] {
			if size > longest && size <= len(rest) && n.kids[rest[:size]] != nil && !goesOn(rest[size:]) {
				longest = size
			}
		}
		if longest == 0 {
			return n, rest
		}
		n, rest = n.kids[rest[:longest]], strings.TrimPrefix(rest[longest:], "/")
	}
}

// spoken finds what lies in a folder and is named in a text as a word of its
// own. In Chinese nothing sets words apart.
func (w *woods) spoken(n *node, s string, found func(*node)) {
	part := func(r rune) bool {
		return r < utf8.RuneSelf && (unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-' || r == '/' || r == '.')
	}
	// word says that s[from:to] is one.
	word := func(from, to int) bool {
		prev, _ := utf8.DecodeLastRuneInString(s[:from])
		next, _ := utf8.DecodeRuneInString(strings.TrimPrefix(s[to:], "."))
		first, _ := utf8.DecodeRuneInString(s[from:])
		last, _ := utf8.DecodeLastRuneInString(s[:to])
		return !(from > 0 && part(prev) && part(first)) && !(part(next) && part(last))
	}
	sizes := w.lengths(n)
	for from, r := range s {
		for _, size := range sizes[r] {
			if to := from + size; to <= len(s) && n.kids[s[from:to]] != nil && word(from, to) {
				found(n.kids[s[from:to]])
			}
		}
	}
}

// goesOn says that a path names something more. Words may follow a slash
// without a blank in Chinese, so those are not taken for a name.
func goesOn(rest string) bool {
	return rest != "" && rest != "." && rest[0] < utf8.RuneSelf && rest[0] != '/' && !loose(rest[0])
}

// spelled says that a text gives the full path of n.
func (w *woods) spelled(n *node, s string) bool {
	t := w.tree(n)
	if t == nil {
		return false // a folder nobody looks through
	}
	s = slashes(s, false)
	path := "/" + strings.ToLower(filepath.ToSlash(n.path()))
	for _, stem := range t.stems() {
		for rest, ok := s, true; ok; {
			if _, rest, ok = strings.Cut(rest, stem+path); ok && !goesOn(strings.TrimPrefix(rest, "/")) {
				return true
			}
		}
	}
	return false
}

// at returns the folder of a tree at a full path.
func (w *woods) at(dir string) *node {
	low := strings.ToLower(filepath.ToSlash(filepath.Clean(dir))) + "/"
	for _, t := range w.trees {
		if rest, ok := strings.CutPrefix(low, t.low); ok {
			n := t.top
			for _, part := range strings.Split(strings.Trim(rest, "/"), "/") {
				if part == "" {
					break
				}
				if n = n.kids[part]; n == nil {
					return nil
				}
			}
			return n
		}
	}
	return nil
}

// nameLimit is how long a name can be on disk, in bytes. A text may go on for
// much longer without a stop.
const nameLimit = 255 * 3

// follow goes down from n as far as the text names what is there. A name may
// hold blanks and brackets, so the longest one that exists is taken. It returns
// what is left of the text.
func (n *node) follow(s string) (*node, string) {
	for s != "" {
		end := 0
		for end < len(s) && end < nameLimit && s[end] != '/' && !stop(s[end]) {
			end++
		}
		part := s[:end]
		var k *node
		for {
			if k = n.kids[part]; k != nil {
				break
			}
			cut := strings.LastIndexFunc(part, ends)
			if cut <= 0 {
				return n, s
			}
			part = part[:cut]
		}
		n = k
		if len(part) < end || end >= len(s) || s[end] != '/' {
			return n, s[len(part):]
		}
		s = s[end+1:]
	}
	return n, s
}
