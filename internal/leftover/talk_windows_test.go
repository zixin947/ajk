package leftover

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/testenv"
)

// The user is heard wherever a session keeps what they wrote.
func TestWhereTheUserIsHeard(t *testing.T) {
	const no = "temp 不要删"
	text := func(s string) []any { return []any{map[string]any{"type": "text", "text": s}} }
	result := func(content any) map[string]any {
		return map[string]any{"type": "user", "message": map[string]any{"content": []any{map[string]any{"type": "tool_result", "tool_use_id": "x", "content": content}}}}
	}
	codex := func(parts ...string) map[string]any {
		var list []any
		for _, p := range parts {
			list = append(list, map[string]any{"text": p})
		}
		return map[string]any{"type": "response_item", "payload": map[string]any{"type": "message", "role": "user", "content": list}}
	}
	for name, c := range map[string]struct {
		agent string
		line  map[string]any
		stays bool
	}{
		"a message":                              {"claudecode", map[string]any{"type": "user", "message": map[string]any{"content": no}}, true},
		"a message in parts":                     {"claudecode", map[string]any{"type": "user", "message": map[string]any{"content": text(no)}}, true},
		"sent while it was at work":              {"claudecode", map[string]any{"type": "queue-operation", "operation": "enqueue", "content": no}, true},
		"taken from the queue":                   {"claudecode", map[string]any{"type": "queue-operation", "operation": "dequeue"}, false},
		"a note from a program":                  {"claudecode", map[string]any{"type": "queue-operation", "operation": "enqueue", "content": "<task-notification>" + no + "</task-notification>"}, false},
		"a no to a command":                      {"claudecode", result("The user doesn't want to proceed with this tool use. The tool use was rejected. To tell you how to proceed, the user said:\n" + no), true},
		"the same in parts":                      {"claudecode", result(text("The user doesn't want to proceed with this tool use. To tell you how to proceed, the user said:\n" + no)), true},
		"an answer":                              {"claudecode", result(`Your questions have been answered: "删哪些？"="` + no + `". You can now continue.`), true},
		"an older answer":                        {"claudecode", result(`User has answered your question: "删哪些？"="` + no + `".`), true},
		"what a command printed":                 {"claudecode", result("README: the user said: " + no), false},
		"what a program put in":                  {"claudecode", map[string]any{"type": "user", "isMeta": true, "message": map[string]any{"content": no}}, false},
		"codex":                                  {"codex", codex(no), true},
		"codex, with a picture":                  {"codex", codex("<image name=[Image #1]>", "</image>", no), true},
		"codex, after the state of the computer": {"codex", codex("<environment_context>\n<cwd>j:\\x</cwd>\n</environment_context>", no), true},
		"codex, only the state":                  {"codex", codex("<environment_context>\n" + no + "\n</environment_context>"), false},
	} {
		t.Run(name, func(t *testing.T) {
			j := newJob(t, c.agent)
			j.run(`curl -L https://example.com/sdk.zip -o temp/sdk.zip`)
			j.put(`temp\sdk.zip`, 40)
			c.line["cwd"] = j.from
			j.line(22*time.Second, c.line)
			j.end("好了。")
			if got := j.find(old, nil); (len(got) == 0) != c.stays {
				t.Error(got)
			}
		})
	}
}

