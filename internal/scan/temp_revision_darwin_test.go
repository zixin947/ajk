package scan

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/testenv"
)

func TestRecheckCreation(t *testing.T) {
	for _, spec := range []string{"tree", "two", "partial", "different", "listing", "truncated", "two-output", "script", "delete", "reassign", "nested", "heredoc", "multi", "duplicate", "wrapper", "printed", "no-code-single", "missing", "failed", "set", "parent", "alone", "silent", "direct-truncated", "conditional", "loop", "subshell", "substitution", "function", "success", "later", "together"} {
		t.Run(spec, func(t *testing.T) {
			testenv.Home(t)
			base := t.TempDir()
			t.Setenv("TMPDIR", base)
			root := filepath.Join(base, "demo.ABCD")
			at := time.Now().Add(-time.Second)
			mustTemp(t, os.Mkdir(root, 0700))
			cmd := "mkdir " + root
			output := "Process exited with code 0\nOutput:\n"
			switch spec {
			case "tree", "two", "partial", "different":
				for _, dir := range []string{root, base + "/demo.EFGH"} {
					if dir != root {
						if spec != "two" && spec != "different" {
							continue
						}
						mkdir(t, dir)
					}
					for _, name := range []string{"home", "tmp", "bin", "x"} {
						if name == "x" && (spec == "partial" || dir != root && spec == "different") {
							continue
						}
						mkdir(t, dir+"/"+name)
					}
				}
				cmd = "L=$(mktemp -d " + base + `/demo.XXXX); chmod 755 "$L"; echo "$L" > ` + base + `/demo.path; mkdir -p "$L"/{home,tmp,bin,x}; cat > "$L/x/env.sh" <<EOF
example
EOF
ls -d /tmp/*`
				output = root
			case "listing", "truncated", "two-output", "script", "delete", "reassign", "nested", "heredoc":
				cmd = "L=$(mktemp -d " + base + "/demo.XXXX); "
				output = root
				switch spec {
				case "truncated":
					output += "\n[output truncated]"
				case "two-output":
					output += "\n" + base + "/demo.XYZZ"
				case "script":
					cmd += "sh run.sh; "
				case "delete":
					cmd += `find "$L" -delete; `
				case "reassign":
					cmd += "L=/tmp/elsewhere; "
				case "nested":
					cmd += `echo "$(rm -rf "$L")"; `
				case "heredoc":
					cmd += "cat <<EOF\nhi\nEOF\n"
				}
				cmd += "ls -d " + base + "/demo.*"
			case "multi", "duplicate", "no-code-single":
				mkdir(t, root+"/one")
				mkdir(t, root+"/two")
				cmd = "mkdir -p " + root + "/{one,two}"
				output = ""
				if spec == "duplicate" {
					cmd = "mkdir -p " + root + "/{one,one}"
				}
				if spec == "no-code-single" {
					cmd = "mkdir -p " + root + "/one"
				}
			case "printed":
				cmd = "mktemp -d " + strings.TrimSuffix(root, "ABCD") + "XXXX"
				output = "Process exited with code 1\nOutput:\n" + root
			case "wrapper":
				output = "Script completed\nOutput:\n"
			case "missing":
				output = ""
			case "failed":
				output = "Process exited with code 1"
			case "set":
				cmd = "set -e; false; " + cmd
			case "parent":
				time.Sleep(60 * time.Millisecond)
				mkdir(t, root+"/build")
				cmd = "sleep 1; mkdir -p " + root + "/build"
			case "alone":
				cmd = "mkdir -p " + root
			case "silent", "later", "direct-truncated":
				if spec == "direct-truncated" {
					output += root + "\n[output truncated]"
				}
				cmd = "mktemp -d " + strings.TrimSuffix(root, "ABCD") + "XXXX"
			case "conditional":
				cmd = "false || true; " + cmd
			case "loop":
				cmd = "while false;do :;done; " + cmd
			case "function":
				cmd = "f(){ :; }; " + cmd
			case "substitution":
				cmd = "v=$(false); " + cmd
			case "subshell":
				cmd = "(true); " + cmd
			case "together":
				mkdir(t, root+"/build")
				cmd = "mkdir -p " + root + "/build"
			}
			var tab recordTable
			send := func(typ, cmd, out string, when time.Time) {
				args, _ := json.Marshal(map[string]string{"cmd": cmd})
				b, _ := json.Marshal(map[string]any{"type": "response_item", "timestamp": when, "payload": map[string]string{"type": typ, "name": "exec_command", "call_id": "abc", "arguments": string(args), "output": out}})
				temporaryCalls(&tab, "codex", b)
			}
			send("function_call", cmd, "", at)
			send("function_call_output", "", output, time.Now())
			if spec == "tree" || spec == "different" || spec == "two" || spec == "partial" {
				send("function_call", "ls "+root, "", time.Now())
				send("function_call_output", "", "Process exited with code 0\nOutput:\n", time.Now())
			}
			if spec == "later" {
				send("function_call", "ls "+root, "", time.Now())
				send("function_call_output", "", output, time.Now())
			}
			s := newScanner()
			collectTemps(s, Item{Path: "session"}, tab)
			resolveTemps(s)
			if (len(s.temps) > 0) != (spec == "printed") {
				t.Fatal("wrong attribution")
			}
		})
	}
}
func TestRecheckNoWhole(t *testing.T) {
	testenv.Home(t)
	i, _ := TempFixture(t)
	mustTemp(t, exec.Command("/usr/bin/sqlite3", filepath.Join(i.ActivityRoot, "private.bin"), "CREATE TABLE sample(k); INSERT INTO sample VALUES(1);").Run())
	v := i
	v.Path = i.ActivityRoot
	rows := tempItems(t.Context(), v, futureTemp, map[string]tempRecord{})
	if len(rows) != 1 || rows[0].Path != i.Path {
		t.Fatal("expected only verified cache")
	}
	for _, row := range rows {
		if row.Path == v.Path {
			t.Fatal("whole offered")
		}
	}
}

