package leftover

import (
	"slices"
	"strings"
)

var assigned = compile("(?:^|[\\s;&({\"'`])\\$?([a-z_]\\w*) *= *r?(?:\"([^\"\\n]{2,300})\"|'([^'\\n]{2,300})'|([^\\s;&|\"'()]{3,300}))")

// expand puts the values of a command's own variables where it uses them:
// D='J:/work'; cd "$D/data". Only those that hold a path matter.
func expand(low string) string {
	if !strings.Contains(low, "$") || !strings.Contains(low, "=") {
		return low
	}
	type pair struct{ name, value string }
	var known []pair
	put := func(s string) string {
		for i := len(known) - 1; i >= 0; i-- {
			k := known[i]
			for _, use := range []string{`"${` + k.name + `}"/`, `"$` + k.name + `"/`, `"$` + k.name + `"\`, "${" + k.name + "}"} {
				to := k.value
				if strings.HasPrefix(use, `"`) {
					to = `"` + k.value + use[len(use)-1:]
				}
				s = strings.ReplaceAll(s, use, to)
			}
			var b strings.Builder
			for from := 0; ; {
				n := strings.Index(s[from:], "$"+k.name)
				if n < 0 {
					b.WriteString(s[from:])
					break
				}
				n += from
				end := n + 1 + len(k.name)
				b.WriteString(s[from:n])
				if end < len(s) && (s[end] == '_' || s[end] >= '0' && s[end] <= '9' || s[end] >= 'a' && s[end] <= 'z') {
					b.WriteString(s[n:end])
				} else {
					b.WriteString(k.value)
				}
				from = end
			}
			s = b.String()
		}
		return s
	}
	for _, m := range assigned.FindAllStringSubmatch(low, 20) {
		value := put(m[2] + m[3] + m[4])
		if strings.ContainsAny(value, `/\`) && !strings.Contains(value, "$") {
			known = append(known, pair{m[1], strings.TrimRight(value, `/\`)})
		}
	}
	if len(known) == 0 {
		return low
	}
	if long := put(low); len(long) < 4*len(low)+4096 {
		return long
	}
	return low
}

var (
	// "The folder this file is in", or one kept in a variable, before a slash.
	base = compile(`(?:%~dp0|%[a-z_]\w*%|(?:%s|\$\([^()\n]{1,80}\)|\$?\{[^{}\n]{0,60}\}|![a-z_]\w*!|\$[a-z_][\w:]*)/)/*`)
	// What is left of one: a quote or a bracket ends right before the slash.
	rest_ = compile("([()}\\]\"'`]|^)/([^/\\s\"'`<>])")
	// Down and up again.
	back_ = compile(`(^|[^\w.])[^/\s"'.<>()\[\]|:;,=][^/"'\n<>()\[\]|:;,=]*/\.\./`)
	// One that starts here, twice.
	here_ = compile(`\./(?:\s*\./)+`)
	// Between the parts of a path that a program puts together, over lines too.
	joint = compile(`^["']\)?\s*(?:,|/|\+)\s*/*(?:@|r)?["']/*`)
	// A path that is put together, and one that goes on to what nobody can tell.
	lone = compile(`
		(?:(?:join|joinpath|combine|resolve)\([^"'\n]{0,120}|join-path +[^"'\n]{1,80} |
		[\w)\]"'] */ *)["']/*([^"'\n]{2,300})["'](\s*[,/+]\s*[\w({$])?
	`)
	filed  = compile(`["'](?:[^"'\n]*[/*}])?([^"'\n/*}]*\.[a-z0-9]{1,8})["'][)\s]*$`)
	blank_ = compile(`%\d*[sd]|\{[^{}]*\}|\*+`)
	known_ = compile(`[^*]*\.[a-z0-9]{1,8}$`)
	onto_  = compile(`["']/*([^"'\n]{2,300})["']\s*/\s*[a-z_({$]`)
	// PowerShell does it without a comma.
	pipe    = compile(`["']\)?\s*(?:\|\s*join-path\s+)?(?:-childpath\s+)?["']`)
	literal = compile(`["']([^"'\n]{2,200})["']`)
	naked   = compile(`^([^\s"'();&|<>*?=]{2,200})(?:$|[\s;&|)"])`)
	// Where a script goes before it does the rest.
	goes = compile(`
		(?m)(?:^|[;&|(])\s*(?:cd(?: +/d)?|pushd|chdir|set-location|sl) +["']?([^"'\n;&|)]+)
		|os\.chdir\(\s*r?["']([^"'\n]+)["']|"(?:cwd|workdir|workingdirectory)"\s*:\s*"([^"\n]+)"
	`)
)

// byLine changes only those lines where it may matter. The patterns are slow,
// and a project has millions of lines.
func byLine(text string, matters func(line string) bool, change func(line string) string) string {
	var out strings.Builder
	done := 0
	for from := 0; from < len(text); {
		to := len(text)
		if i := strings.IndexByte(text[from:], '\n'); i >= 0 {
			to = from + i
		}
		if line := text[from:to]; matters(line) {
			out.WriteString(text[done:from])
			out.WriteString(change(line))
			done = to
		}
		from = to + 1
	}
	if done == 0 {
		return text
	}
	out.WriteString(text[done:])
	return out.String()
}

// placed writes paths that start in a variable as ones that start here. All of
// it has plain slashes.
func placed(low string) string {
	return byLine(low, func(line string) bool {
		if strings.HasPrefix(line, "/") || strings.Contains(line, "%~dp0") || strings.Contains(line, "././") || strings.Contains(line, "/../") {
			return true
		}
		for i := 1; i < len(line); i++ {
			if line[i] == '/' {
				switch line[i-1] {
				case '(', ')', '}', ']', '"', '\'', '`', '%', '!':
					return true
				}
			}
		}
		return strings.Contains(line, "/") && (strings.Contains(line, "$") || strings.Contains(line, "%"))
	}, func(line string) string {
		line = rest_.ReplaceAllString(base.ReplaceAllLiteralString(line, " ./"), "$1 ./$2")
		for strings.Contains(line, "/../") {
			up := back_.ReplaceAllString(line, "$1")
			if up == line {
				break
			}
			line = up
		}
		return here_.ReplaceAllLiteralString(line, "./")
	})
}

// joined writes join(root, "tools", "run.exe") as one path.
func joined(low string) string {
	// Most of a source file is not a path. Start the regexp at possible
	// closing quotes only; a separator can still span several lines.
	var out strings.Builder
	done := 0
	for i := 0; i+2 < len(low); i++ {
		if low[i] != '"' && low[i] != '\'' || strings.IndexByte("),/+ \t\r\n\f", low[i+1]) < 0 {
			continue
		}
		if m := joint.FindStringIndex(low[i:]); m != nil {
			out.WriteString(strings.TrimRight(low[done:i], "/"))
			out.WriteByte('/')
			done = i + m[1]
			i = done - 1
		}
	}
	if done == 0 {
		return low
	}
	out.WriteString(low[done:])
	return out.String()
}

// onward is where a path that is put together goes on to: to nothing, to what
// ends in some way, or to anything.
type onward struct {
	any  bool
	ends string
}

// partly finds paths that are put together, with what follows them.
func partly(low string) map[string][]onward {
	out := map[string][]onward{}
	add := func(line string, m []int, goes bool) {
		path, next := line[m[2]:m[3]], onward{}
		if goes {
			next.any = true
			// Its last part is often known: temp / (name + "-build.json").
			if l := filed.FindStringSubmatch(upTo(line[m[3]+1:])); l != nil {
				next = onward{ends: l[1]}
			}
		}
		if !slices.Contains(out[path], next) {
			out[path] = append(out[path], next)
		}
	}
	byLine(low, func(line string) bool {
		return strings.ContainsAny(line, `"'`) && (strings.Contains(line, "/") || strings.Contains(line, "join") || strings.Contains(line, "combine(") || strings.Contains(line, "resolve("))
	}, func(line string) string {
		for _, m := range lone.FindAllStringSubmatchIndex(line, 20) {
			add(line, m, m[4] >= 0)
		}
		for _, m := range onto_.FindAllStringSubmatchIndex(line, 20) {
			add(line, m, true)
		}
		return line
	})
	return out
}

// upTo is the rest of a path that is put together, without what comes after.
func upTo(s string) string {
	slash := strings.HasPrefix(strings.TrimSpace(s), "/")
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(', '[':
			depth++
		case ')', ']':
			if depth--; depth < 0 {
				return s[:i]
			}
		case ',':
			if slash && depth == 0 {
				return s[:i]
			}
		case ';':
			return s[:i]
		}
	}
	return s
}

// tail is how the last name of a path ends, behind what stands for anything. It
// is empty if that tells nothing.
func tail(path string) string {
	return known_.FindString(blank_.ReplaceAllString(path[strings.LastIndexByte(path, '/')+1:], "*"))
}

// entered lists the folders a script goes to.
func entered(low string) (out []string) {
	byLine(low, func(line string) bool {
		return strings.Contains(line, "cd ") || strings.Contains(line, "pushd") || strings.Contains(line, "chdir") || strings.Contains(line, "set-location") || strings.Contains(line, "sl ") || strings.Contains(line, "cwd") || strings.Contains(line, "work")
	}, func(line string) string {
		for _, m := range goes.FindAllStringSubmatch(line, 20) {
			out = append(out, strings.Trim(strings.TrimPrefix(strings.TrimSpace(m[1]+m[2]+m[3]), "./"), "/"))
		}
		return line
	})
	return out
}

// steps puts the values of variables where a script goes on from them:
// temp = here / "temp"; pack = temp / "pack". known says that something here may
// have such a name, and there that a path leads to it.
func steps(low string, known, there func(value string) bool) string {
	if len(low) > noteSize || !strings.Contains(low, "=") {
		return low
	}
	values := map[string]string{}
	lines := strings.Split(low, "\n")
	for i, line := range lines {
		if len(values) > 0 {
			line = valued(line, values)
		}
		if strings.Contains(line, "join-path") {
			line = pipe.ReplaceAllLiteralString(line, "/")
		}
		lines[i] = line
		name, value := assign(line)
		if name == "" || !slices.ContainsFunc(strings.FieldsFunc(value, func(r rune) bool { return ends(r) || r == '/' }), known) {
			continue
		}
		value = joined(placed(value))
		if l := literal.FindStringSubmatch(value); l != nil {
			value = l[1]
		} else {
			if value = strings.TrimSpace(value); naked.MatchString(value) {
				value = naked.FindStringSubmatch(value)[1]
			} else {
				continue // a call, or a sum
			}
		}
		value = strings.Trim(strings.TrimPrefix(strings.TrimSpace(value), "./"), "/")
		if value != "" && !strings.ContainsAny(value, "$%{") && there(value) {
			values[name] = value
		}
	}
	return strings.Join(lines, "\n")
}

// valued puts the values into a line, whatever language it is in.
func valued(line string, values map[string]string) string {
	letter := func(c byte) bool { return c == '_' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' }
	var out strings.Builder
	done := 0
	for i := 0; i < len(line); {
		if !letter(line[i]) {
			i++
			continue
		}
		from := i
		for i < len(line) && letter(line[i]) {
			i++
		}
		value, ok := values[line[from:i]]
		if !ok {
			continue
		}
		before, after := line[done:from], line[i:]
		put := func(cut, skip int, text string) {
			out.WriteString(before[:len(before)-cut])
			out.WriteString(text)
			i += skip
			done = i
		}
		switch {
		case strings.HasSuffix(before, `"$`) && strings.HasPrefix(after, `"/`):
			put(1, 1, "./"+value)
		case strings.HasSuffix(before, `"${`) && strings.HasPrefix(after, `}"/`):
			put(2, 2, "./"+value)
		case strings.HasSuffix(before, "%") && strings.HasPrefix(after, "%"), strings.HasSuffix(before, "!") && strings.HasPrefix(after, "!"):
			put(1, 1, "./"+value)
		case strings.HasSuffix(before, "${") && strings.HasPrefix(after, "}"):
			put(2, 1, "./"+value)
		case strings.HasSuffix(before, "{") && strings.HasPrefix(after, "}"):
			put(1, 1, "./"+value)
		case strings.HasSuffix(before, "$"):
			put(1, 0, "./"+value)
		default:
			// In code a name stands alone, before or after a sign.
			if before != "" && !strings.ContainsRune("(,+= \t", rune(before[len(before)-1])) {
				continue
			}
			next := strings.TrimLeft(after, " \t")
			if next == "" || !strings.ContainsRune("+,)/", rune(next[0])) {
				continue
			}
			if next[0] == '/' {
				part := strings.TrimLeft(next[1:], " \t")
				if (part == "" || part[0] != '"' && part[0] != '\'') && !(len(next) < len(after) && len(part) < len(next)-1) {
					continue
				}
			}
			put(0, 0, `"`+value+`"`)
		}
	}
	if done == 0 {
		return line
	}
	out.WriteString(line[done:])
	return out.String()
}

// assign tells the variable a line sets, in any of the languages there are.
func assign(line string) (name, value string) {
	at := strings.IndexByte(line, '=')
	if at < 1 || at > 200 || len(line) > 2000 || strings.HasPrefix(line[at+1:], "=") {
		return "", ""
	}
	left := strings.TrimSpace(strings.TrimSuffix(line[:at], ":"))
	for _, scope := range []string{"$env:", "$script:", "$global:"} {
		left = strings.TrimPrefix(left, scope)
	}
	left, _, _ = strings.Cut(left, ":") // the type
	words := strings.Fields(left)
	if len(words) == 0 || len(words) > 5 {
		return "", ""
	}
	name = strings.TrimLeft(words[len(words)-1], `"$`)
	for i, r := range name {
		if r != '_' && (r < 'a' || r > 'z') && (i == 0 || r < '0' || r > '9') {
			return "", ""
		}
	}
	return name, line[at+1:]
}
