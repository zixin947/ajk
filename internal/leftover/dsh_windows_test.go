package leftover

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
)

func dshLine(kind string, data map[string]any) map[string]any {
	return map[string]any{"type": kind, "data": data}
}

func dshParts(kind, text string) []any { return []any{map[string]any{"type": kind, "text": text}} }

func dshSaid(kind, text string) map[string]any {
	return dshLine("user/message", map[string]any{"role": "user", "source": map[string]any{"kind": kind}, "content": dshParts("text", text)})
}

func dshTold(kind, text string) map[string]any {
	return dshLine("assistant/message", map[string]any{"message": map[string]any{"role": "assistant", "content": dshParts(kind, text)}})
}

func dshCall(id, name string, input map[string]any) map[string]any {
	args, _ := json.Marshal(input)
	return dshLine("tool/call", map[string]any{"callId": id, "name": name, "arguments": string(args)})
}

func dshBack(id, text string) map[string]any {
	return dshLine("tool/result", map[string]any{"message": map[string]any{"role": "tool", "toolCallId": id, "content": dshParts("text", text)}})
}

// Whatever is said in a session of DeepSeek Harness is heard where it is kept, and
// what a program puts in there is not.
func TestDshIsHeard(t *testing.T) {
	const no = "temp 不要删"
	question := dshCall("q", "ask_user_question", map[string]any{"questions": []any{
		map[string]any{"id": "one", "question": "字体用哪个？"}, map[string]any{"id": "two", "question": `要删掉 "temp" 吗？`}}})
	font := ""
	answer := func(selected []any, custom string) map[string]any {
		b, _ := json.Marshal(map[string]any{"answers": []any{map[string]any{"id": "one", "selected": []any{"黑体"}, "custom": font}, map[string]any{"id": "two", "selected": selected, "custom": custom}}})
		return dshBack("q", string(b))
	}
	besides := func() map[string]any {
		font = no
		defer func() { font = "" }()
		return answer([]any{}, "")
	}
	wipe := dshCall("w", "pwsh", map[string]any{"command": "Remove-Item -Recurse temp"})
	asked := dshLine("approval/asked", map[string]any{"id": "a", "callId": "w", "toolName": "pwsh"})
	decided := func(outcome string) map[string]any {
		return dshLine("approval/decided", map[string]any{"id": "a", "outcome": outcome})
	}
	goal := func(aim, more string) map[string]any {
		b, _ := json.Marshal(aim)
		return dshSaid("goal", "<goal_round>\nObjective: "+string(b)+"\nRound: 2/9\n\n"+more)
	}
	for name, c := range map[string]struct {
		lines []map[string]any
		stays bool
	}{
		"nothing":                       {nil, false},
		"the user":                      {[]map[string]any{dshSaid("user", no)}, true},
		"the time":                      {[]map[string]any{dshSaid("time-context", no)}, false},
		"the skills there are":          {[]map[string]any{dshSaid("skill-catalog", no)}, false},
		"a summary":                     {[]map[string]any{dshSaid("compact-checkpoint", no)}, false},
		"what waits in the queue":       {[]map[string]any{dshLine("agent/inbox/spliced", map[string]any{"inserted": []any{dshSaid("user", no)["data"]}})}, false},
		"a goal":                        {[]map[string]any{goal("做片头，\"temp\" 不要删", "")}, true},
		"the orders that come with one": {[]map[string]any{goal("做片头", no)}, false},
		"another agent":                 {[]map[string]any{dshSaid("agent-message", no)}, true},
		"the agent":                     {[]map[string]any{dshTold("text", "temp 先留着，不要删。")}, true},
		"what it thought":               {[]map[string]any{dshTold("reasoning", "temp 先留着，不要删。")}, false},
		"what a command printed":        {[]map[string]any{dshCall("x", "pwsh", map[string]any{"command": "ls"}), dshBack("x", no)}, false},
		"an answer in words":            {[]map[string]any{question, answer([]any{}, "先别删，temp 我还要用")}, true},
		"an answer to something else":   {[]map[string]any{question, besides()}, true},
		"an answer picked, no":          {[]map[string]any{question, answer([]any{"否"}, "")}, true},
		"an answer picked, yes":         {[]map[string]any{question, answer([]any{"是"}, "")}, false},
		"it may not delete it":          {[]map[string]any{wipe, asked, decided("denied")}, true},
		"it may delete it":              {[]map[string]any{wipe, asked, decided("allowed-once")}, false},
		"handed over as a file":         {[]map[string]any{dshCall("p", "present", map[string]any{"files": []any{map[string]any{"path": `$R$\temp\sdk.zip`}}})}, true},
		"named in a file it wrote":      {[]map[string]any{dshCall("f", "write", map[string]any{"file_path": `$R$\make.py`, "content": "# " + no})}, false},
		"only read":                     {[]map[string]any{dshCall("r", "read", map[string]any{"file_path": `$R$\temp\sdk.zip`})}, false},
	} {
		t.Run(name, func(t *testing.T) {
			j := newJob(t, "dsh")
			j.run(`curl -L https://example.com/sdk.zip -o temp/sdk.zip`)
			j.put(`temp\sdk.zip`, 40)
			for _, line := range c.lines {
				j.line(22*time.Second, line)
				quoted, _ := json.Marshal(j.root)
				last := &j.lines[len(j.lines)-1]
				// Arguments are JSON in JSON.
				twice, _ := json.Marshal(string(quoted[1 : len(quoted)-1]))
				*last = strings.ReplaceAll(*last, "$R$", string(twice[1:len(twice)-1]))
			}
			j.end("好了。")
			if got := j.find(old, nil); (len(got) == 0) != c.stays {
				t.Error(got)
			}
		})
	}
}

