package leftover

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/testenv"
)

// job is a project on disk and what an agent said while it worked there.
type job struct {
	t      *testing.T
	root   string
	from   string // where the agent was started
	began  time.Time
	lines  []string
	agent  string
	number int
	more   []Session // of others at the same time
}

func newJob(t *testing.T, agent string) *job {
	testenv.Home(t)
	t.Setenv("PATH", "")
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	j := &job{t: t, root: root, from: root, began: time.Now().Add(-5 * time.Second), agent: agent}
	if agent == "dsh" {
		j.line(0, map[string]any{"type": "session", "version": dshFormat, "cwd": root})
	}
	j.ask("做一个片头")
	return j
}

func (j *job) put(name string, mb float64) {
	j.t.Helper()
	p := filepath.Join(j.root, name)
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		j.t.Fatal(err)
	}
	f, err := os.Create(p)
	if err == nil {
		err = f.Truncate(int64(mb * 1e6))
	}
	if e := f.Close(); err != nil || e != nil {
		j.t.Fatal(err, e)
	}
}

func (j *job) write(name, text string) {
	j.t.Helper()
	p := filepath.Join(j.root, name)
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		j.t.Fatal(err)
	}
	if err := os.WriteFile(p, written(j.t, strings.ReplaceAll(text, "$R$", j.root)), 0600); err != nil {
		j.t.Fatal(err)
	}
}

func (j *job) line(after time.Duration, v map[string]any) {
	v["timestamp"] = j.began.Add(after).UTC().Format(time.RFC3339Nano)
	v["time"] = j.began.Add(after).UnixMilli()
	b, _ := json.Marshal(v)
	j.lines = append(j.lines, string(b))
}

func (j *job) ask(text string) {
	if j.agent == "dsh" {
		j.line(0, dshLine("turn/start", nil))
		j.line(0, dshSaid("user", text))
		return
	}
	if j.agent == "codex" {
		j.line(0, map[string]any{"type": "event_msg", "payload": map[string]any{"type": "task_started"}})
		j.line(0, map[string]any{"type": "response_item", "payload": map[string]any{"type": "message", "role": "user", "content": []any{map[string]any{"text": text}}}})
		return
	}
	j.line(0, map[string]any{"type": "user", "cwd": j.from, "message": map[string]any{"content": text}})
}

// run is a command that came back a while later.
func (j *job) run(text string) {
	j.number++
	id := fmt.Sprint("c", j.number)
	if j.agent == "dsh" {
		j.line(time.Second, dshCall(id, "pwsh", map[string]any{"command": text}))
		j.line(20*time.Second, dshBack(id, ""))
		return
	}
	if j.agent == "codex" {
		args, _ := json.Marshal(map[string]any{"cmd": text, "workdir": j.from})
		j.line(time.Second, map[string]any{"type": "response_item", "payload": map[string]any{"type": "function_call", "name": "exec_command", "arguments": string(args), "call_id": id}})
		j.line(20*time.Second, map[string]any{"type": "response_item", "payload": map[string]any{"type": "function_call_output", "call_id": id}})
		return
	}
	j.line(time.Second, map[string]any{"type": "assistant", "cwd": j.from, "message": map[string]any{"stop_reason": "tool_use", "content": []any{map[string]any{"type": "tool_use", "name": "Bash", "id": id, "input": map[string]any{"command": text}}}}})
	j.line(20*time.Second, map[string]any{"type": "user", "cwd": j.from, "message": map[string]any{"content": []any{map[string]any{"type": "tool_result", "tool_use_id": id}}}})
}

func (j *job) end(text string) {
	if j.agent == "dsh" {
		j.line(25*time.Second, dshTold("text", text))
		j.line(25*time.Second, dshLine("turn/end", map[string]any{"reason": map[string]any{"kind": "completed"}}))
		return
	}
	if j.agent == "codex" {
		j.line(25*time.Second, map[string]any{"type": "event_msg", "payload": map[string]any{"type": "task_complete", "last_agent_message": text}})
		return
	}
	j.line(25*time.Second, map[string]any{"type": "assistant", "cwd": j.from, "message": map[string]any{"stop_reason": "end_turn", "content": []any{map[string]any{"type": "text", "text": text}}}})
}