// What the user does not let an agent delete is to stay, whether they give a
// reason or not. So is all that was there when they said "leave the rest alone".
func TestWhatTheUserDidNotAllow(t *testing.T) {
	const refused = "The user doesn't want to proceed with this tool use. The tool use was rejected (eg. if it was a file edit, the new_string was NOT written to the file)."
	for name, c := range map[string]struct {
		agent, command, back, after string
		stays                       bool
	}{
		"nothing said":               {"claudecode", "", "", "", false},
		"it was run":                 {"claudecode", "ls temp", "sdk.zip", "", false},
		"refused without a word":     {"claudecode", "rm -rf temp", refused + " STOP what you are doing and wait for the user to tell you how to proceed.", "", true},
		"refused with one":           {"claudecode", "rm -rf temp", refused + " To tell you how to proceed, the user said:\n先别删，我还要用", "", true},
		"refused, PowerShell":        {"claudecode", "Remove-Item -Recurse temp", refused, "", true},
		"refused, something else":    {"claudecode", "ls temp", refused, "", false},
		"codex, refused":             {"codex", "rm -rf temp", "exec command rejected by user", "", true},
		"codex, stopped":             {"codex", "rm -rf temp", "aborted by user after 3.1s", "", true},
		"answered with 否":            {"claudecode", "ls", `Your questions have been answered: "要删掉 temp 吗？"="否". You can now continue with these answers in mind.`, "", true},
		"answered with no":           {"claudecode", "ls", `Your questions have been answered: "Delete temp?"="No". You can now continue with these answers in mind.`, "", true},
		"answered with yes":          {"claudecode", "ls", `Your questions have been answered: "Delete temp?"="Yes". You can now continue with these answers in mind.`, "", false},
		"the rest is to stay":        {"claudecode", "", "", "只删 build，其他的都不要动", true},
		"codex, the rest":            {"codex", "", "", "只删 build，其他的都不要动", true},
		"nothing in the project":     {"claudecode", "", "", "这个项目里的文件一个都不要删", true},
		"nothing in it, by its path": {"claudecode", "", "", "$R$ 里的东西都不要删", true},
	} {
		t.Run(name, func(t *testing.T) {
			j := newJob(t, c.agent)
			j.run(`curl -L https://example.com/sdk.zip -o temp/sdk.zip`)
			j.put(`temp\sdk.zip`, 40)
			if c.command != "" && c.agent == "codex" {
				args, _ := json.Marshal(map[string]any{"cmd": c.command, "workdir": j.from})
				j.line(21*time.Second, map[string]any{"type": "response_item", "payload": map[string]any{"type": "function_call", "name": "exec_command", "arguments": string(args), "call_id": "x"}})
				j.line(22*time.Second, map[string]any{"type": "response_item", "payload": map[string]any{"type": "function_call_output", "call_id": "x", "output": c.back}})
			} else if c.command != "" {
				j.line(21*time.Second, map[string]any{"type": "assistant", "cwd": j.from, "message": map[string]any{"stop_reason": "tool_use", "content": []any{map[string]any{"type": "tool_use", "name": "Bash", "id": "x", "input": map[string]any{"command": c.command}}}}})
				j.line(22*time.Second, map[string]any{"type": "user", "cwd": j.from, "message": map[string]any{"content": []any{map[string]any{"type": "tool_result", "tool_use_id": "x", "content": c.back}}}})
			}
			j.end("好了。")
			if text := strings.ReplaceAll(c.after, "$R$", j.root); text != "" && c.agent == "codex" {
				j.line(30*time.Second, map[string]any{"type": "response_item", "payload": map[string]any{"type": "message", "role": "user", "content": []any{map[string]any{"text": text}}}})
			} else if text != "" {
				j.line(30*time.Second, map[string]any{"type": "user", "cwd": j.from, "message": map[string]any{"content": text}})
			}
			if got := j.find(old, nil); (len(got) == 0) != c.stays {
				t.Error(got)
			}
		})
	}
}

// Two programs may write at once, or one may stop in the middle.
func TestALineThatIsBroken(t *testing.T) {
	for name, cut := range map[string]func(line string) string{
		"cut off":       func(s string) string { return s[:len(s)-4] },
		"the end only":  func(s string) string { return s[strings.Index(s, "看看"):] },
		"two in one":    func(s string) string { return s[:len(s)-1] + s },
		"not cut":       func(s string) string { return s },
		"a wrong field": func(s string) string { return strings.Replace(s, `"type":"user"`, `"content":[1],"type":"user"`, 1) },
	} {
		for _, agent := range []string{"claudecode", "codex", "dsh"} {
			j := newJob(t, agent)
			j.run(`curl -L https://example.com/sdk.zip -o temp/sdk.zip`)
			j.put(`temp\sdk.zip`, 40)
			j.end("好了。")
			j.expect(j.find(old, nil), "temp")
			j.ask("看看\ntemp\\sdk.zip 不要删")
			last := &j.lines[len(j.lines)-1]
			*last = cut(*last)
			if j.expect(j.find(old, nil)); t.Failed() {
				t.Fatal(name, agent)
			}
		}
	}
}

// The user was away, and somebody else worked in the folder meanwhile.
func TestAnAgentThatWaitsIsNotAtWork(t *testing.T) {
	const minute = int64(60)
	for name, c := range map[string]struct {
		say  func(h *hearer, at func(int64))
		at   int64
		want bool
	}{
		"while it thinks":            {func(h *hearer, at func(int64)) { h.begin(); at(30 * minute) }, 20 * minute, true},
		"while it waits for a yes":   {func(h *hearer, at func(int64)) { h.begin(); at(600 * minute) }, 300 * minute, false},
		"while a command runs":       {func(h *hearer, at func(int64)) { h.begin(); h.open["a"] = 0; at(600 * minute) }, 300 * minute, true},
		"longer than any command":    {func(h *hearer, at func(int64)) { h.begin(); h.open["a"] = 0; at(3000 * minute) }, 1500 * minute, false},
		"after it came back to work": {func(h *hearer, at func(int64)) { h.begin(); at(600 * minute); at(610 * minute) }, 605 * minute, true},
	} {
		const start = int64(1_700_000_000)
		h := &hearer{t: &talk{runs: []span{{}}}, open: map[string]int{}, now: start}
		at := func(s int64) { h.stamp(time.Unix(start+s, 0)) }
		c.say(h, at)
		h.rest()
		got := false
		during(sorted(h.t.turns), longest(h.t.turns), start+c.at, func(span) { got = true })
		if got != c.want {
			t.Errorf("%s: %v, want %v: %v", name, got, c.want, h.t.turns)
		}
	}
}

