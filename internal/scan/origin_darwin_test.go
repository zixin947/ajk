package scan

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCreationEvidence(t *testing.T) {
	d, _ := filepath.EvalSymlinks(sandbox(t))
	p := filepath.Join(d, "node_modules")
	mkdir(t, p)
	now := birth(p)
	i := Item{Path: p, Project: Project{Root: d}, Kind: Dependency}
	for _, tc := range []struct {
		cmd    string
		offset time.Duration
		ok     bool
	}{
		{"npm install --token=FAKE_SECRET", -time.Second, true}, {"npm install", time.Second, false}, {"npm install", -16 * time.Minute, false}, {"cargo build", 0, false}, {"echo npm install", 0, false}, {"# npm install", 0, false}, {"cat <<EOF\nnpm install\nEOF", 0, false}, {"cd other && npm ci", 0, false}, {"npm ci --prefix $DIR", 0, false},
	} {
		var r recordTable
		line, _ := json.Marshal(map[string]any{"cwd": d, "timestamp": now.Add(tc.offset), "message": map[string]any{"content": []any{map[string]any{"type": "tool_use", "name": "Bash", "input": map[string]string{"command": tc.cmd}}}}})
		r.parse("claudecode", line)
		b, _ := json.Marshal(r)
		if strings.Contains(string(b), "FAKE_SECRET") {
			t.Fatal("secret stored")
		}
		if (matchOrigin(i, now, r.Commands, "claudecode") != nil) != tc.ok {
			t.Error(tc.cmd)
		}
	}
	for _, cmd := range []string{"cd sub && npm ci", "npm install --prefix sub", "pnpm -C sub install", "yarn --cwd sub install", "pnpm --dir sub i", "cargo build --manifest-path sub/Cargo.toml"} {
		a := parseCommand(cmd, d, now)
		if a.Dir != filepath.Join(d, "sub") {
			t.Error(cmd, a)
		}
	}

}
func TestCodexActions(t *testing.T) {
	for _, tt := range []struct {
		kind, name, cmd string
		ok              bool
	}{
		{"function_call", "exec_command", `{"cmd":"npm ci","workdir":"/project"}`, true},
		{"custom_tool_call", "exec", `await tools.exec_command({cmd: "npm ci", workdir: "/project"})`, true},
		{"custom_tool_call", "exec", `tools.exec_command({cmd: "npm ci", workdir: dir})`, false},
		{"custom_tool_call", "exec", `// tools.exec_command({cmd:"npm ci"})`, false},
	} {
		line, _ := json.Marshal(map[string]any{"timestamp": time.Now(), "payload": map[string]string{"type": tt.kind, "name": tt.name, "arguments": tt.cmd, "input": tt.cmd}})
		got := commands("codex", line)
		if (len(got) == 1 && got[0].Dir == "/project") != tt.ok {
			t.Fatal(tt, got)
		}
	}
}
func TestOriginRetention(t *testing.T) {
	d, _ := filepath.EvalSymlinks(sandbox(t))
	p := filepath.Join(d, "node_modules")
	mkdir(t, p)
	item := Item{Path: p, Project: Project{Root: d}, Kind: Dependency}
	a := action{Dir: d, At: birth(p), What: "node", owner: "codex"}
	scan := func(actions ...action) *Origin {
		s := newScanner()
		s.actions = actions
		s.result.Items = []Item{item}
		s.result.persist = func() {}
		origins(s)
		s.result.Remember()
		return s.result.Items[0].MadeBy
	}
	other := a
	other.owner = "claudecode"
	if scan(a, other) != nil {
		t.Fatal("conflicting evidence")
	}
	wrong := a
	wrong.Dir = d + "-other"
	if scan(wrong) != nil {
		t.Fatal("different project")
	}
	if scan(a) == nil || scan() == nil {
		t.Fatal("lost evidence")
	}
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	mkdir(t, p)
	if !birth(p).Equal(a.At) && scan(a) != nil {
		t.Fatal("reused stale evidence")
	}
}