func (j *job) sessions() []Session {
	p := filepath.Join(j.t.TempDir(), "talk.jsonl")
	if err := os.WriteFile(p, []byte(strings.Join(j.lines, "\n")+"\n"), 0600); err != nil {
		j.t.Fatal(err)
	}
	return []Session{{Path: p, Agent: j.agent, Folder: j.from}}
}

func (j *job) find(later time.Duration, skip func(string) bool, more ...Session) []Leaf {
	j.t.Helper()
	v, err := Look(context.Background(), []string{j.root}, append(j.sessions(), more...))
	if err != nil {
		j.t.Fatal(err)
	}
	if v.Deaf(j.root) != nil {
		j.t.Fatal("a session was not read")
	}
	v.now = v.now.Add(later)
	leaves, err := v.Find(context.Background(), j.root, skip)
	if err != nil {
		j.t.Fatal(err)
	}
	return leaves
}

func (j *job) expect(leaves []Leaf, want ...string) {
	j.t.Helper()
	got := []string{}
	for _, l := range leaves {
		rel, _ := filepath.Rel(j.root, l.Path)
		got = append(got, rel)
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		j.t.Errorf("listed %q, want %q", got, want)
	}
}

const old = 48 * time.Hour

func TestFindsWhatWasLeftBehind(t *testing.T) {
	for _, agent := range []string{"codex", "claudecode", "dsh"} {
		t.Run(agent, func(t *testing.T) {
			j := newJob(t, agent)
			j.run(`curl -L https://example.com/sdk.zip -o temp/sdk.zip; tar -xf temp/sdk.zip -C temp/unpacked; cmake --build build-probe`)
			j.put(`temp\sdk.zip`, 40)
			j.put(`temp\unpacked\bin\cc.exe`, 60)
			j.put(`build-probe\app.obj`, 30)
			j.put(`成片\片头.mp4`, 80)
			j.put(`素材\录像.mp4`, 90)
			j.end(`成片在 成片\片头.mp4。`)
			j.expect(j.find(old, nil), "temp", "build-probe")
			j.expect(j.find(0, nil)) // still warm
		})
	}
}