// Git that keeps work is a day of work. Git that shows it is not, nor is a list.
func TestWhatIsOnlyLooking(t *testing.T) {
	testenv.Home(t)
	for cmd, want := range map[string]bool{"git status": true, "ls temp": true, `git commit -m "keep"`: false, "npm test": false} {
		h := &hearer{t: &talk{}, open: map[string]int{}, woods: &woods{}}
		h.run("a", cmd, "", false)
		if got := h.t.runs[0].idle; got != want {
			t.Errorf("%s: %v", cmd, got)
		}
	}
}

// Helpers of older versions lie next to the session. Where one worked is read
// from it when nobody else says so. What it was asked is no word of the user, who
// may never have heard of it.
func TestASessionOfAHelper(t *testing.T) {
	for _, c := range []struct {
		name string
		want []string
	}{{"agent-a1.jsonl", []string{"temp"}}, {`subagents\a1.jsonl`, []string{"temp"}}, {"00000000-0000-4000-8000-000000000001.jsonl", nil}} {
		j := newJob(t, "claudecode")
		j.ask("把包下载到 temp")
		j.run(`curl -L https://example.com/sdk.zip -o temp/sdk.zip`)
		j.put(`temp\sdk.zip`, 40)
		j.end("好了，在 `temp`。")
		s := j.sessions()[0]
		path := filepath.Join(filepath.Dir(s.Path), c.name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(s.Path, path); err != nil {
			t.Fatal(err)
		}
		j.lines = nil
		j.expect(j.find(old, nil, Session{Path: path, Agent: "claudecode"}), c.want...)
	}
}

// stuck is how long only what goes over a text again and again takes. A busy
// computer needs a few seconds for the rest as well.
const stuck = 10 * time.Second

// Whatever a session holds, a scan has to come to an end.
func TestSlowInput(t *testing.T) {
	testenv.Home(t)
	var files []string
	for i := range 30000 {
		files = append(files, fmt.Sprintf("temp/img_%05d.png", i))
	}
	files = append(files, "frames/a.jpg", "tools/x.exe", "a/b/c/d.txt")
	w := forest(`J:\film`, files...)
	numbered := func(line string, n int) string {
		var b strings.Builder
		for i := range n {
			fmt.Fprintf(&b, line, i)
		}
		return b.String()
	}
	for name, text := range map[string]string{
		"numbers in one line":        strings.Repeat("0.123,", 60000),
		"names without a stop":       strings.Repeat("temp", 100000),
		"offers in one line":         strings.Repeat("可以删，", 4000),
		"one word without a blank":   "keep " + strings.Repeat("（", 40000),
		"a long line that keeps":     "J:\\film\\temp keep " + strings.Repeat("abc def 0123 ", 15000),
		"places in one line":         strings.Repeat("`frames`、", 4000) + "可以删",
		"offers in many lines":       strings.Repeat("- `frames` 可以删\n", 4000),
		"claims in many lines":       strings.Repeat("- 不要删 abc：\n", 4000),
		"claims that name something": strings.Repeat("保留 temp 里的图。\n", 400),
		"a path without an end":      "temp/" + strings.Repeat("a/", 100000),
		"pictures by name":           numbered("- temp/img_%05d.png 保留\n", 4000),
		"claims in one line":         strings.Repeat("这些都要保留，下周还要用。", 3000),
		"the same in items":          strings.Repeat("- 这些都要保留，下周还要用。\n", 3000),
		"brackets":                   strings.Repeat("(", 50000) + strings.Repeat(")", 50000) + "可以删",
		"links":                      strings.Repeat("[a](b", 50000),
		"a list of digits, quoted":   "\"" + strings.Repeat("1 2 3 ", 20000) + "\" 不要删",
	} {
		for _, v := range []voice{user, told, final, command} {
			start := time.Now()
			heard(t, w, `J:\film`, v, text)
			if d := time.Since(start); d > stuck {
				t.Errorf("%s, voice %d: %v", name, v, d)
			} else if d > 300*time.Millisecond {
				t.Logf("%s, voice %d: %v", name, v, d)
			}
		}
	}
	// And so do folders with many things of one name.
	n := &node{dir: true, name: "x", parent: &node{dir: true}, kids: map[string]*node{}}
	for i := range 60000 {
		name := fmt.Sprintf("take-%d-b", i)
		n.kids[name] = &node{name: name, parent: n, dir: i%2 == 0, born: int64(i)}
	}
	start := time.Now()
	for _, k := range n.kids {
		successor(k)
	}
	if d := time.Since(start); d > stuck {
		t.Errorf("successors: %v", d)
	}
}

func TestReadLeavesOutWhatItDoesNotKnow(t *testing.T) {
	var e struct {
		A int
		B string
	}
	if !read([]byte(`{"a":"x","b":"y"}`), &e) || e.B != "y" {
		t.Error("a field of another type", e)
	}
	if read([]byte(`{"a":1`), &e) {
		t.Error("half a line")
	}
	if b, _ := json.Marshal(e); string(b) != `{"A":0,"B":"y"}` {
		t.Error(string(b))
	}
}
