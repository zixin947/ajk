package scan

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

func init() { parseTemp = temporaryCalls; addTemps = appendTemps }

// Output can confirm a template but cannot introduce a creation command.
var tempName = regexp.MustCompile(`^[a-zA-Z0-9_-][a-zA-Z0-9_.-]+$`)
var absoluteTemp = regexp.MustCompile(`/[a-zA-Z0-9_./-]+`)

func temporaryCalls(r *recordTable, owner string, line []byte) {
	if !bytes.Contains(line, []byte("exec_command")) && !bytes.Contains(line, []byte("eval(load(")) && !bytes.Contains(line, []byte("Bash")) && (len(r.Creations) == 0 || !bytes.Contains(line, []byte("call_output")) && !bytes.Contains(line, []byte("tool_result"))) {
		return
	}
	var e struct {
		Timestamp time.Time
		Type      string
		Payload   struct {
			Type, Name, Arguments, Input string
			Output                       json.RawMessage
			ID                           string `json:"call_id"`
		}
		Message struct{ Content json.RawMessage }
	}
	if json.Unmarshal(line, &e) != nil || e.Timestamp.IsZero() {
		return
	}
	start := func(id, cmd string) {
		if id == "" {
			return
		}
		seen := map[string]bool{}
		if strings.Contains(cmd, "mktemp") {
			for path, a := range creationArgs(cmd) {
				seen[path] = true
				a.At, a.Path, a.Call = e.Timestamp, path, id
				r.Creations = append(r.Creations, a)
			}
		}

		for _, loc := range absoluteTemp.FindAllStringIndex(cmd, -1) {
			if loc[1] < len(cmd) && !strings.ContainsAny(cmd[loc[1]:loc[1]+1], " \n\t;|&'\"),}]{:") {
				continue
			}
			if loc[0] > 0 && !strings.ContainsAny(cmd[loc[0]-1:loc[0]], " \n\t=\"'(:;") {
				continue
			}
			path := tempPath(cmd[loc[0]:loc[1]])
			for _, base := range []string{tempPath(filepath.Clean(os.TempDir())), "/private/tmp"} {
				if !strings.HasPrefix(path, base+"/") {
					continue
				}
				name, _, _ := strings.Cut(path[len(base)+1:], "/")
				path = base + "/" + name
				if !tempLocation(path) || seen[path] {
					break
				}

				seen[path] = true
				r.Creations = append(r.Creations, creation{At: e.Timestamp, Path: path, Call: id, Mention: true})
				break
			}
		}
	}
	finish := func(id, output string) {
		if id == "" {
			return
		}
		for j := range r.Creations {
			a := &r.Creations[j]
			if a.Call == id && !e.Timestamp.Before(a.At) {

				if a.Template && !truncatedOutput(line, output) {
					source := output
					standalone := false
					for _, pos := range absoluteTemp.FindAllStringIndex(source, -1) {
						if pos[0] > 0 && !strings.HasSuffix(source[:pos[0]], "…") && !strings.ContainsRune(" \n\t\r=\"'([:", rune(source[pos[0]-1])) {
							continue
						}
						if pos[1] < len(source) && !strings.HasPrefix(source[pos[1]:], "…") && !strings.ContainsRune(" \n\t\r\"'),;:]} ", rune(source[pos[1]])) {
							continue
						}
						path := tempPath(source[pos[0]:pos[1]])
						if matchesCreation(*a, path) && path != a.Path && (pos[0] == 0 || source[pos[0]-1] == '\n') && (pos[1] == len(source) || source[pos[1]] == '\n' || source[pos[1]] == '\r') {
							standalone = true
						}
						if len(path) > len(a.Path) && path[len(a.Path)] == '/' {
							path = path[:len(a.Path)]
						}
						if path == a.Path || !matchesCreation(*a, path) || !tempLocation(path) {
							continue
						}
						if a.Result != "" && a.Result != path {
							a.Mention = true
							break
						}
						a.Result = path
					}
					if !standalone {
						a.Result = ""
					}
				}
				a.Call = ""
				a.Finished = e.Timestamp
			}
		}
	}
	p := e.Payload
	if owner == "codex" && e.Type == "response_item" {
		switch p.Type {
		case "function_call":
			var a struct{ Cmd string }
			if p.Name == "exec_command" && json.Unmarshal([]byte(p.Arguments), &a) == nil {
				start(p.ID, a.Cmd)
			}
		case "custom_tool_call":
			if p.Name == "exec" {
				// Tokenization keeps quoted examples and comments opaque.
				tokens := jsToken.FindAllString(p.Input, 100000)
				for n, token := range tokens {
					if n < 8 || !strings.HasPrefix(token, "`") {
						continue
					}
					head := strings.Join(tokens[n-8:n], "")
					if strings.HasPrefix(head, "eval(load(") && strings.HasSuffix(head, "))(") {
						if cmd, ok := literalValue(token); ok {
							start(p.ID, cmd)
						}
					}
				}
				toolCalls(p.Input, "exec_command", func(cmd, _ string) { start(p.ID, cmd) })
			}
		case "function_call_output", "custom_tool_call_output":
			body := commandOutput(p.Output)
			finish(p.ID, body)
		}
	}
	if owner == "claudecode" {
		var blocks []struct {
			Type, Name, ID string
			Content        json.RawMessage
			Tool           string `json:"tool_use_id"`

			Input struct{ Command string }
		}
		if json.Unmarshal(e.Message.Content, &blocks) != nil {
			return
		}
		for _, b := range blocks {
			if e.Type == "assistant" && b.Type == "tool_use" && b.Name == "Bash" {
				start(b.ID, b.Input.Command)
			}
			if e.Type == "user" && b.Type == "tool_result" {
				body := textOutput(b.Content, false)
				finish(b.Tool, body)
			}
		}
	}
}