func TestWhatNobodyMayOffer(t *testing.T) {
	setup := func(t *testing.T) *job {
		j := newJob(t, "claudecode")
		j.run(`curl -L https://example.com/sdk.zip -o temp/sdk.zip && mkdir temp/pack`)
		j.put(`temp\sdk.zip`, 40)
		j.put(`temp\pack\a.dll`, 30)
		return j
	}
	for name, c := range map[string]struct {
		change func(j *job)
		want   []string
	}{
		"nothing changed": {func(j *job) {}, []string{"temp"}},
		"a script by hand stays, and what lies beside it is judged alone": {func(j *job) {
			j.run(`cat > temp/run.py`)
			j.put(`temp\run.py`, 0.001)
		}, []string{`temp\pack`, `temp\sdk.zip`}},
		"somebody else put something in": {func(j *job) {
			j.put(`temp\holiday.dll`, 20)
			j.lines = nil // the agent was not at work
		}, nil},
		"a report leads there": {func(j *job) {
			j.write("说明.md", "证据见 [这里](temp/pack/a.dll)")
		}, []string{`temp\sdk.zip`}},
		"a setting leads there":     {func(j *job) { j.write("a.yaml", "path: temp/pack/a.dll") }, []string{`temp\sdk.zip`}},
		"a batch file next to it":   {func(j *job) { j.write("run.bat", `"%~dp0temp\pack\a.dll" %*`) }, []string{`temp\sdk.zip`}},
		"a shell script next to it": {func(j *job) { j.write("run.ps1", `& "$PSScriptRoot\temp\pack\a.dll"`) }, []string{`temp\sdk.zip`}},
		"a path put together":       {func(j *job) { j.write("run.py", `os.path.join(ROOT, "temp", "pack", "a.dll")`) }, []string{`temp\sdk.zip`}},
		"a script that runs from the project's folder": {func(j *job) {
			j.put(`tools\a.py`, 0)
			j.write(`tools\a.py`, "open('temp/pack/a.dll')")
		}, []string{`temp\sdk.zip`}},
		"somebody else changed a small file in it": {func(j *job) {
			j.write(`temp\pack\notes.db`, "one")
			later := j.began.Add(time.Hour)
			if err := os.Chtimes(filepath.Join(j.root, `temp\pack\notes.db`), later, later); err != nil {
				j.t.Fatal(err)
			}
		}, []string{`temp\sdk.zip`}},
		"a report leads to one part of what was made in one go": {func(j *job) {
			j.put(`temp\pack\tmp\b.db`, 45)
			j.write("说明.md", "证据见 [这里](temp/pack/a.dll)")
		}, []string{`temp\sdk.zip`}},
		"somebody said to leave it": {func(j *job) { j.ask("temp/pack 不要删") }, []string{`temp\sdk.zip`}},
		"nothing in it may go":      {func(j *job) { j.ask("temp/ 不要删") }, nil},
		"not all of it at once": {func(j *job) {
			j.end("不要直接清空 `temp`。里面大多是下载来的包。")
		}, []string{`temp\pack`, `temp\sdk.zip`}},
		"not all of it at once, and one thing not at all": {func(j *job) {
			j.end("## 不要动\n- **不要直接清空 `temp`。** 里面的 `temp/pack` 被报告引用。")
		}, []string{`temp\sdk.zip`}},
		"not all of it at once, and it is in use": {func(j *job) {
			j.ask("不要直接清空 `temp`，我还要用")
		}, nil},
		"spoken of":                     {func(j *job) { j.ask("temp/pack 里是什么？") }, []string{`temp\sdk.zip`}},
		"named at the end":              {func(j *job) { j.end("`temp/pack` 以后用不到，可以删。") }, []string{`temp\sdk.zip`}},
		"a file that is gone":           {func(j *job) { j.end("`temp\\old.zip` 是旧的。") }, []string{"temp"}},
		"the work is there":             {func(j *job) { j.end("做好了，结果在 `temp` 里。") }, nil},
		"only the folder is named":      {func(j *job) { j.end("中间文件都丢进 `temp` 里。") }, []string{`temp\pack`, `temp\sdk.zip`}},
		"nothing is to be deleted":      {func(j *job) { j.ask("不要删除任何文件") }, nil},
		"nor what has no name here":     {func(j *job) { j.ask("中间帧都别删，我后面要改字幕") }, nil},
		"nothing outside is":            {func(j *job) { j.ask("不要动文件夹外的任何东西") }, []string{"temp"}},
		"a name that asks for it":       {func(j *job) { j.put(`temp\pack\勿删.dll`, 1) }, []string{`temp\sdk.zip`}},
		"a folder that does":            {func(j *job) { j.put(`temp\KEEP\b.zip`, 12) }, []string{`temp\pack`, `temp\sdk.zip`}},
		"a file in it that asks for it": {func(j *job) { j.write(`temp\不要删.txt`, "这个文件夹我还要用") }, nil},
		"the user put something there":  {func(j *job) { j.ask("我把录音放到 temp/pack 里了") }, []string{`temp\sdk.zip`}},
		"a script copies all of it":     {func(j *job) { j.write("run.bat", "robocopy temp\\ dist /e") }, nil},
		"a note says so":                {func(j *job) { j.write("CLAUDE.md", "- temp 里的东西都不要动") }, nil},
		"a note of an agent does":       {func(j *job) { j.write("README.md", "Do not delete the `temp/pack` folder.") }, []string{`temp\sdk.zip`}},
		"a repository": {func(j *job) {
			j.put(`temp\pack\.git\config`, 0.001)
		}, []string{`temp\sdk.zip`}},
		"the system looks for programs there": {func(j *job) { j.t.Setenv("PATH", filepath.Join(j.root, `temp\pack`)) }, []string{`temp\sdk.zip`}},
	} {
		t.Run(name, func(t *testing.T) {
			j := setup(t)
			c.change(j)
			j.expect(j.find(old, nil), c.want...)
		})
	}
}

