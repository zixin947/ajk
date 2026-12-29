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
	if notice, block := (Item{Kind: Build, Path: p}).Ownership(t.Context()); block != "" || notice == "" {
		t.Error("an unignored output needs a notice", notice, block)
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
	// Tauri builds in src-tauri, wherever in the project it was run from.
	tauri := Item{Kind: Build, Project: Project{Root: d}, Path: filepath.Join(sub, "target")}
	if matchOrigin(tauri, at, shellActions("cargo tauri build", d, at), "codex") == nil || matchOrigin(tauri, at, shellActions("cargo build", d, at), "codex") != nil {
		t.Fatal("tauri")
	}
	mkdir(t, filepath.Join(sub, ".git"))
	if sameProject(d, d, sub) {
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
func TestShellForms(t *testing.T) {
	t.Setenv("HOME", "/home/u")
	for _, g := range []struct {
		dir  string
		cmds []string
	}{
		{"/p/web/.venv", []string{"uv sync --project web", "uv --directory web sync"}},
		{"/p/web", []string{"pushd web && npm ci"}},
		{"/home/u/x", []string{"cd ~/x; npm ci", "cd \"$HOME/x\"; npm ci", "cd ${HOME}/x; npm ci"}},
		{"", []string{"popd; npm ci", "if x; then cd a; fi; npm ci", "for i in a; do cd $i; npm ci; done", "fn(){ npm ci; }", "bash -c \"$cmd\"", "sudo npm ci", "npm create app"}},
		{"/p/.venv", []string{"uv run foo", "uv add foo"}},
		{"/p", []string{"{ npm ci; }", "if x; then npm ci; fi", "for i in a; do npm ci; done", "while x; do npm ci; done", "case a in a) npm ci;; esac", "OUT=$(npm run build)", "echo $(npm ci)", "corepack npm ci", "caffeinate -i npm ci", "gtimeout 3 npm ci", "nice npm ci", "exec npm ci", "timeout -k 5 60 npm ci", "env -u X npm ci", "bash -c 'npm ci'", "sh -c 'npm ci'", "zsh -lc 'npm ci'", "npm --loglevel=error ci", "cargo +nightly build", "cargo tauri build", "cargo tauri dev", "npm t", "pnpm dlx foo", "yarn dlx foo", "bun x foo", "python -m pytest"}},
	} {
		for _, cmd := range g.cmds {
			a := shellActions(cmd, "/p", time.Now())
			if g.dir == "" && len(a) > 0 || g.dir != "" && (len(a) != 1 || a[0].Dir != g.dir) {
				t.Error(cmd, a)
			}
		}
	}
}
func TestLinkedOrigins(t *testing.T) {
	h, _ := filepath.EvalSymlinks(sandbox(t))
	main := filepath.Join(h, "main")
	wt := filepath.Join(h, "wt")
	nested := filepath.Join(main, "nested")
	mkdir(t, filepath.Join(main, ".git"))
	write(t, filepath.Join(wt, ".git"), "gitdir: ../main/.git/worktrees/x")
	mkdir(t, filepath.Join(nested, ".git"))
	at := time.Now()
	for _, d := range []string{main, wt, nested} {
		sub := filepath.Join(d, "sub")
		mkdir(t, sub)
		for _, cmd := range []string{"npm ci", "gradlew assemble", "gradle build", "mvn package"} {
			name, kind := "build", Build
			if cmd == "npm ci" {
				name, kind = "node_modules", Dependency
			} else if cmd == "mvn package" {
				name = "target"
			}
			for _, src := range []string{main, wt, nested} {
				i := Item{Path: filepath.Join(sub, name), Project: Project{Root: main}, Kind: kind}
				if (matchOrigin(i, at, shellActions(cmd, src, at), "codex") != nil) != (src == d) {
					t.Error(cmd, src, d)
				}
			}
		}
	}
}
