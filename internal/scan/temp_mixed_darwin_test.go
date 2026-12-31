package scan

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/testenv"
)

func mixedTemp(t testing.TB, index int) (*scanner, string, string) {
	t.Helper()
	home := testenv.Home(t)
	base := t.TempDir()
	t.Setenv("TMPDIR", base)
	at := time.Now().Add(-time.Second)
	names := []string{"lab-review.ABCD", "lab-evidence.Abcd12", "lab-complete.Ab12", "lab-final.Abcd1234", "lab-brew.Abcd12"}
	root := filepath.Join(base, names[index])
	mustTemp(t, os.Mkdir(root, 0700))
	for _, child := range []string{"bin", "src", "home", "tmp", "x"} {
		mustTemp(t, os.Mkdir(filepath.Join(root, child), 0700))
	}
	cmds := []string{"mktemp -d " + base + "/lab-review.XXXX", "L=$(mktemp -d " + base + "/lab-evidence.XXXXXX); chmod 755 \"$L\"; echo \"$L\"; mkdir -p \"$L\"/{bin,src,home,tmp,x}; cat > \"$L/x/env.sh\" <<EOF\nexample\nEOF\nls -d /tmp/*", "git status -sb; mktemp -d " + base + "/lab-complete.XXXX; git switch -c branch", "pwd; git log -1; mktemp -d " + base + "/lab-final.XXXXXXXX; cd src", "git status; mktemp -d " + base + "/lab-brew.XXXXXX; pwd"}
	agent := "codex"
	input := "text(await tools.exec_command({cmd:`" + cmds[index] + "`}))"
	if index == 4 {
		input = "await eval(load(\"Y\"))(`" + cmds[index] + "`)"
	}
	call := map[string]any{"timestamp": at, "type": "response_item", "payload": map[string]string{"type": "custom_tool_call", "name": "exec", "call_id": "a", "input": input}}
	result := map[string]any{"timestamp": time.Now(), "type": "response_item", "payload": map[string]any{"type": "custom_tool_call_output", "call_id": "a", "output": []map[string]string{{"type": "input_text", "text": "Script completed\nWall time 0.4 seconds\nOutput:\n"}, {"type": "input_text", "text": root + "\n"}}}}
	if index < 2 {
		agent = "claudecode"
		call = map[string]any{"timestamp": at, "type": "assistant", "message": map[string]any{"content": []any{map[string]any{"type": "tool_use", "name": "Bash", "id": "a", "input": map[string]string{"command": cmds[index]}}}}}
		result = map[string]any{"timestamp": time.Now(), "type": "user", "message": map[string]any{"content": []any{map[string]any{"type": "tool_result", "tool_use_id": "a", "is_error": false, "content": root}}}}
	}
	session := filepath.Join(home, "session.jsonl")
	a, _ := json.Marshal(call)
	b, _ := json.Marshal(result)
	data := string(a) + "\n" + string(b) + "\n"
	mustTemp(t, os.WriteFile(session, []byte(data), 0600))
	r := Item{Agent: agent, Path: session}
	table, _, err := readRecord(t.Context(), r, recordTable{})
	mustTemp(t, err)
	s := newScanner()
	s.home = home
	collectTemps(s, r, table)
	put := func(rel string) {
		p := filepath.Join(root, rel)
		mustTemp(t, os.MkdirAll(filepath.Dir(p), 0700))
		mustTemp(t, os.WriteFile(p, []byte("demo"), 0600))
	}
	put("notes/report.png")
	if !strings.HasPrefix(t.Name(), "Benchmark") {
		dir := filepath.Join(root, "sweep-perf", "build-cache")
		for n := range 256 {
			mustTemp(t, os.MkdirAll(filepath.Join(dir, fmt.Sprintf("%02x", n)), 0700))
		}
		mustTemp(t, os.WriteFile(filepath.Join(dir, "README"), []byte(goCacheReadme), 0600))
		put("sweep-perf/build-cache/" + goObject("demo"))
	}
	put("scripts/run.sh")
	put("cache/npm/_cacache/content-v2/" + npmObject("demo"))
	put("cache/pip/http-v2/a/b/c/d/e/" + strings.Repeat("a", 56) + ".body")
	put("home/code/node_modules/.package-lock.json")
	put("home/code/node_modules/demo/package.json")
	put("home/code/node_modules/demo/index.js")
	put("home/.venv/pyvenv.cfg")
	put("home/.venv/lib/python/site-packages/demo.py")
	put("home/.venv/bin/python")
	put("cache/mod/cache/download/example.org/demo/@v/v1.0.0.zip")
	put("cache/cargo/registry/cache/index/demo-1.0.crate")
	put("home/app/target/.rustc_info.json")
	put("home/app/Cargo.toml")
	put("home/app/target/debug/deps/demo.rlib")
	put("uv/CACHEDIR.TAG")
	mustTemp(t, os.MkdirAll(filepath.Join(root, "uv/wheels-v5"), 0700))
	put("uv/archive-v0/abc/demo/__init__.py")
	put("uv/archive-v0/abc/demo.dist-info/RECORD")
	mustTemp(t, os.WriteFile(filepath.Join(root, "uv/archive-v0/abc/demo.dist-info/RECORD"), []byte(wheelRecord("demo/__init__.py", "demo")), 0600))
	outside := filepath.Join(home, "unique")
	mustTemp(t, os.WriteFile(outside, []byte("keep"), 0600))
	for k := 0; k < 32; k++ {
		put(fmt.Sprintf("src/%d/.git/HEAD", k))
		mustTemp(t, os.Symlink(outside, filepath.Join(root, "home/code/node_modules", fmt.Sprintf("link%d", k))))
	}
	return s, root, outside
}