// A folder that must stay for one part of it may still hold others. It was once
// enough for a part to be known to another rule, and all the rest went missing.
func TestARefusedFolderIsStillLookedInto(t *testing.T) {
	j := newJob(t, "claudecode")
	j.run(`curl -L https://example.com/sdk.zip -o temp/sdk.zip && mkdir temp/pack`)
	j.put(`temp\sdk.zip`, 40)
	j.put(`temp\pack\a.dll`, 30)
	taken := filepath.Join(j.root, `temp\sdk.zip`)
	j.expect(j.find(old, func(p string) bool { return p == taken || strings.HasPrefix(taken, p+`\`) }), `temp\pack`)
}

// Frames look like work until their name says that they are not.
func TestPicturesAreWork(t *testing.T) {
	for _, c := range []struct {
		folder string
		want   []string
	}{{"frames", nil}, {`temp\frames`, []string{"temp"}}} {
		j := newJob(t, "claudecode")
		j.run(`python scripts/render.py && ffmpeg -i %d.jpg 成片/a.mp4`)
		for i := range 60 {
			j.made(thing{fmt.Sprintf(`%s\%d.jpg`, c.folder, i), 1, 5})
		}
		j.put(`scripts\render.py`, 0.001)
		j.made(thing{`成片\a.mp4`, 30, 9})
		j.end("成片在 `成片\\`。")
		j.expect(j.find(old, nil), c.want...)
	}
}

// What was made last is what was asked for, wherever it was put. What came before
// it is not.
func TestTheLastThingMade(t *testing.T) {
	for name, c := range map[string]struct {
		run   string
		files []string
		want  []string
		end   string
	}{
		"a film in temp":            {`ffmpeg -i a.mp4 temp/片头.mp4`, []string{`temp\片头.mp4`}, nil, ""},
		"a recording":               {`ffmpeg -f gdigrab -i desktop tmp/录屏.mkv`, []string{`tmp\录屏.mkv`}, nil, ""},
		"what was asked for":        {`curl https://api.example.com/all -o download/comments.json`, []string{`download\comments.json`}, nil, ""},
		"labels":                    {`python label.py --out debug/labels.json`, []string{`debug\labels.json`}, nil, ""},
		"weights":                   {`python train.py --out work/cache-lora`, []string{`work\cache-lora\adapter_model.bin`}, nil, ""},
		"takes, and the cut":        {`ffmpeg -i a.mp4 temp/t1.mp4 && ffmpeg -i temp/t1.mp4 成片/片头.mp4`, []string{`temp\t1.mp4`, `成片\片头.mp4`}, []string{"temp"}, "好了，在 成片/片头.mp4。"},
		"data, and what came of it": {`curl https://example.com/a.csv -o data/raw/a.csv && python plot.py`, []string{`data\raw\a.csv`, `图\a.png`}, []string{`data\raw\a.csv`}, ""},
		"a tool":                    {`curl -L https://example.com/sdk.zip -o temp/sdk.zip`, []string{`temp\sdk.zip`}, []string{"temp"}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			j := newJob(t, "claudecode")
			start := time.Now().Add(-9 * 24 * time.Hour)
			j.began, j.lines = start, nil
			j.ask("开工")
			j.run(c.run)
			for i, name := range c.files {
				testenv.Aged(t, filepath.Join(j.root, name), 12e6, start.Add(time.Duration(5+3*i)*time.Second))
			}
			j.end(cmp.Or(c.end, "好了。"))
			j.expect(j.find(0, nil), c.want...)
		})
	}
}

// The score never outweighs these, however high it is.
func TestGuards(t *testing.T) {
	testenv.Home(t)
	now := time.Now().Unix()
	for name, c := range map[string]struct {
		change func(n *node, x *facts)
		want   bool
	}{
		"free":                {func(n *node, x *facts) {}, true},
		"small":               {func(n *node, x *facts) { n.bytes = 9e6 }, false},
		"not all read":        {func(n *node, x *facts) { n.odd = true }, false},
		"a repository":        {func(n *node, x *facts) { n.repo = true }, false},
		"handwork":            {func(n *node, x *facts) { n.own = 1 }, false},
		"must stay":           {func(n *node, x *facts) { x[fStay] = 1 }, false},
		"changed by somebody": {func(n *node, x *facts) { n.alien = 1 }, false},
		"somebody else's":     {func(n *node, x *facts) { x[fMade] = 0.9 }, false},
		"warm":                {func(n *node, x *facts) { n.write = now - 3600 }, false},
		"both know of it":     {func(n *node, x *facts) { n.said = []mention{{voice: shared, at: now - 3*day}} }, false},
		"or of what is in it": {func(n *node, x *facts) {
			n.kids = map[string]*node{"a": {parent: n, said: []mention{{voice: shared}}}}
		}, false},
		"or of all around":      {func(n *node, x *facts) { n.parent.said = []mention{{voice: shared, exact: true}} }, false},
		"or of the folder":      {func(n *node, x *facts) { n.parent.said = []mention{{voice: shared}} }, true},
		"an agent knows of it":  {func(n *node, x *facts) { n.said = []mention{{voice: told, at: now - 3*day}} }, true},
		"a script leads near":   {func(n *node, x *facts) { n.lone = 1 }, false},
		"or anywhere in there":  {func(n *node, x *facts) { n.parent.open = true }, false},
		"spoken of today":       {func(n *node, x *facts) { n.said = []mention{{voice: user, at: now - 3600}} }, false},
		"cited":                 {func(n *node, x *facts) { x[fCited] = 0.2 }, false},
		"needed":                {func(n *node, x *facts) { x[fNeeds] = some(1, 20) }, false},
		"a film":                {func(n *node, x *facts) { x[fMedia] = 1 }, false},
		"a film in temp":        {func(n *node, x *facts) { x[fMedia], x[fAboveWord+fact(passing)] = 1, 1 }, true},
		"a film among others":   {func(n *node, x *facts) { x[fMedia], x[fProgram], x[fFetch] = 0.3, 0.7, 1 }, false},
		"a clip among others":   {func(n *node, x *facts) { x[fMedia], x[fProgram], x[fFetch] = 0.1, 0.9, 1 }, true},
		"data":                  {func(n *node, x *facts) { x[fData] = 1 }, false},
		"data from elsewhere":   {func(n *node, x *facts) { x[fData], x[fFetch] = 1, 1 }, true},
		"data in temp":          {func(n *node, x *facts) { x[fData], x[fAboveWord+fact(passing)] = 1, 1 }, true},
		"a program":             {func(n *node, x *facts) { x[fProgram], x[fBuild] = 1, 1 }, false},
		"one that was built":    {func(n *node, x *facts) { x[fProgram], x[fBuild], x[fSelfWord+fact(building)] = 1, 1, 1 }, true},
		"one that was unpacked": {func(n *node, x *facts) { x[fProgram], x[fUnpack] = 1, 1 }, true},
		"a name of its own":     {func(n *node, x *facts) { x[fAboveWord+fact(unpacked)] = 0 }, false},
		"tools somebody has": {func(n *node, x *facts) {
			x[fAboveWord+fact(unpacked)], x[fAboveWord+fact(equipment)] = 0, 1
		}, false},
		"the last film":    {func(n *node, x *facts) { x[fMedia], x[fAboveWord+fact(passing)], n.lately = 1, 1, true }, false},
		"the last program": {func(n *node, x *facts) { x[fProgram], x[fSelfWord+fact(building)], n.runs = 1, 1, true }, false},
		"a film in the folder it named": {func(n *node, x *facts) {
			x[fMedia], x[fAboveWord+fact(passing)] = 1, 1
			n.first, n.parent.shown = n.last, []span{{from: n.last - 60, to: n.last + 60}}
		}, false},
		"a film in a folder it named another day": {func(n *node, x *facts) {
			x[fMedia], x[fAboveWord+fact(passing)] = 1, 1
			n.first, n.parent.shown = n.last, []span{{from: n.last + 3600, to: n.last + 7200}}
		}, true},
		"evidence":                    {func(n *node, x *facts) { x[fSelfWord+fact(handed)] = 1 }, false},
		"originals":                   {func(n *node, x *facts) { n.name = "原视频" }, false},
		"in a backup":                 {func(n *node, x *facts) { n.parent.name = "backup-0412" }, false},
		"an older one":                {func(n *node, x *facts) { n.name = "旧版" }, false},
		"a kind nobody knows":         {func(n *node, x *facts) { n.kinds[other] = 40e6 }, false},
		"the same in temp":            {func(n *node, x *facts) { n.kinds[other], x[fAboveWord+fact(passing)] = 40e6, 1 }, true},
		"a parcel":                    {func(n *node, x *facts) { x[fArchive] = 1 }, false},
		"a download":                  {func(n *node, x *facts) { x[fArchive], x[fFetch] = 1, 1 }, true},
		"a parcel, and some download": {func(n *node, x *facts) { x[fArchive], x[fFetch], n.by[packing] = 1, 1, n.bytes }, false},
	} {
		n := &node{name: "pack", parent: &node{name: "in", dir: true, parent: &node{dir: true}}, dir: true, bytes: 50e6, files: 1, write: now - 3*day, last: now - 3*day}
		x := facts{fMade: 1, fAboveWord + fact(unpacked): 1}
		c.change(n, &x)
		if got := free(n, x, now); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

// To read a library's source is not to write it, and a change by hand is.
func TestLibrariesAreNotHandwork(t *testing.T) {
	for _, edit := range []bool{false, true} {
		j := newJob(t, "claudecode")
		j.run(`python -m venv 下载/venv && 下载/venv/Scripts/pip install onnxruntime`)
		j.put(`下载\venv\Lib\site-packages\onnxruntime\core.pyd`, 60)
		j.put(`下载\venv\Lib\site-packages\onnxruntime\api.py`, 0.01)
		j.run(`sed -n 1,40p 下载/venv/Lib/site-packages/onnxruntime/api.py`)
		if edit {
			j.line(2*time.Second, map[string]any{"type": "assistant", "cwd": j.from, "message": map[string]any{"stop_reason": "tool_use", "content": []any{map[string]any{"type": "tool_use", "name": "Edit", "input": map[string]any{"file_path": filepath.Join(j.root, `下载\venv\Lib\site-packages\onnxruntime\api.py`), "new_string": "x"}}}}})
		}
		j.end("好了。")
		if edit {
			j.expect(j.find(old, nil))
		} else {
			j.expect(j.find(old, nil), `下载\venv`)
		}
	}
}

// A package of what was made is meant for somebody.
func TestPackedByTheAgentStays(t *testing.T) {
	for _, how := range []string{`powershell Compress-Archive out 测试包.zip`, `npm ci && npm run build && 7z a 测试包.zip dist`, `pip install x && tar -czf 测试包.zip dist`} {
		j := newJob(t, "claudecode")
		j.run(how)
		j.put(`测试包.zip`, 200)
		j.end("好了。")
		j.expect(j.find(old, nil))
	}
}

// An agent from another project that only looked around says nothing about what
// is in use here. One that starts a program in here does.
func TestVisitors(t *testing.T) {
	visit := func(j *job, text string) Session {
		v := &job{t: j.t, root: j.root, from: j.t.TempDir(), began: j.began.Add(24 * time.Hour), agent: "claudecode"}
		v.ask("看看")
		v.run(text)
		return v.sessions()[0]
	}
	j := newJob(t, "claudecode")
	j.run(`curl -L https://example.com/sdk.zip -o temp/sdk.zip && tar -xf temp/sdk.zip -C temp/pack`)
	j.put(`temp\sdk.zip`, 40)
	j.put(`temp\pack\cc.exe`, 60)
	before := j.find(old, nil)
	j.expect(before, "temp")
	after := j.find(old, nil, visit(j, `ls "`+j.root+`\temp\pack"`))
	j.expect(after, "temp")
	if before[0].Score != after[0].Score {
		t.Errorf("a look around changed the score from %v to %v", before[0].Score, after[0].Score)
	}
	// Or who says that it has to stay.
	for _, c := range []struct {
		user, agent string
		want        []string
	}{
		{j.root + `\temp\pack 不要删`, "", nil},
		{j.root + ` 里的 temp 不要删`, "", nil},
		{"看看 " + j.root, "`" + j.root + "\\temp\\pack` 不要删。", nil},
		{"看看 " + j.root, "`temp` 不要删。", []string{"temp"}}, // a folder of its own
		{"temp 不要删", "", []string{"temp"}},
		{"什么都别删", "", []string{"temp"}},
	} {
		other := &job{t: t, from: t.TempDir(), began: j.began, agent: "claudecode"}
		other.ask(c.user)
		other.end(c.agent)
		if j.expect(j.find(old, nil, other.sessions()[0]), c.want...); t.Failed() {
			t.Fatal(c)
		}
	}
	// Nobody knows where a session belongs that no scan listed. It says so itself.
	stray := &job{t: t, from: j.root, began: j.began, agent: "claudecode"}
	stray.ask("看看")
	stray.end("`temp` 不要删。")
	lost := stray.sessions()[0]
	lost.Folder = ""
	j.expect(j.find(old, nil, lost))
	// What a helper is asked, and a summary of what was said, come from no user.
	helper := &job{t: t, from: t.TempDir(), began: j.began.Add(24 * time.Hour), agent: "claudecode"}
	helper.ask("看看 " + j.root + " 。temp 不要删")
	helper.ask("什么都别删") // in its own project, which nobody looks through
	said := helper.sessions()[0]
	path := filepath.Join(filepath.Dir(said.Path), "subagents", "agent-1.jsonl")
	if err := errors.Join(os.Mkdir(filepath.Dir(path), 0700), os.Rename(said.Path, path)); err != nil {
		t.Fatal(err)
	}
	said.Path = path
	j.expect(j.find(30*time.Hour, nil, said), "temp")
	summary := &job{t: t, from: j.root, began: j.began.Add(24 * time.Hour), agent: "claudecode"}
	summary.line(0, map[string]any{"type": "user", "cwd": j.root, "isCompactSummary": true, "message": map[string]any{"content": "temp 不要删"}})
	j.expect(j.find(30*time.Hour, nil, summary.sessions()[0]), "temp")
	j.expect(j.find(30*time.Hour, nil, visit(j, `& "`+j.root+`\temp\pack\cc.exe" x.c`)))
}

func TestAnUnreadableSessionIsCounted(t *testing.T) {
	j := newJob(t, "claudecode")
	list := j.sessions()
	bad := filepath.Join(t.TempDir(), "bad.jsonl.zst")
	if err := os.WriteFile(bad, []byte("\x28\xb5\x2f\xfdno"), 0600); err != nil {
		t.Fatal(err)
	}
	v, err := Look(context.Background(), []string{j.root}, append(list, Session{Path: bad, Agent: "codex", Folder: j.root}, Session{Path: bad + ".gone", Agent: "codex"}))
	if err != nil || v.Deaf(j.root) == nil || !strings.Contains(v.Deaf(j.root).Error(), bad) || strings.Contains(v.Deaf(j.root).Error(), ".gone") {
		t.Errorf("deaf %v, %v", v.Deaf(j.root), err)
	}
}

// A key, a database or a trained model may be the only one, also when it came out
// of an archive and is older than its place here. Another thing was made last, so
// that alone does not keep the folder.
func TestWhatMayBeTheOnlyOne(t *testing.T) {
	scene := func(t *testing.T, name string, old bool) []Leaf {
		j := newJob(t, "claudecode")
		start := time.Now().Add(-9 * 24 * time.Hour)
		j.began, j.lines = start, nil
		j.ask("做一个片头")
		j.run(`Expand-Archive D:/x/pack.zip temp/p && python make.py --out 成片/a.mp4`)
		for _, f := range []struct {
			name string
			size int64
		}{{`temp\p\core.dll`, 60e6}, {`temp\p\` + name, 50e3}} {
			p := filepath.Join(j.root, f.name)
			testenv.Aged(t, p, f.size, start.Add(5*time.Second))
			if was := start.Add(-300 * 24 * time.Hour); old {
				if err := os.Chtimes(p, was, was); err != nil {
					t.Fatal(err)
				}
			}
		}
		testenv.Aged(t, filepath.Join(j.root, `成片\a.mp4`), 30e6, start.Add(12*time.Second))
		j.end("好了，在 成片/a.mp4。")
		return j.find(0, nil)
	}
	for name, stays := range map[string]bool{
		"prod.pem": true, ".env": true, "vault.kdbx": true, "users.sqlite": true, "events.duckdb": true,
		"lora.safetensors": true, "q4.GGUF": true, "last.ckpt": true, "best.pt": true, "net.pth": true, "a.onnx": true, "pytorch_model.bin": true,
		"read.txt": false, "Thumbs.db": false, `Lib\site-packages\paths.pth`: false, `node_modules\a\test.pem`: false,
	} {
		for _, old := range []bool{false, true} {
			if got := scene(t, name, old); (len(got) == 0) != stays {
				t.Errorf("%s, old %v: %+v", name, old, got)
			}
		}
	}
}