// A script of the agent runs tools as well, and what those bring was brought by it.
func TestDshRunsFromAScript(t *testing.T) {
	j := newJob(t, "dsh")
	input := map[string]any{"command": `curl -L https://example.com/sdk.zip -o temp/sdk.zip`}
	j.line(time.Second, dshCall("s", "cua_run_code", map[string]any{"code": "await tools.pwsh()"}))
	j.line(time.Second, dshLine("tool/ptc-dispatch-start", map[string]any{"subCallId": "s1", "parentCallId": "s", "name": "pwsh", "arguments": input}))
	j.put(`temp\sdk.zip`, 40)
	j.line(20*time.Second, dshLine("tool/ptc-dispatch", map[string]any{"subCallId": "s1", "parentCallId": "s", "name": "pwsh", "arguments": input}))
	j.line(20*time.Second, dshBack("s", ""))
	j.end("好了。")
	leaves := j.find(old, nil)
	if j.expect(leaves, "temp"); !t.Failed() && !slices.Contains(leaves[0].Signs, "download") {
		t.Error("nobody heard what brought it", leaves[0].Signs)
	}
}

func TestDshFailedScriptCallIsNotOutputEvidence(t *testing.T) {
	j := newJob(t, "dsh")
	input := map[string]any{"command": `curl https://example.com/contract.zip -o temp/contract.zip`}
	j.line(time.Second, dshCall("s", "cua_run_code", map[string]any{"code": "await tools.pwsh()"}))
	j.line(time.Second, dshLine("tool/ptc-dispatch-start", map[string]any{"subCallId": "s1", "parentCallId": "s", "name": "pwsh", "arguments": input}))
	j.put(`temp\contract.zip`, 40)
	j.line(20*time.Second, dshLine("tool/ptc-dispatch", map[string]any{"subCallId": "s1", "parentCallId": "s", "name": "pwsh", "arguments": input, "isError": true}))
	j.line(21*time.Second, dshBack("s", ""))
	j.end("下载失败。")
	j.expect(j.find(old, nil))
}

// The user is not there in a session one agent opened for another.
func TestDshHelpers(t *testing.T) {
	for origin, person := range map[string]bool{"": true, "subagent": false} {
		h := hearer{t: &talk{}, person: true}
		line, _ := json.Marshal(map[string]any{"type": "session", "version": dshFormat, "cwd": `J:\film`, "origin": origin})
		if !h.dsh(line) || h.person != person || h.cwd != `J:\film` {
			t.Error(origin, h.person, h.cwd)
		}
	}
}