func ConcurrentFixture(t *testing.T, mode string) ([]Item, string) {
	h := testenv.Home(t)
	base := t.TempDir()
	t.Setenv("TMPDIR", base)
	root := filepath.Join(base, "test.ABCD")
	cmd := strings.ReplaceAll(map[string]string{
		"move-du-tree": `D=$(mktemp -d BASE/test.XXXX); mkdir -p "$D"/{bin,src}; sleep 0.5; mv "$D" BASE/moved; ls -d BASE/test.*`,
		"direct-tree":  `mktemp -d BASE/test.XXXX; rmdir BASE/test.????; sleep 0.5; ls -d BASE/test.*`,
		"printed-tree": `D=$(mktemp -d BASE/test.XXXX); echo "$D"; mkdir -p "$D"/{bin,src}; sleep 2; rmdir "$D/bin" "$D/src" "$D"`,
		"silent-tree":  `D=$(mktemp -d BASE/test.XXXX); mkdir -p "$D"/{bin,src}; sleep 0.5; mv "$D" BASE/moved`,
		"listing":      `D=$(mktemp -d BASE/test.XXXX); sleep 0.3; rmdir "$D"; ls -d BASE/test.*`,
		"masked":       `sleep 0.3; mkdir BASE/test.ABCD; ls BASE/test.ABCD`,
		"control":      `mkdir BASE/test.ABCD && echo ok`,
	}[mode], "BASE", base)
	if strings.HasPrefix(mode, "python") || mode == "external-tree" {
		cleanup := `python3 -c 'import shutil,sys; shutil.rmtree(sys.argv[1])' "$D"`
		if mode == "external-tree" {
			script := filepath.Join(base, "cleanup.sh")
			write(t, script, "#!/bin/bash\n/bin/rm -r -- \"$1\"\n")
			cleanup = script + ` "$D"`
			mustTemp(t, os.Chmod(script, 0700))
		}
		cmd = `D=$(mktemp -d ` + base + `/test.XXXX); mkdir -p "$D"/{bin,src}; sleep 2; ` + cleanup
		if mode == "python-list-tree" || mode == "python-du-tree" || mode == "python-ls-tree" {
			cmd += "; ls -d " + base + "/test.*"
		}
	}
	other := func() string {
		u, e := exec.Command("/bin/bash", "-c", strings.ReplaceAll(`U=$(mktemp -d BASE/test.XXXX); mkdir -p "$U"/{bin,src}; echo "$U"`, "BASE", base)).Output()
		mustTemp(t, e)
		return strings.TrimSpace(string(u))
	}
	if mode == "python-first-tree" {
		root = other()
	}
	at := time.Now()
	proc := exec.Command("/bin/bash", "-c", cmd)
	var out strings.Builder
	proc.Stdout = &out
	mustTemp(t, proc.Start())
	if mode != "control" {
		time.Sleep(70 * time.Millisecond)
		if strings.HasSuffix(mode, "-tree") {
			if mode != "python-first-tree" {
				root = other()
			}
		} else {
			mustTemp(t, os.Mkdir(root, 0700))
		}
	}
	file := filepath.Join(root, "npm/_cacache/content-v2", npmObject("demo"))
	if mode != "control" {
		write(t, file, "demo")
	}
	mustTemp(t, proc.Wait())
	end := time.Now()
	if mode == "direct-tree" && (strings.Count(out.String(), "\n") != 2 || !strings.HasSuffix(out.String(), root+"\n")) {
		t.Fatal("expected direct and listed roots")
	}
	if mode == "control" {
		write(t, file, "demo")
	}
	args, _ := json.Marshal(map[string]string{"cmd": cmd})
	log := filepath.Join(h, "session.jsonl")
	a, _ := json.Marshal(map[string]any{"timestamp": at, "type": "response_item", "payload": map[string]string{"type": "function_call", "name": "exec_command", "call_id": "a", "arguments": string(args)}})
	b, _ := json.Marshal(map[string]any{"timestamp": end, "type": "response_item", "payload": map[string]string{"type": "function_call_output", "call_id": "a", "output": "Process exited with code 0\nOutput:\n" + out.String()}})
	data := string(a) + "\n" + string(b) + "\n"
	if strings.HasSuffix(mode, "-du-tree") || mode == "python-ls-tree" {
		next := "du -sk " + root
		if mode == "python-ls-tree" {
			next = "ls -la " + root
		}
		begin := time.Now()
		result, e := exec.Command("/bin/bash", "-c", next).Output()
		mustTemp(t, e)
		arg, _ := json.Marshal(map[string]string{"cmd": next})
		x, _ := json.Marshal(map[string]any{"timestamp": begin, "type": "response_item", "payload": map[string]string{"type": "function_call", "name": "exec_command", "call_id": "b", "arguments": string(arg)}})
		y, _ := json.Marshal(map[string]any{"timestamp": time.Now(), "type": "response_item", "payload": map[string]string{"type": "function_call_output", "call_id": "b", "output": "Process exited with code 0\nOutput:\n" + string(result)}})
		data += string(x) + "\n" + string(y) + "\n"
	}
	write(t, log, data)
	s := newScanner()
	s.home = h
	s.inventoryRoots = []string{base}
	// Valid cache objects now qualify independently. Add an unverified
	// note so a mistaken attribution would expose a manual trash action.
	if mode != "control" {
		write(t, filepath.Join(root, "npm/_cacache/content-v2/note.md"), "keep")
	}
	r := Item{Path: log, Agent: "codex"}
	table, _, e := readRecord(t.Context(), r, recordTable{})
	mustTemp(t, e)
	collectTemps(s, r, table)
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
	return s.result.Items, file
}