func MixedItems(t testing.TB, index int) ([]Item, string, string) {
	s, root, outside := mixedTemp(t, index)
	old := tempNow
	tempNow = futureTemp
	defer func() { tempNow = old }()
	appendTemps(s, nil)
	for n := range s.result.Items {
		i := &s.result.Items[n]
		i.LastActivity = i.LastActivity.Add(-10 * 24 * time.Hour)
		i.ProjectActivity = i.LastActivity.UTC().Format(time.RFC3339Nano)
	}
	s.result.InteractiveDefaults(nil)
	return s.result.Items, root, outside
}

func TestTempFiveLayouts(t *testing.T) {
	for n := range 5 {
		items, _, _ := MixedItems(t, n)
		var names []string
		for _, i := range items {
			if i.DeleteMode == Trash && !i.DefaultSelected && i.Notice == tempManualNotice {
				continue
			}
			if !i.DefaultSelected || i.DeleteMode != Permanent {
				t.Fatal(i.Notice)
			}
			names = append(names, filepath.Base(i.Path))
		}
		if len(names) != 3 {
			t.Errorf("layout %d: %v", n, names)
		}
	}
}

func TestTempAmbiguous(t *testing.T) {
	s, _, _ := mixedTemp(t, 3)
	c := s.tempCalls[0]
	c.session += "other"
	s.tempCalls = append(s.tempCalls, c)
	resolveTemps(s)
	if len(s.temps) != 0 {
		t.Fatal("ambiguous")
	}
	s.tempCalls = s.tempCalls[:1]
	s.tempCalls[0].At = time.Now().Add(time.Hour)
	resolveTemps(s)
	if len(s.temps) != 0 {
		t.Fatal("birth")
	}
}
func TestTempRepo(t *testing.T) {
	wholeAllowed := func(dir string) bool {
		tree, e := inspectTemp(t.Context(), dir, futureTemp(), false)
		return e == nil && !tree.wholeBlocked
	}
	home := testenv.Home(t)
	run := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = home
		if out, e := cmd.CombinedOutput(); e != nil {
			t.Fatal(string(out))
		}
	}
	run("init", "-q")
	run("-c", "user.name=test", "-c", "user.email=test@example.invalid", "commit", "--allow-empty", "-qm", "initial")
	if wholeAllowed(home) {
		t.Fatal("unpushed")
	}
	run("update-ref", "refs/remotes/origin/main", "HEAD")
	if wholeAllowed(home) {
		t.Fatal("even clean Git repositories must stay")
	}
	mustTemp(t, os.WriteFile(filepath.Join(home, "new"), nil, 0600))
	if wholeAllowed(home) {
		t.Fatal("untracked")
	}
}

func BenchmarkMixedTemp100k(b *testing.B) {
	s, root, _ := mixedTemp(b, 2)
	old := tempNow
	tempNow = futureTemp
	b.Cleanup(func() { tempNow = old })
	dir := filepath.Join(root, "build-cache")
	for n := range 256 {
		mustTemp(b, os.MkdirAll(filepath.Join(dir, fmt.Sprintf("%02x", n)), 0700))
	}
	mustTemp(b, os.WriteFile(filepath.Join(dir, "README"), []byte(goCacheReadme), 0600))
	for n := range 100000 {
		data := fmt.Sprint(n)
		mustTemp(b, os.WriteFile(filepath.Join(dir, goObject(data)), []byte(data), 0600))
	}
	b.ResetTimer()
	for range b.N {
		s.temps = nil
		s.result = Result{}
		appendTemps(s, nil)
		n := 0
		for _, item := range s.result.Items {
			if item.DeleteMode == Permanent {
				n++
			}
		}
		if n != 3 {
			b.Fatalf("got %d", len(s.result.Items))
		}
	}
}

func TestTempHardLinks(t *testing.T) {
	home := testenv.Home(t)
	root := t.TempDir()
	p := filepath.Join(root, "file")
	mustTemp(t, os.WriteFile(p, []byte("1234"), 0600))
	mustTemp(t, os.Link(p, filepath.Join(root, "copy")))
	tree, e := inspectTemp(t.Context(), root, futureTemp(), false)
	mustTemp(t, e)
	if tree.bytes != 4 || tree.free != 4 {
		t.Fatal(tree.bytes, tree.free)
	}
	mustTemp(t, os.Link(p, filepath.Join(home, "outside")))
	tree, e = inspectTemp(t.Context(), root, futureTemp(), false)
	mustTemp(t, e)
	if tree.bytes != 4 || tree.free != 0 {
		t.Fatal("shared bytes counted")
	}
}