func tempPath(path string) string {
	if strings.HasPrefix(path, "/tmp/") || strings.HasPrefix(path, "/var/") {
		return "/private" + path
	}
	return path
}
func tempLocation(path string) bool {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return false
	}
	root := tempPath(path)
	base := filepath.Dir(root)
	name := strings.ToLower(filepath.Base(root))
	if base != "/private/tmp" && (base != tempPath(filepath.Clean(os.TempDir())) || base == "/") {
		return false
	}
	for _, prefix := range []string{"com.", "org.", "apple-", "launchd-", "codex-", "claude-", "go-build", "npm-", "vscode-"} {
		if strings.HasPrefix(name, prefix) {
			return false
		}
	}
	return tempName.MatchString(name)
}
func matchesCreation(a creation, root string) bool {
	if !a.Template {
		return a.Path == root
	}
	prefix := strings.TrimRight(a.Path, "X")
	return len(root) == len(a.Path) && strings.HasPrefix(root, prefix) && !strings.Contains(root[len(prefix):], "/")
}

func collectTemps(s *scanner, r Item, t recordTable) {
	for _, a := range t.Creations {
		if !tempLocation(a.Path) {
			continue
		}
		s.tempCalls = append(s.tempCalls, tempCall{a, r.Path, r.Agent})
	}
}