func TestCapturedOutput(t *testing.T) {
	base := t.TempDir()
	t.Setenv("TMPDIR", base)
	pattern := filepath.Join(base, "test.XXXX")
	root := filepath.Join(base, "test.ABCD")
	for _, tc := range []struct {
		suffix string
		want   bool
	}{
		{`echo "$D"; ls -la "$D"; find "$D" -type f`, true}, {`echo "$D"; find /tmp`, true}, {`echo "$D"; echo /tmp/test.*`, true}, {`echo "$D"`, true}, {`printf '%s\n' "${D}"`, true}, {`echo '$D'`, false},
		{`echo "$D"; ls -d ` + base + "/test.*", true},
		{`find ` + base + ` -name 'test.*'; echo "$D"`, false},
		{`echo ` + base + `/test.*`, false}, {`D=other; echo "$D"`, false},
	} {
		a := creationArgs("D=$(mktemp -d " + pattern + "); " + tc.suffix)[pattern]
		if !a.Template || !a.Captured || a.Printed != tc.want {
			t.Error(tc.suffix)
		}
		a.Path = pattern

		a.Finished = time.Now()
		if creationConfirmed(a, root) {
			t.Fatal("missing output accepted")
		}
		a.Result = root
		if creationConfirmed(a, root) != tc.want {
			t.Fatal("printer mismatch")
		}
	}
}
func TestNestedCommandOutput(t *testing.T) {
	text := "/iso\n/private/tmp/test.ABCD\nPrevious HEAD"
	obj, _ := json.Marshal(map[string]any{"output": text, "chunk_id": "demo", "wall_time_seconds": 0.9, "exit_code": 0})

	for _, data := range []string{text, string(obj)} {
		array, _ := json.Marshal([]map[string]string{{"type": "input_text", "text": "Script completed\nOutput:\n"}, {"type": "input_text", "text": data}})
		encoded, _ := json.Marshal(string(array))
		for _, raw := range [][]byte{array, encoded} {
			got := commandOutput(raw)
			if strings.TrimSpace(got) != text {
				t.Fatal("incorrect transport decoding", got)
			}
		}
	}
	if unwrapOutput(`plain\n/tmp/a`) != `plain\n/tmp/a` {
		t.Fatal("literal escapes changed")
	}
}

