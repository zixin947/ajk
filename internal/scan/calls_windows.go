package scan

import "strings"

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
