package safety

import (
	"encoding/json"
	"github.com/zixin947/ajk/internal/scan"
	"golang.org/x/sys/unix"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHolderPrivacy(t *testing.T) {
	for _, tc := range []struct{ exe, script, why string }{
		{"/bin/zsh", "", "terminal"}, {"/usr/libexec/foo", "", "system"}, {"/Applications/Visual Studio Code.app/Contents/Frameworks/Code Helper.app/Contents/MacOS/helper", "", "editor"}, {"/bin/node", "/cli/codex", "agent"}, {"/bin/codex-atelier", "", ""}, {"/bin/claude-notes", "", ""}, {"/bin/node", "/bin/vite", ""},
	} {
		h := describe(tc.exe, []string{tc.script, "--token=SECRET"}, "/bin")
		b, _ := json.Marshal(h)
		if h.Why != tc.why || strings.Contains(string(b), "SECRET") {
			t.Fatal(tc, h)
		}
	}
	if h := holder(os.Getpid(), "/"); h.Why != "self" || h.Started == "" {
		t.Fatal(h)
	}
}
func TestCurrentCommand(t *testing.T) {
	if commandInfo(os.Getpid(), "/").Name == "" {
		t.Fatal("unreadable")
	}
}

func TestNoArgumentDisclosure(t *testing.T) {
	for _, args := range [][]string{{"--token", "FAKE_SECRET"}, {"-e", "FAKE_SECRET"}, {"/tmp/vite.js", "--api-key=FAKE_SECRET"}, {"https://localhost/FAKE_SECRET"}} {
		b, _ := json.Marshal(describe("/bin/node", args, "/tmp"))
		if strings.Contains(string(b), "FAKE_SECRET") {
			t.Fatal("argument leak")
		}
	}
}

func TestKnownHosts(t *testing.T) {
	for _, name := range []string{"T3 Code (Nightly)", "ChatGPT", "Codex Computer Use", "ChatGPT for Chrome", "Claude (Beta)", "Codex Preview", "Codex Canary", "Codex Dev"} {
		if h := describe("/Applications/"+name+".app/Contents/Resources/helper", nil, "/tmp"); h.Why != "agent" {
			t.Error(name)
		}
	}
	for _, exe := range []string{"/bin/agy", "/bin/codex-cli", "/bin/codex-code-mode-host", "/h/.local/share/claude/versions/2.0", "/h/.local/share/cursor-agent/bin/tool", "/h/.codex/bin/host", "/h/@openai/codex/bin/tool", "/h/@anthropic-ai/helper"} {
		if describe(exe, nil, "/tmp").Why != "agent" {
			t.Error(exe)
		}
	}
	for _, exe := range []string{"/Library/Apple/bin/daemon", "/Library/Developer/PrivateFrameworks/remotepairingd"} {
		if describe(exe, nil, "/tmp").Why != "system" {
			t.Error(exe)
		}
	}
	for _, tc := range []struct{ exe, args, name string }{
		{"/bin/node", "--token abc script.js", "script"},
		{"/bin/node", "--token ab/cd", "node"},
		{"/bin/node", "--key=/x/y", "node"},
		{"/bin/node", "--max-old-space-size=512 x.js", "x"},
		{"/bin/python", "-m uvicorn", "uvicorn"},
		{"/bin/java", "-cp whatever org.gradle.GradleDaemon", "GradleDaemon"},
		{"/Python.framework/Versions/3/Python.app/Contents/MacOS/Python", "-m uvicorn", "uvicorn"},
		{"/projects/claude/node_modules/.bin/vite", "", "vite"},
	} {
		h := describe(tc.exe, strings.Fields(tc.args), "/tmp")
		if h.Why != "" || h.Name != tc.name || h.App {
			t.Error(tc, h)
		}
	}
}

func TestHolderAlias(t *testing.T) {
	d, e := filepath.EvalSymlinks(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	alias := filepath.Join(t.TempDir(), "alias")
	if e = os.Symlink(d, alias); e != nil {
		t.Fatal(e)
	}
	i := Inspector{paths: map[string]bool{d: true}, owners: map[string][]int{filepath.Join(d, "file"): {os.Getpid()}}}
	item := scan.Item{Path: alias, Protected: "正被占用"}
	i.Attach(&item)
	if len(item.Holders) != 1 || !i.Occupied(alias) {
		t.Fatal(item.Holders)
	}
}
func TestLongAgentArgs(t *testing.T) {
	args := append(strings.Fields(strings.Repeat("--flag ", 12)), "/x/@anthropic-ai/claude-code/cli.js")
	h := describe("/bin/node", args, "/")
	if h.Name != "Claude Code" || h.Why != "agent" {
		t.Fatal(h)
	}
	if class("Visual Studio Code - Insiders") != "editor" {
		t.Fatal("insiders")
	}
}
func TestProcessRelationships(t *testing.T) {
	names := map[int]string{900001: "host", 900002: "npm", 900003: "vite"}
	tree := processTree{byPID: map[int]*unix.KinfoProc{}, children: map[int][]int{}, command: func(pid int, root string) scan.Holder { return describe("/bin/"+names[pid], nil, root) }}
	for pid := 900001; pid <= 900003; pid++ {
		p := &unix.KinfoProc{}
		p.Proc.P_starttime.Sec = 1
		p.Eproc.Ucred.Uid = uint32(os.Getuid())
		p.Eproc.Tdev = -1
		parent := pid - 1
		if pid == 900001 {
			parent = 1
		}
		p.Eproc.Ppid = int32(parent)
		tree.byPID[pid] = p
		tree.children[parent] = append(tree.children[parent], pid)
	}
	if h := tree.holder(900003, "/tmp"); !h.CanStop || !h.Orphan {
		t.Fatal(h)
	}
	names[900003] = "claude"
	if h := tree.holder(900001, "/tmp"); h.CanStop || h.Why != "agent" {
		t.Fatal(h)
	}
	names[900003] = "zsh"
	if h := tree.holder(900001, "/tmp"); !h.CanStop {
		t.Fatal(h)
	}
	tree.byPID[900003].Eproc.Tdev = 42
	if h := tree.holder(900001, "/tmp"); h.Why != "terminal" {
		t.Fatal(h)
	}
	names[900001] = "claude"
	names[900002] = "zsh"
	names[900003] = "vite"
	if h := tree.holder(900003, "/tmp"); !h.CanStop || h.Orphan || h.StartedBy != "Claude Code" {
		t.Fatal(h)
	}
	names[900001] = "host"
	tree.byPID[900002].Eproc.Tdev = 42
	if h := tree.holder(900003, "/tmp"); h.StartedBy != "" || h.Orphan {
		t.Fatal(h)
	}
}

func TestLockProgramState(t *testing.T) {
	for _, tc := range []struct {
		occupied, unknown bool
		want              string
	}{{true, false, "running"}, {false, true, "unknown"}, {false, false, "stopped"}} {
		path := t.TempDir()
		item := scan.Item{Kind: scan.Worktree, WorkspaceState: "locked", Path: path}
		i := Inspector{unknown: tc.unknown, paths: map[string]bool{path: tc.occupied}}
		i.Attach(&item)
		if item.ProgramState != tc.want || len(item.Holders) != 0 {
			t.Fatal(item)
		}
	}
}