func TestBusinessJSON(t *testing.T) {
	for _, data := range []string{`{"kind":"business","stdout":"\/tmp\/test.ABCD"}`, `{"output":"\/tmp\/test.ABCD"}`} {
		raw, _ := json.Marshal("Process exited with code 0\nOutput:\n" + data)
		got := commandOutput(raw)
		if got != data {
			t.Fatal("business data unpacked")
		}
	}
}

func TestTreeOutputConstraint(t *testing.T) {
	base := t.TempDir()
	t.Setenv("TMPDIR", base)
	root := filepath.Join(base, "demo.ABCD")
	at := time.Now().Add(-time.Second)
	mkdir(t, root)
	mkdir(t, root+"/a")
	mkdir(t, root+"/b")
	for _, tc := range []struct {
		tail, output string
		want         bool
	}{
		{"", root, false}, {`echo "$D"`, root, true}, {`echo "$D"`, root + "\n[output truncated]", false}, {`echo "$D"`, root + "\n" + base + "/demo.XYZZ", false}, {"", base + "/demo.XYZQ", false}, {"", root + "\n" + base + "/demo.XYZQ/file", false},
		{`. "$D/env.sh"`, root, false}, {`. "$D/env.sh"`, "", false}, {`trap 'rm -rf "$D"' EXIT`, "", false}, {`mv "$D" elsewhere`, "", false}, {`rm -rf "$D"`, "", false},
		{`find "$D" -delete`, "", false}, {`cat <<EOF
rm "$D"
EOF`, "", false},
	} {
		var r recordTable
		cmd := "D=$(mktemp -d " + base + `/demo.XXXX); mkdir -p "$D"/{a,b}; ` + tc.tail
		for _, ev := range []map[string]any{
			{"type": "assistant", "timestamp": at, "message": map[string]any{"content": []any{map[string]any{"type": "tool_use", "name": "Bash", "id": "x", "input": map[string]string{"command": cmd}}}}},
			{"type": "user", "timestamp": time.Now(), "message": map[string]any{"content": []any{map[string]any{"type": "tool_result", "tool_use_id": "x", "content": tc.output, "is_error": false}}}},
		} {
			b, _ := json.Marshal(ev)
			temporaryCalls(&r, "claudecode", b)
		}
		s := newScanner()
		collectTemps(s, Item{Path: "session"}, r)
		resolveTemps(s)
		if (len(s.temps) > 0) != tc.want {
			t.Error(tc.tail, tc.output)
		}
	}
}
