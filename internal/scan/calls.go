package scan

import (
	"regexp"
	"strconv"
	"strings"
)

// Tokenize only the literal subset of JS needed for tool arguments.
// Strings and comments are opaque, so examples inside them are not calls.
var jsToken = regexp.MustCompile(`(?s)//[^\n]*|/\*.*?\*/|"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|\x60(?:\\.|[^\x60\\])*\x60|[\w$]+|\S`)

func literalValue(v string) (string, bool) {
	if len(v) < 2 || !strings.ContainsRune("'\x60\"", rune(v[0])) {
		return "", false
	}
	template := v[0] == 96
	v = v[1 : len(v)-1]
	var b strings.Builder
	for v != "" {
		if template && strings.HasPrefix(v, "${") {
			return "", false
		}
		if len(v) > 1 && v[0] == '\\' && strings.ContainsRune("$'\x60\"", rune(v[1])) {
			b.WriteByte(v[1])
			v = v[2:]
			continue
		}
		r, _, rest, e := strconv.UnquoteChar(v, 0)
		if e != nil {
			return "", false
		}
		b.WriteRune(r)
		v = rest
	}
	return b.String(), true
}
func toolCalls(input, tool string, add func(string, string)) {
	if len(input) > 2<<20 || !strings.Contains(input, tool) {
		return
	}
	t := jsToken.FindAllString(input, 100000)
	for i := 0; i+5 < len(t); i++ {
		if t[i] != "tools" || t[i+1] != "." || t[i+2] != tool || t[i+3] != "(" {
			continue
		}
		if tool == "apply_patch" {
			raw := t[i+4]
			// Dynamic patch bodies can still have literal Add File headers.
			// Never treat an interpolated file name as a path.
			if strings.HasPrefix(raw, "`") {
				raw = strings.ReplaceAll(raw, "${", "\\${")
			}
			if v, ok := literalValue(raw); ok {
				switch t[i+5] {
				case ")":
					add(v, "")
				case "+": // Only complete header lines before a computed body are evidence.
					if end := strings.LastIndexByte(v, '\n'); end >= 0 {
						add(v[:end], "")
					}
				}
			}
			continue
		}
		if t[i+4] != "{" {
			continue
		}
		var cmd, dir string
		for j := i + 5; j+2 < len(t); j += 4 {
			key := strings.Trim(t[j], "'\x60\"")
			if t[j+1] != ":" {
				break
			}
			v, ok := literalValue(t[j+2])
			switch key {
			case "cmd":
				cmd = v
			case "workdir":
				dir = v
			default:
				ok = true
			}
			if !ok || j+3 >= len(t) {
				break
			}
			end := j + 3
			if t[end] == "," {
				end++
			}
			if end+1 < len(t) && t[end] == "}" && t[end+1] == ")" {
				if cmd != "" {
					add(cmd, dir)
				}
				break
			}
			if t[j+3] != "," {
				break
			}
		}
	}
}

// LiteralCommand recognizes a single, unconditional Codex exec wrapper. The
// result of a block with multiple commands cannot be assigned to one of them.
func LiteralCommand(input string) (cmd, dir string) {
	if len(input) > 2<<20 || strings.Count(input, "tools.exec_command(") != 1 {
		return "", ""
	}
	t := jsToken.FindAllString(input, 100000)
	if len(t) == 100000 {
		return "", ""
	}
	if len(t) > 0 && t[len(t)-1] == ";" {
		t = t[:len(t)-1]
	}
	start := 0
	if len(t) > 3 && (t[0] == "const" || t[0] == "let") && t[2] == "=" {
		start = 3
	} else if len(t) > 4 && t[0] == "text" && t[1] == "(" && t[2] == "await" && t[len(t)-1] == ")" {
		// The display wrapper returns the same single tool envelope.
		t, start = t[:len(t)-1], 2
	}
	if len(t) > start && t[start] == "await" {
		start++
	}
	if len(t) <= start+5 || t[start] != "tools" || t[start+1] != "." || t[start+2] != "exec_command" ||
		t[start+3] != "(" || t[len(t)-1] != ")" {
		return "", ""
	}
	for _, token := range t[start+4 : len(t)-1] {
		if token == ")" || token == "(" {
			return "", ""
		}
	}
	toolCalls(input, "exec_command", func(text, cwd string) { cmd, dir = text, cwd })
	return cmd, dir
}

// PatchBeforeCommand recognizes a literal, awaited patch immediately followed
// by a single command. The command's exit status does not prove the patch
// succeeded, or that it executed any file mentioned in the patch.
func PatchBeforeCommand(input string) string {
	if len(input) > 2<<20 || !strings.Contains(input, "tools.apply_patch(") {
		return ""
	}
	idx := jsToken.FindAllStringIndex(input, 12)
	next := func() string {
		if len(idx) == 0 {
			return ""
		}
		token := input[idx[0][0]:idx[0][1]]
		idx = idx[1:]
		return token
	}
	first := next()
	display := first == "text"
	if display {
		if next() != "(" {
			return ""
		}
		first = next()
	}
	if first != "await" || next() != "tools" || next() != "." || next() != "apply_patch" || next() != "(" {
		return ""
	}
	patch, ok := literalValue(next())
	if !ok || next() != ")" || display && next() != ")" || next() != ";" || len(idx) == 0 {
		return ""
	}
	if cmd, _ := LiteralCommand(input[idx[0][0]:]); cmd == "" {
		return ""
	}
	return patch
}
