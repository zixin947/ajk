package scan

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
)

func init() { parseActions = commands; readActions = collect; applyOrigins = origins }

func birth(path string) time.Time {
	f, e := os.Lstat(path)
	if e != nil || !f.IsDir() {
		return time.Time{}
	}
	ts := f.Sys().(*syscall.Stat_t).Birthtimespec
	return time.Unix(ts.Sec, ts.Nsec).UTC()
}

// Accept one literal call only. Interpolated values and computed expressions
// cannot establish the directory in which a command ran.
var literal = regexp.MustCompile(`^\s*(?:await\s+)?tools\.exec_command\(\s*\{\s*"?cmd"?\s*:\s*("[^"\\]*"|'[^'\\]*')\s*(?:,\s*"?workdir"?\s*:\s*("[^"\\]*"|'[^'\\]*'))?\s*,?\s*\}\s*\)\s*;?\s*$`)

func commands(owner string, line []byte) []action {
	if !bytes.Contains(line, []byte("Bash")) && !bytes.Contains(line, []byte("exec_command")) {
		return nil
	}
	var e struct {
		Timestamp time.Time
		Cwd       string
		Message   struct{ Content json.RawMessage }
		Payload   struct{ Type, Name, Arguments, Input string }
	}
	if json.Unmarshal(line, &e) != nil || e.Timestamp.IsZero() {
		return nil
	}
	var out []action
	add := func(cmd, dir string) {
		if a := parseCommand(cmd, dir, e.Timestamp); a.What != "" {
			out = append(out, a)
		}
	}
	if owner == "claudecode" {
		var blocks []struct {
			Type, Name string
			Input      struct{ Command string }
		}
		if json.Unmarshal(e.Message.Content, &blocks) == nil {
			for _, b := range blocks {
				if b.Type == "tool_use" && b.Name == "Bash" {
					add(b.Input.Command, e.Cwd)
				}
			}
		}
	} else if owner == "codex" {
		p := e.Payload
		if p.Name == "exec_command" && p.Type == "function_call" {
			var a struct{ Cmd, Workdir string }
			if json.Unmarshal([]byte(p.Arguments), &a) == nil {
				add(a.Cmd, a.Workdir)
			}
		} else if p.Name == "exec" && p.Type == "custom_tool_call" {
			if m := literal.FindStringSubmatch(p.Input); m != nil {
				add(strings.Trim(m[1], "'\""), strings.Trim(m[2], "'\""))
			}
		}
	}
	return out
}
func resolveDir(d, v string) string {
	if filepath.IsAbs(v) {
		return filepath.Clean(v)
	}
	return filepath.Join(d, v)
}
func parseCommand(cmd, d string, at time.Time) action {
	if strings.ContainsAny(cmd, "$\x60;|<>\r\n#\\*?~(){}") {
		return action{}
	}
	// Keep quoted paths together, refusing unfinished quoting.
	var args []string
	for rest := strings.TrimSpace(cmd); rest != ""; rest = strings.TrimSpace(rest) {
		if rest[0] == '"' || rest[0] == '\'' {
			v, r, ok := strings.Cut(rest[1:], rest[:1])
			if !ok || v == "" || r != "" && !strings.HasPrefix(r, " ") {
				return action{}
			}
			args = append(args, v)
			rest = r
		} else {
			v, r, _ := strings.Cut(rest, " ")
			if strings.ContainsAny(v, "\"'\t") {
				return action{}
			}
			args = append(args, v)
			rest = r
		}
	}
	if len(args) >= 3 && args[0] == "cd" && args[2] == "&&" {
		d = resolveDir(d, args[1])
		args = args[3:]
	}
	var words []string
	for j := 0; j < len(args); j++ {
		v := args[j]
		if strings.Contains(v, "&") {
			return action{}
		}
		k, val, inline := strings.Cut(v, "=")
		switch k {
		case "--prefix", "-C", "--dir", "--cwd", "--manifest-path":
			if !inline {
				j++
				if j >= len(args) {
					return action{}
				}
				val = args[j]
			}
			if val == "" || strings.HasPrefix(val, "-") {
				return action{}
			}
			if k == "--manifest-path" {
				val = filepath.Dir(val)
			}
			d = resolveDir(d, val)
		default:
			words = append(words, v)
		}
	}
	if len(words) == 0 {
		return action{}
	}
	words = append(words, "", "", "")
	tool, verb := filepath.Base(words[0]), words[1]
	a := action{Dir: d, At: at}
	switch tool {
	case "npm", "yarn", "pnpm", "bun":
		switch {
		case verb == "i" || verb == "ci" || verb == "install" || verb == "add" || verb == "" && tool == "yarn":
			a.What = "node"
		case verb == "build" || verb == "run" && words[2] == "build":
			a.What = "web"
		case verb == "test" || verb == "run" && words[2] == "test":
			a.What = "test"
		}
	case "cargo":
		if verb == "build" || verb == "test" || verb == "check" {
			a.What = "cargo"
		}
	case "gradle", "gradlew":
		if verb == "build" || verb == "assemble" {
			a.What = "gradle"
		}
	case "pytest", "vitest", "jest":
		a.What = "test"
	case "npx":
		if verb == "playwright" && words[2] == "test" || verb == "vitest" || verb == "jest" {
			a.What = "test"
		}
	case "uv":
		if verb == "venv" || verb == "sync" {
			a.What = "venv"
			if verb == "venv" && words[2] != "" && words[2] != ".venv" {
				return action{}
			}
			a.Dir = resolveDir(d, ".venv")
		}
	case "python", "python3":
		if verb == "-m" && words[2] == "venv" && words[3] != "" && !strings.HasPrefix(words[3], "-") {
			a.What = "venv"
			a.Dir = resolveDir(d, words[3])
		}
	}
	return a
}

