package scan

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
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
		out = append(out, shellActions(cmd, dir, e.Timestamp)...)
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
			toolCalls(p.Input, "exec_command", add)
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
func classify(args []string, d string, at time.Time) action {
	var words []string
	for j := 0; j < len(args); j++ {
		v := args[j]

		k, val, inline := strings.Cut(v, "=")
		switch k {
		case "--loglevel":
			if !inline {
				j++
			}
			continue
		case "--silent", "-s", "--recursive", "-r", "--workspace-root", "-w", "--offline", "--quiet":
			continue
		case "--filter", "-F":
			if !inline {
				j++
			}
			continue
		case "--project", "--directory":
			if filepath.Base(args[0]) != "uv" {
				continue
			}
			fallthrough
		case "--prefix", "-C", "--dir", "--cwd", "--manifest-path":
			if !inline {
				j++
				if j >= len(args) {
					return action{}
				}
				val = args[j]
			}
			if strings.ContainsAny(val, "\x00~*?") || val == "" || strings.HasPrefix(val, "-") {
				return action{}
			}
			if k == "--manifest-path" {
				val = filepath.Dir(val)
			}
			d = resolveDir(d, val)
		default:
			if len(words) == 1 && words[0] == "cargo" && strings.HasPrefix(v, "+") {
				continue
			}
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
		case verb == "t" || verb == "dlx" || tool == "bun" && verb == "x" || verb == "test" || verb == "build" || verb == "run" || verb == "exec" || verb == "start" || verb == "dev":
			a.What = "script"
		}
	case "cargo":
		if verb == "tauri" && (words[2] == "build" || words[2] == "dev") {
			// Run from the project root, it builds in src-tauri.
			a.What = "script"
		}
		switch verb {
		case "build", "test", "check", "run", "clippy", "bench", "doc":
			a.What = "cargo"
		}
	case "mvn", "mvnw":
		a.What = "maven"
	case "gradle", "gradlew":
		a.What = "gradle"
	case "pytest", "vitest", "jest":
		a.What = "test"
	case "npx", "bunx", "make", "just", "next", "vite", "tauri", "tsc", "turbo":
		a.What = "script"
	case "uv":
		if verb == "venv" || verb == "sync" || verb == "run" || verb == "add" {
			a.What = "venv"
			if verb == "venv" && words[2] != "" && words[2] != ".venv" {
				return action{}
			}
			a.Dir = resolveDir(d, ".venv")
		}
	case "python", "python3":
		if verb == "-m" && words[2] == "pytest" {
			a.What = "test"
		}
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
		if !s.background {
			collectTemps(s, r, t.Records[r.Path])
		}
		for _, a := range t.Records[r.Path].Commands {
			a.Dir = resolveDir(r.Project.Root, a.Dir)
			a.owner = r.Agent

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
		if a.At.After(b) || b.Sub(a.At) > 15*time.Minute {
			continue
		}
		name := filepath.Base(i.Path)
		if a.What == "venv" {
			if a.Dir != i.Path || what(i) != "venv" {
				continue
			}
		} else {
			parent := filepath.Dir(i.Path)
			if a.Dir != parent && !((a.What == "node" || a.What == "gradle" || a.What == "maven") && contains(a.Dir, parent) || a.What == "script" || a.What == "cargo" && contains(parent, a.Dir)) {
				continue
			}
			if !sameProject(i.Project.Root, a.Dir, parent) {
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
			case "maven":
				if name != "target" || i.Kind != Build {
					continue
				}
			case "gradle":
				if i.Kind != Build || name != "build" && name != ".gradle" {
					continue
				}
			case "script":
				if !i.Kind.BuildLike() {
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

// Compare checkout boundaries, not the primary repository shared by worktrees.
func nearestGit(dir string) (string, bool) {
	for ; ; dir = filepath.Dir(dir) {
		if !realDir(dir) {
			return "", false
		}
		info, err := os.Lstat(filepath.Join(dir, ".git"))
		if err == nil {
			return dir, info.IsDir() || info.Mode().IsRegular()
		}
		if !os.IsNotExist(err) {
			return "", false
		}
		if dir == filepath.Dir(dir) {
			return "", true
		}
	}
}
func sameProject(root, a, b string) bool {
	x, ok := nearestGit(a)
	if !ok {
		return false
	}
	y, ok := nearestGit(b)
	if !ok || x != y {
		return false
	}
	return x != "" || root != "" && contains(root, a) && contains(root, b)
}