func resolveTemps(s *scanner) {
	entries := map[string][]os.DirEntry{}
	candidates := map[string][]tempCall{}

	canceled := func() bool { return s.ctx != nil && s.ctx.Err() != nil }
	for _, c := range s.tempCalls {
		if canceled() {
			return
		}
		if !c.Template {
			candidates[c.Path] = append(candidates[c.Path], c)
			continue
		}
		if c.Call == "" && c.Result == "" {
			continue
		}
		base := filepath.Dir(c.Path)
		if _, ok := entries[base]; !ok {
			entries[base], _ = os.ReadDir(base)
		}
		var matches []string
		for _, d := range entries[base] {
			if canceled() {
				return
			}
			if !d.IsDir() {
				continue
			}
			root := filepath.Join(base, d.Name())
			if matchesCreation(c.creation, root) {
				born := birth(root)
				if c.Call != "" || !born.Before(c.At) && !born.After(c.Finished) {
					matches = append(matches, root)
				}
			}
		}
		if len(matches) == 1 || c.Call != "" {
			for _, root := range matches {
				candidates[root] = append(candidates[root], c)
			}
		}
	}
	for root, calls := range candidates {
		if canceled() {
			return
		}
		if !tempLocation(root) || !realDir(root) {
			continue
		}
		born := birth(root)
		var v Item
		ambiguous := false
		for _, c := range calls {
			if born.Before(c.At) || born.After(c.Finished) || !creationConfirmed(c.creation, root) {
				continue
			}
			// Even two calls in one session may run concurrently.
			if v.Session != "" {
				ambiguous = true
				break
			}
			v = Item{Path: root, Agent: c.agent, Session: c.session, CreatedAt: &c.At, Project: Project{Name: filepath.Base(root), Root: root, Agents: []string{c.agent}}}
		}
		if ambiguous || v.Session == "" {
			continue
		}
		for _, c := range calls {
			if c.Template && c.At.After(born) {
				continue
			}
			if c.Call != "" {
				ambiguous = true
			}
			if c.session == v.Session && c.Finished.After(v.LastActivity) {
				v.LastActivity = c.Finished
			}
		}
		if !ambiguous {
			s.temps = append(s.temps, v)
		}
	}
}

func commandOutput(raw json.RawMessage) string {
	return textOutput(raw, true)
}
func textOutput(raw json.RawMessage, codex bool) string {
	var plain string
	if json.Unmarshal(raw, &plain) == nil {
		if !strings.HasPrefix(strings.TrimSpace(plain), "[") {
			return splitOutput(plain)
		}
		raw = []byte(plain)
	}
	var blocks []struct{ Type, Text string }
	if json.Unmarshal(raw, &blocks) != nil || len(blocks) == 0 {
		return ""
	}
	var body strings.Builder

	for n, b := range blocks {
		if b.Type != "input_text" && b.Type != "text" {
			continue
		}
		data := b.Text
		if n == 0 {
			data = splitOutput(data)
		}
		if codex && n > 0 && b.Type == "input_text" && blocks[0].Type == "input_text" && strings.HasPrefix(blocks[0].Text, "Script completed\n") && strings.HasSuffix(blocks[0].Text, "Output:\n") {
			data = unwrapOutput(data)
		}
		body.WriteString(data)
		body.WriteByte('\n')
	}
	return body.String()
}
func splitOutput(text string) string {
	_, body, found := strings.Cut(text, "Output:\n")
	if !found {
		body = text
	}
	return body
}
func creationConfirmed(a creation, root string) bool {
	return a.Template && !a.Mention && a.Call == "" && a.Result == root && (!a.Captured || a.Printed)
}

// Only the Codex transport block following a Script completed header
// can contain a serialized exec_command response. Do not recursively
// decode stdout: arbitrary JSON printed by the program belongs to it.
func unwrapOutput(text string) string {
	var result struct {
		Chunk  string   `json:"chunk_id"`
		Wall   *float64 `json:"wall_time_seconds"`
		Exit   *int     `json:"exit_code"`
		Output *string  `json:"output"`
	}
	if json.Unmarshal([]byte(text), &result) == nil && result.Chunk != "" && result.Wall != nil && result.Exit != nil && result.Output != nil {
		return *result.Output
	}
	return text
}

func truncatedOutput(line []byte, output string) bool {
	for _, s := range []string{strings.ToLower(string(line)), strings.ToLower(output)} {
		if strings.Contains(s, "truncat") || strings.Contains(s, "omitted") || strings.Contains(s, "…") || strings.Contains(s, "...") || strings.Contains(s, "截断") {
			return true
		}
	}
	return false
}