func packed(t *testing.T, lines []string) []byte {
	t.Helper()
	var b bytes.Buffer
	w, err := zstd.NewWriter(&b)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range lines {
		if _, err := w.Write([]byte(line + "\n")); err != nil {
			t.Fatal(err)
		}
		if err := w.Flush(); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// A session is packed while it is written, so its end can be missing. What came
// before counts. One that is damaged elsewhere may have said anything.
func TestDshPacked(t *testing.T) {
	make := func(keep bool) (*job, []byte) {
		j := newJob(t, "dsh")
		j.run(`curl -L https://example.com/sdk.zip -o temp/sdk.zip`)
		j.put(`temp\sdk.zip`, 40)
		if keep {
			j.ask("temp 不要删")
		}
		j.end("好了。")
		j.ask(strings.Repeat("再说一句别的。", 50))
		return j, packed(t, j.lines)
	}
	look := func(j *job, b []byte, cut bool) ([]string, error) {
		path := filepath.Join(t.TempDir(), "session.v4.jsonl.zstd")
		if err := os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
		v, err := Look(context.Background(), []string{j.root}, []Session{{Path: path, Agent: "dsh", Folder: j.root}})
		if err != nil {
			t.Fatal(err)
		}
		v.now = v.now.Add(old)
		if got := len(v.Foreign(j.root)) > 0; got != cut {
			t.Error("cut short:", got)
		}
		leaves, err := v.Find(context.Background(), j.root, nil)
		var out []string
		for _, l := range leaves {
			out = append(out, filepath.Base(l.Path))
		}
		return out, err
	}
	for name, c := range map[string]struct {
		keep bool
		cut  func([]byte) []byte
		want []string
		deaf bool
	}{
		"whole":               {false, func(b []byte) []byte { return b }, []string{"temp"}, false},
		"whole, kept":         {true, func(b []byte) []byte { return b }, nil, false},
		"no end":              {false, func(b []byte) []byte { return b[:len(b)-30] }, []string{"temp"}, false},
		"no end, kept":        {true, func(b []byte) []byte { return b[:len(b)-30] }, nil, false},
		"damaged at the head": {false, func(b []byte) []byte { return append([]byte("\x28\xb5\x2f\xfdno"), b[6:]...) }, nil, true},
	} {
		j, b := make(c.keep)
		got, err := look(j, c.cut(b), strings.HasPrefix(name, "no end"))
		if !slices.Equal(got, c.want) || (err != nil) != c.deaf {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
}

// A later version may write things in another way. Nothing is made of it but a
// word to the user.
func TestDshOfAnotherFormat(t *testing.T) {
	j := newJob(t, "codex")
	j.run(`curl -L https://example.com/sdk.zip -o temp/sdk.zip`)
	j.put(`temp\sdk.zip`, 40)
	j.end("好了。")
	other := func(version int) Session {
		head, _ := json.Marshal(map[string]any{"type": "session", "version": version, "cwd": j.root})
		said, _ := json.Marshal(dshSaid("user", "temp 不要删"))
		path := filepath.Join(t.TempDir(), "session.jsonl")
		if err := os.WriteFile(path, []byte(string(head)+"\n"+string(said)+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
		return Session{Path: path, Agent: "dsh"} // only the session says where
	}
	for version, known := range map[int]bool{dshFormat: true, dshFormat + 1: false, 0: false} {
		v, err := Look(context.Background(), []string{j.root}, append(j.sessions(), other(version)))
		if err != nil {
			t.Fatal(err)
		}
		v.now = v.now.Add(old)
		leaves, err := v.Find(context.Background(), j.root, nil)
		if err != nil || (len(leaves) == 0) != known || (len(v.Foreign(j.root)) == 0) != known {
			t.Error(version, leaves, v.Foreign(j.root), err)
		}
		if got := v.Foreign(t.TempDir()); len(got) != 0 {
			t.Error("elsewhere", got)
		}
	}
}

func TestUnknownDshSessionWithoutWorkingDirectoryIsGlobal(t *testing.T) {
	j := newJob(t, "codex")
	path := filepath.Join(t.TempDir(), "unknown.jsonl")
	head, _ := json.Marshal(map[string]any{"type": "session", "version": dshFormat + 1})
	if err := os.WriteFile(path, append(head, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	v, err := Look(context.Background(), []string{j.root}, []Session{{Path: path, Agent: "dsh"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := v.Foreign(j.root); len(got) != 1 || got[0] != "dsh" {
		t.Fatal("unknown session did not protect its project:", got)
	}
	if got := v.Foreign(t.TempDir()); len(got) != 1 || got[0] != "dsh" {
		t.Fatal("a session with no location was not treated as global:", got)
	}
}
