package scan

import (
	"encoding/json"
	"github.com/zixin947/ajk/internal/appdir"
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
func TestShellReview(t *testing.T) {
	for _, cmd := range []string{"cd 'a b' && npm ci 2>&1 | tail -5", "cat <<END\nnpm ci\nEND\nmake", "(cd sub; cargo clippy)", "time env A=x timeout 3 npm run foo -- $VAR"} {
		if parseCommand(cmd, "/repo", time.Now()).What == "" {
			t.Error(cmd)
		}
	}
	d, _ := filepath.EvalSymlinks(sandbox(t))
	write(t, filepath.Join(d, "package.json"), "{}")
	p := filepath.Join(d, "dist")
	write(t, filepath.Join(p, "lib/x.ts"), "")
	if _, block := (Item{Kind: Build, Path: p}).Ownership(t.Context()); block != "含源码文件" {
		t.Error(block)
	}
}
func parseCommand(cmd, d string, at time.Time) action {
	a := shellActions(cmd, d, at)
	if len(a) > 0 {
		return a[0]
	}
	return action{}
}
func TestShellScopes(t *testing.T) {
	a := shellActions("cd $BAD; cd relative; npm ci; cd /root; (cd sub; cargo run); npm ci", "/start", time.Now())
	if len(a) != 2 || a[0].Dir != "/root/sub" || a[1].Dir != "/root" {
		t.Fatal(a)
	}
	var n int
	toolCalls("tools.exec_command({workdir:'a',cmd:\x60npm ci\x60});tools.exec_command({cmd:'make'});tools.exec_command({cmd:\x60${x}\x60})", "exec_command", func(string, string) { n++ })
	if n != 2 {
		t.Fatal(n)
	}
}
func TestProjectBoundaries(t *testing.T) {
	d, _ := filepath.EvalSymlinks(sandbox(t))
	sub := filepath.Join(d, "member")
	mkdir(t, sub)
	at := time.Now()
	for _, tc := range []struct {
		base, name, dir, tool string
		kind                  Kind
		ok                    bool
	}{
		{sub, "node_modules", d, "node", Dependency, true}, {d, "target", sub, "cargo", Build, true}, {sub, "dist", d, "script", Build, true}, {sub, "node_modules", d, "script", Dependency, false},
	} {
		i := Item{Kind: tc.kind, Project: Project{Root: d}, Path: filepath.Join(tc.base, tc.name)}
		a := action{At: at, Dir: tc.dir, What: tc.tool}
		if (matchOrigin(i, at, []action{a}, "codex") != nil) != tc.ok {
			t.Fatal(tc)
		}
	}
	mkdir(t, filepath.Join(sub, ".git"))
	if sameProject(d, sub) {
		t.Fatal("nested repository")
	}
}
func TestSkippedCovered(t *testing.T) {
	h, _ := filepath.EvalSymlinks(sandbox(t))
	d := filepath.Join(h, "Documents/p")
	write(t, filepath.Join(d, "package.json"), "{}")
	write(t, filepath.Join(h, "Library/Application Support/JetBrains/IDE/options/recentProjects.xml"), `<root><entry key="$USER_HOME$/Documents/p"/></root>`)
	if Run(h, appdir.Config{Roots: []string{d}}, nil).Skipped != 0 {
		t.Fatal("covered")
	}
}

func TestUnknownManifest(t *testing.T) {
	if len(shellActions("cargo build --manifest-path $P", "/tmp", time.Now())) != 0 {
		t.Fatal("unknown manifest")
	}
}