type savedOrigin struct {
	Birth time.Time
	Origin
}

func collect(s *scanner, t writeTable, records []Item) {
	for _, r := range records {
		for _, a := range t.Records[r.Path].Commands {
			a.Dir = resolveDir(r.Project.Root, a.Dir)
			if !contains(r.Project.Root, a.Dir) {
				continue
			}
			a.owner = r.Agent
			a.session = r.Project.Root
			s.actions = append(s.actions, a)
		}
	}
}
func what(i Item) string {
	switch i.Kind {
	case Dependency:
		if filepath.Base(i.Path) == "node_modules" {
			return "install"
		}
		return "venv"
	case Build:
		return "build"
	case TestOutput:
		return "test"
	}
	return ""
}
func matchOrigin(i Item, b time.Time, actions []action, owner string) *Origin {
	var best *Origin
	for _, a := range actions {
		if a.session != "" && !contains(i.Project.Root, a.session) {
			continue
		}
		if a.At.After(b) || b.Sub(a.At) > 15*time.Minute || !contains(i.Project.Root, a.Dir) {
			continue
		}
		name := filepath.Base(i.Path)
		if a.What == "venv" {
			if a.Dir != i.Path || what(i) != "venv" {
				continue
			}
		} else {
			if a.Dir != filepath.Dir(i.Path) {
				continue
			}
			switch a.What {
			case "node":
				if what(i) != "install" {
					continue
				}
			case "cargo":
				if name != "target" || i.Kind != Build {
					continue
				}
			case "gradle":
				if i.Kind != Build || name != "build" && name != ".gradle" {
					continue
				}
			case "web":
				if i.Kind != Build || name != "dist" && name != "build" && name != ".next" && name != ".nuxt" {
					continue
				}
			case "test":
				if i.Kind != TestOutput {
					continue
				}
			default:
				continue
			}
		}
		id := a.owner
		if id == "" {
			id = owner
		}
		if best != nil && best.Agent != id {
			return &Origin{}
		}
		if best == nil || best.At.Before(a.At) {
			best = &Origin{id, a.At, "command", what(i)}
		}
	}
	return best
}
func origins(s *scanner) {
	paths, err := appdir.Resolve()
	if err != nil {
		return
	}
	prior := map[string]savedOrigin{}
	if data, e := os.ReadFile(filepath.Join(paths.State, "origins.json")); e == nil && json.Unmarshal(data, &prior) != nil {
		prior = nil
	}
	fresh := map[string]savedOrigin{}
	for j := range s.result.Items {
		i := &s.result.Items[j]
		kind := what(*i)
		if kind == "" {
			continue
		}
		b := birth(i.Path)
		if b.IsZero() {
			continue
		}
		if id := s.owner(i.Path); id != "" {
			i.MadeBy = &Origin{id, b, "worktree", kind}
		} else {
			actions := s.actions
			// A command already attributed to a removed directory is not evidence
			// that the same agent recreated it a few minutes later.
			if old, ok := prior[i.Path]; ok && !old.Birth.Equal(b) {
				actions = nil
				for _, a := range s.actions {
					if a.At.After(old.Birth) {
						actions = append(actions, a)
					}
				}
			}
			i.MadeBy = matchOrigin(*i, b, actions, "")
			if i.MadeBy != nil && i.MadeBy.Agent == "" {
				i.MadeBy = nil
				continue
			}
			if old, ok := prior[i.Path]; ok && b.Equal(old.Birth) && old.What == kind && i.MadeBy == nil && old.How == "command" {
				i.MadeBy = &old.Origin
			}
		}
		if i.MadeBy != nil {
			fresh[i.Path] = savedOrigin{b, *i.MadeBy}
		}
	}
	if save := s.result.persist; save != nil {
		s.result.persist = func() { save(); atomicState(paths.State, "origins.json", fresh) }
	}
}
