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
		j.run(`curl -L https://example.com/sdk.zip -o temp/sdk.zip && python unpack.py --out temp/pack`)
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
	j.run(`curl -L https://example.com/sdk.zip -o temp/sdk.zip && python unpack.py --out temp/pack`)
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
		j.run(`ffmpeg -i source.mp4 ` + filepath.ToSlash(c.folder) + `/%d.jpg && ffmpeg -i %d.jpg 成片/a.mp4`)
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

// While an agent downloads something to temp, the user puts files of their own
// there. Nothing the agent ran names them, so the folder does not go with them in
// it. What is the agent's is still listed, by itself.
func TestWhatTheUserPutThereMeanwhile(t *testing.T) {
	const download = `curl -L https://example.com/sdk.zip -o temp/sdk.zip`
	sdk, whole := []string{`temp\sdk.zip`}, []string{"temp"}
	for _, c := range []struct {
		name, run string
		files     []string // next to temp\sdk.zip
		want      []string
	}{
		{"nothing", download, nil, whole},
		{"a contract and photos", download, []string{`temp\contract.zip`, `temp\photos\photo.jpg`}, sdk},
		{"a parcel", download, []string{`temp\contract.zip`}, sdk},
		{"a photo in a folder", download, []string{`temp\photos\photo.jpg`}, sdk},
		{"a document", download, []string{`temp\合同.docx`}, sdk},
		{"a recording", download, []string{`temp\会议.m4a`}, sdk},
		{"a kind nobody knows", download, []string{`temp\house.dwg`}, sdk},
		{"a program", download, []string{`temp\setup.exe`}, sdk},
		{"where a command ran", "cd temp && " + strings.Replace(download, "temp/", "", 1), []string{`temp\contract.zip`, `temp\photos\photo.jpg`}, sdk},
		{"a program while it fetched one", "cd temp && " + strings.Replace(download, "temp/", "", 1), []string{`temp\setup.exe`}, sdk},
		{"a game while something ran there", download + " && ls temp/ > list.txt", []string{`temp\game\game.exe`}, sdk},
		{"while it unpacked elsewhere", download + ` && tar -xf temp/sdk.zip -C 'D:\other\temp'`, []string{`temp\game\game.exe`}, sdk},
		{"in the temp of the system", download + ` && python shoot.py --out "$env:TEMP\photos"`, []string{`temp\photos\photo.jpg`}, sdk},
		{"in a folder it only made", download + "; $x = mkdir -p temp/input", []string{`temp\input\会议.m4a`}, sdk},
		{"in a folder it emptied", download + "; (rm -rf temp/photos)", []string{`temp\photos\photo.jpg`}, sdk},
		{"next to much that is a program", download + " && tar -xf temp/sdk.zip -C temp/big", []string{`temp\big\cc.exe`, `temp\photos\photo.jpg`}, append([]string{`temp\big`}, sdk...)},
		{"a name like those it makes", download + " && ffmpeg -i a.mp4 temp/frame_%04d.png", []string{`temp\frame_0001.png`, `temp\frame_x.jpg`}, sdk},
		{"a picture like those it makes", download + " && ffmpeg -i a.mp4 temp/frame_%04d.png", []string{`temp\frame_0001.png`, `temp\photo.png`}, sdk},
		{"a parcel called like them", download + " && tar -xf temp/photos.zip", []string{`temp\photos\photo.jpg`}, sdk},
		{"next to what was unpacked", download + " && tar -xf temp/sdk.zip -C temp && temp/sdk-1.2/cc.exe --version", []string{`temp\sdk-1.2\cc.exe`, `temp\photos\photo.jpg`}, append([]string{`temp\sdk-1.2`}, sdk...)},
		{"the agent looked at it", download + "; ls temp/photos/; ls temp/contract.zip", []string{`temp\contract.zip`, `temp\photos\photo.jpg`}, sdk},
		{"a word it said", download + " && python make.py --what photos", []string{`temp\photos\photo.jpg`}, sdk},
		{"in a folder it made", download + " && python unpack.py --out temp/sdk", []string{`temp\sdk\cc.exe`, `temp\contract.docx`}, append([]string{`temp\sdk`}, sdk...)},

		// Naming an output folder alone does not account for its contents.
		{"it named the file", download + " && curl https://example.com/a -o temp/photos/photo.jpg", []string{`temp\photos\photo.jpg`}, whole},
		{"it named the parcel", download + " && curl https://example.com/a -o temp/b.zip", []string{`temp\b.zip`}, whole},
		{"it named the folder", download + " && python fetch.py --out temp/photos", []string{`temp\photos\photo.jpg`}, sdk},
		{"a parcel while it filled the folder", download + " && python fetch.py --out temp/photos", []string{`temp\photos\all.zip`}, sdk},
		{"a word for a folder where it ran", "cd temp && " + strings.Replace(download, "temp/", "", 1) + " && python fetch.py --out photos", []string{`temp\photos\photo.jpg`}, sdk},
		{"it unpacked it there", download + " && tar -xf temp/sdk.zip -C temp && temp/sdk-1.2/cc.exe --version", []string{`temp\sdk-1.2\cc.exe`, `temp\sdk-1.2\docs\logo.png`}, whole},
		{"it cloned it there", "cd temp && " + strings.Replace(download, "temp/", "", 1) + " && npm install three", []string{`temp\node_modules\three\three.js`, `temp\node_modules\three\logo.png`}, whole},
		{"by the name it had there", "cd temp && " + strings.Replace(download, "temp/", "", 1) + " && curl -LO https://example.com/files/photo.jpg?raw=1", []string{`temp\photo.jpg`}, whole},
		{"by that name, in a folder it said", download + " && wget -P temp https://example.com/files/photo.jpg", []string{`temp\photo.jpg`}, whole},
		{"a short name", "cd temp && " + strings.Replace(download, "temp/", "", 1) + " && python shoot.py --out img", []string{`temp\img\a.png`}, sdk},
		{"by a number", download + " && ffmpeg -i a.mp4 temp/frame_%04d.png", []string{`temp\frame_0001.png`, `temp\frame_0002.png`}, whole},
		{"by the folder it is in", `Invoke-WebRequest https://example.com/sdk.zip -OutFile "$PWD\temp\sdk.zip"; python shoot.py --out "$PWD\temp\shots"`, []string{`temp\shots\a.png`}, sdk},
		{"by a name for the folder", `$dir = "$PWD\temp"; Invoke-WebRequest https://example.com/sdk.zip -OutFile "$dir\sdk.zip"`, nil, whole},
		{"put together", download + " && python - <<'EOF'\nout = Path('temp') / 'shots'\nEOF", []string{`temp\shots\a.png`}, sdk},
		{"right behind the option", download + " && 7z x temp/sdk.zip -otemp && temp/sdk-1.2/cc.exe --version", []string{`temp\sdk-1.2\cc.exe`, `temp\sdk-1.2\logo.png`}, whole},
		{"pictures of a package", download + " && python -m venv temp/env", []string{`temp\env\Lib\site-packages\docx\default.docx`}, whole},
		{"a parcel it fetched to its folder", download + " && wget -P temp/more https://example.com/latest", []string{`temp\more\b.zip`}, sdk},
		{"an unverified cache", download + " && msedge --headless --user-data-dir=temp/edge", []string{`temp\edge\Default\Cache\f_1`}, sdk},
		{"a log", download, []string{`temp\run.log`, `temp\desktop.ini`}, sdk},
		{"empty", download, []string{`temp\0.png`}, sdk},
	} {
		for _, agent := range []string{"claudecode", "codex", "dsh"} {
			t.Run(c.name+"/"+agent, func(t *testing.T) {
				j := newJob(t, agent)
				j.run(c.run)
				j.put(`temp\sdk.zip`, 40)
				for _, f := range c.files {
					mb := 0.2
					switch filepath.Base(f) {
					case "cc.exe":
						mb = 40
						if strings.Contains(f, "big") {
							mb = 200
						}
					case "0.png":
						mb = 0
					}
					j.put(f, mb)
				}
				j.end("好了。")
				j.expect(j.find(old, nil), c.want...)
			})
		}
	}
}

func TestReadingAFileDoesNotMakeItAnUnpackOutput(t *testing.T) {
	for _, agent := range []string{"claudecode", "codex", "dsh"} {
		t.Run(agent, func(t *testing.T) {
			j := newJob(t, agent)
			j.run(`curl -L https://example.com/sdk.zip -o temp/sdk.zip`)
			j.run(`tar -xf temp/sdk.zip -C temp && temp/sdk-1.2/cc.exe --version`)
			j.made(thing{`temp\sdk.zip`, 40, 5}, thing{`temp\sdk-1.2\cc.exe`, 40, 5}, thing{`temp\photos\sub\photo.jpg`, 0.2, 5})
			began := j.began
			j.began = began.Add(30 * time.Second)
			j.tool("view_image", map[string]any{"path": filepath.Join(j.root, `temp\photos\sub\photo.jpg`)})
			j.began = began.Add(60 * time.Second)
			j.end("好了。")
			for _, leaf := range j.find(old, nil) {
				rel, _ := filepath.Rel(j.root, leaf.Path)
				if leaf.Dir && (rel == `temp` || rel == `temp\photos` || strings.HasPrefix(rel, `temp\photos\`)) {
					t.Errorf("listed a folder that can carry the user's photo: %s", rel)
				}
			}
		})
	}
}

func TestDshToolReadIsHeard(t *testing.T) {
	j := newJob(t, "dsh")
	path := filepath.Join(j.root, `temp\photos\sub\photo.jpg`)
	j.put(`temp\photos\sub\photo.jpg`, 0.2)
	j.tool("view_image", map[string]any{"path": path})
	j.end("濂戒簡銆?")

	v, err := Look(context.Background(), []string{j.root}, j.sessions())
	if err != nil {
		t.Fatal(err)
	}
	s := v.scene(j.root)
	if s == nil {
		t.Fatal("project scene missing")
	}
	n := (&woods{trees: []*tree{s.tree}}).at(path)
	if n == nil || len(n.uses) == 0 {
		t.Fatal("DSH tool read did not reach the usage clues", n)
	}
}

func TestUnpackedToolDoesNotVouchForAnArchiveOrDocument(t *testing.T) {
	j := ago(t, 2, "做一个片头")
	j.run(`tar -xf temp/sdk.zip -C temp/sdk && temp/sdk/cc.exe --version`)
	j.made(thing{`temp\sdk\cc.exe`, 200, 5}, thing{`temp\sdk\contract.zip`, 40, 5}, thing{`temp\sdk\manual.pdf`, 40, 5})
	j.end("濂戒簡銆?")
	v, err := Look(context.Background(), []string{j.root}, j.sessions())
	if err != nil {
		t.Fatal(err)
	}
	s := v.scene(j.root)
	for _, rel := range []string{`temp\sdk\contract.zip`, `temp\sdk\manual.pdf`} {
		n := (&woods{trees: []*tree{s.tree}}).at(j.path(rel))
		if n == nil || !n.parent.whole() || !n.parent.ran {
			t.Fatalf("fixture is not an executed unpacked tool: %s, %v", rel, n)
		}
		if n.inUnpackedWhole() {
			t.Fatalf("unpacked tool vouched for user content: %s", rel)
		}
	}
	j.expect(j.find(0, nil))
}

// A folder, a sibling or even the text of a script is not a record of a write.
func TestHowItIsKnownWhoPutIt(t *testing.T) {
	const download = `curl -L https://example.com/sdk.zip -o temp/sdk.zip`
	at := func(j *job, seconds int, do func()) {
		began := j.began
		j.began = began.Add(time.Duration(seconds) * time.Second)
		do()
		j.began = began
	}
	for _, c := range []struct {
		name, agent string
		do          func(j *job)
		want        []string
	}{
		{"it used the photos later", "claudecode", func(j *job) {
			j.made(thing{`temp\photos\photo.jpg`, 0.2, 30})
			at(j, 170, func() { j.run("python look.py temp/photos") })
		}, []string{`temp\sdk.zip`}},
		{"and the parcel", "claudecode", func(j *job) {
			j.made(thing{`temp\contract.zip`, 0.2, 30})
			at(j, 40, func() { j.run("tar -xf temp/contract.zip") })
		}, []string{`temp\sdk.zip`}},
		{"it had made the folder a moment before", "claudecode", func(j *job) {
			j.made(thing{`temp\shots\a.png`, 0.2, 30})
			at(j, 60, func() { j.run("python look.py temp/shots") })
		}, []string{`temp\sdk.zip`}},
		{"it said before where they go", "claudecode", func(j *job) {
			j.made(thing{`temp\photos\photo.jpg`, 0.2, 90})
			at(j, 60, func() { j.run("python look.py temp/photos") })
		}, []string{`temp\sdk.zip`}},
		{"it moved something there", "claudecode", func(j *job) {
			j.made(thing{`temp\photos\photo.jpg`, 0.2, 30}, thing{`temp\photos\a.png`, 0.2, 172})
			at(j, 170, func() { j.run("mv out/a.png temp/photos") })
		}, []string{`temp\sdk.zip`}},
		{"it moved many things there", "claudecode", func(j *job) {
			j.made(thing{`temp\photos\photo.jpg`, 0.2, 30})
			at(j, 170, func() { j.run("mv out/*.png temp/photos") })
		}, []string{`temp\sdk.zip`}},
		{"it moved other ones", "claudecode", func(j *job) {
			j.made(thing{`temp\photos\photo.jpg`, 0.2, 30})
			at(j, 170, func() { j.run("mv out photos") })
		}, []string{`temp\sdk.zip`}},
		{"it moved something next to them", "claudecode", func(j *job) {
			j.made(thing{`temp\photos\photo.jpg`, 0.2, 30})
			at(j, 170, func() { j.run("mv temp/photos/a temp/photos/b") })
		}, []string{`temp\sdk.zip`}},
		{"a cache in a folder of its own, next to older ones", "claudecode", func(j *job) {
			j.made(thing{`temp\job1\a.log`, 0.001, -500}, thing{`temp\job1\edge\Cache\f_1`, 0.2, 70})
			at(j, 60, func() { j.run("msedge --headless --user-data-dir=temp/job1/edge") })
		}, []string{`temp\sdk.zip`}},
		{"a program runs it", "codex", func(j *job) {
			j.made(thing{`temp\shots\a.png`, 0.2, 70})
			j.line(60*time.Second, map[string]any{"type": "response_item", "payload": map[string]any{"type": "custom_tool_call", "name": "exec", "input": "await run(String.raw`python shoot.py --out temp\\shots`)", "call_id": "x"}})
			j.line(80*time.Second, map[string]any{"type": "response_item", "payload": map[string]any{"type": "custom_tool_call_output", "call_id": "x"}})
		}, []string{`temp\sdk.zip`}},
		{"the folder was there before", "claudecode", func(j *job) {
			j.made(thing{`temp\photos\a.log`, 0.001, -500}, thing{`temp\photos\photo.jpg`, 0.2, 90})
			at(j, 60, func() { j.run("python look.py temp/photos") })
		}, []string{`temp\sdk.zip`}},
		{"it took long to unpack", "claudecode", func(j *job) {
			j.made(thing{`temp\sdk-1.2\cc.exe`, 5, 65}, thing{`temp\sdk-1.2\docs\logo.png`, 0.2, 75})
			at(j, 60, func() { j.run("tar -xf temp/sdk.zip -C temp") })
			at(j, 190, func() { j.run("temp/sdk-1.2/cc.exe --version") })
		}, []string{"temp"}},
		{"a document in what it unpacked", "claudecode", func(j *job) {
			j.made(thing{`temp\big\bin\cc.exe`, 200, 65}, thing{`temp\big\合同.docx`, 0.2, 150})
			at(j, 60, func() { j.run("tar -xf temp/sdk.zip -C temp/big") })
			at(j, 90, func() { j.run("temp/big/bin/cc.exe --version") })
		}, []string{`temp\sdk.zip`}},
		{"it never used what came while it unpacked", "claudecode", func(j *job) {
			j.made(thing{`temp\看图\cc.exe`, 5, 65})
			at(j, 60, func() { j.run("tar -xf temp/sdk.zip -C temp") })
		}, []string{`temp\sdk.zip`}},
		{"it used what came while it did something else", "claudecode", func(j *job) {
			j.made(thing{`temp\看图\a.dll`, 5, 65})
			at(j, 60, func() { j.run("python make.py temp/") })
			at(j, 190, func() { j.run("python b.py temp/看图") })
		}, []string{`temp\sdk.zip`}},
		{"it says where from another folder", "claudecode", func(j *job) {
			j.made(thing{`temp\job1\a.log`, 0.001, 62}, thing{`temp\shots\a.png`, 0.2, 70})
			from := j.from
			j.from = j.path(`temp\job1`)
			at(j, 60, func() { j.run(`python shoot.py --out "$ROOT/temp/shots"`) })
			j.from = from
		}, []string{`temp\sdk.zip`}},
		{"a word, where it went by the full path", "claudecode", func(j *job) {
			j.made(thing{`temp\img\a.png`, 0.2, 70})
			at(j, 60, func() { j.run(`cd "` + j.path("temp") + `"; python shoot.py --out img`) })
		}, []string{`temp\sdk.zip`}},
		{"it gave them another name", "claudecode", func(j *job) {
			j.made(thing{`temp\shots\a.png`, 0.2, 30})
			at(j, 170, func() { j.run("mv temp/a temp/shots") })
		}, []string{`temp\sdk.zip`}},
		{"it went there by the full path", "claudecode", func(j *job) {
			j.made(thing{`temp\a.png`, 0.2, 70})
			at(j, 60, func() { j.run(`cd "` + j.path("temp") + `"; curl -LO https://example.com/a.png`) })
		}, []string{"temp"}},
		{"it went there as Unix writes it", "claudecode", func(j *job) {
			j.made(thing{`temp\a.png`, 0.2, 70})
			at(j, 60, func() {
				j.run("cd /" + strings.Replace(filepath.ToSlash(j.path("temp")), ":", "", 1) + "; curl -LO https://example.com/a.png")
			})
		}, []string{"temp"}},
		{"a tool was done before the picture arrived", "claudecode", func(j *job) {
			j.tool("mcp__browser__take_screenshot", map[string]any{"filename": "temp/shots/a.png"})
			j.made(thing{`temp\shots\a.png`, 0.2, 30})
		}, []string{`temp\sdk.zip`}},
		{"a tool only listed them", "claudecode", func(j *job) {
			j.tool("mcp__files__list_directory", map[string]any{"path": "temp/shots/a.png"})
			j.made(thing{`temp\shots\a.png`, 0.2, 30})
		}, []string{`temp\sdk.zip`}},
		{"a script says so that is gone", "claudecode", func(j *job) {
			j.line(2*time.Second, map[string]any{"type": "assistant", "cwd": j.from, "message": map[string]any{"stop_reason": "tool_use", "content": []any{map[string]any{"type": "tool_use", "name": "Write", "id": "w", "input": map[string]any{"file_path": j.path("shoot.py"), "content": `page.screenshot(path="temp/shots/a.png")`}}}}})
			j.made(thing{`temp\shots\a.png`, 0.2, 90})
			at(j, 60, func() { j.run("python shoot.py && rm shoot.py") })
		}, []string{`temp\sdk.zip`}},
		{"a script names the parcel", "claudecode", func(j *job) {
			j.line(2*time.Second, map[string]any{"type": "assistant", "cwd": j.from, "message": map[string]any{"stop_reason": "tool_use", "content": []any{map[string]any{"type": "tool_use", "name": "Write", "id": "w", "input": map[string]any{"file_path": j.path("fetch.py"), "content": `save("temp/b.zip")`}}}}})
			j.made(thing{`temp\b.zip`, 0.2, 120})
			at(j, 60, func() { j.run("python fetch.py && rm fetch.py") })
		}, []string{`temp\sdk.zip`}},
		{"it was written down late", "claudecode", func(j *job) {
			j.made(thing{`temp\a.png`, 0.2, 59})
			at(j, 60, func() { j.run("ffmpeg -i movie.mp4 temp/a.png") })
		}, []string{"temp"}},
		{"it worked in there", "codex", func(j *job) {
			j.made(thing{`temp\job1\a.png`, 0.2, 70})
			from := j.from
			j.from = j.path(`temp\job1`)
			at(j, 60, func() { j.run("python ../../shoot.py") })
			j.from = from
		}, []string{`temp\sdk.zip`}},
		{"it wrote a script while it waited", "codex", func(j *job) {
			j.made(thing{`temp\sdk\cc.exe`, 5, 100}, thing{`temp\sdk\manual.pdf`, 0.2, 100})
			at(j, 60, func() { j.run("tar -xf temp/sdk.zip -C temp/sdk") })
			j.line(85*time.Second, map[string]any{"type": "response_item", "payload": map[string]any{"type": "custom_tool_call", "name": "apply_patch", "input": "*** Add File: a.py\n+open('temp/list.json')", "call_id": "p"}})
			at(j, 90, func() { j.tool("write_stdin", map[string]any{"session_id": 1}) })
		}, []string{`temp\sdk.zip`}},
		{"it waited twice", "codex", func(j *job) {
			j.made(thing{`temp\sdk\cc.exe`, 5, 130}, thing{`temp\sdk\manual.pdf`, 0.2, 130})
			at(j, 60, func() { j.run("tar -xf temp/sdk.zip -C temp/sdk") })
			at(j, 90, func() { j.tool("write_stdin", map[string]any{"session_id": 1}) })
			at(j, 120, func() { j.tool("write_stdin", map[string]any{"session_id": 1}) })
		}, []string{`temp\sdk.zip`}},
		{"next to what it named", "claudecode", func(j *job) {
			j.made(thing{`temp\shots\a.png`, 0.2, 70}, thing{`temp\shots\a.json`, 0.2, 70})
			at(j, 60, func() { j.run("ffmpeg -i movie.mp4 temp/shots/a.png") })
		}, []string{"temp"}},
		{"a parcel next to what it named", "claudecode", func(j *job) {
			j.made(thing{`temp\shots\a.png`, 0.2, 70}, thing{`temp\shots\contract.zip`, 0.2, 62})
			at(j, 60, func() { j.run("ffmpeg -i movie.mp4 temp/shots/a.png") })
		}, []string{`temp\sdk.zip`}},
		{"it was still unpacking", "codex", func(j *job) {
			j.made(thing{`temp\sdk\cc.exe`, 5, 100}, thing{`temp\sdk\manual.pdf`, 0.2, 100})
			at(j, 60, func() { j.run("tar -xf temp/sdk.zip -C temp/sdk") })
			at(j, 90, func() { j.tool("write_stdin", map[string]any{"session_id": 1}) })
		}, []string{`temp\sdk.zip`}},
		{"it was done with that", "codex", func(j *job) {
			j.made(thing{`temp\sdk\cc.exe`, 5, 100}, thing{`temp\sdk\manual.pdf`, 0.2, 100})
			at(j, 60, func() { j.run("tar -xf temp/sdk.zip -C temp/sdk") })
			at(j, 90, func() { j.run("echo") })
		}, []string{`temp\sdk.zip`}},
	} {
		t.Run(c.name, func(t *testing.T) {
			j := ago(t, 6, "做一个片头")
			if c.agent != j.agent {
				j.agent, j.lines = c.agent, nil
				j.ask("做一个片头")
			}
			j.run(download)
			j.made(thing{`temp\sdk.zip`, 40, 5})
			c.do(j)
			at(j, 200, func() { j.end("好了。") })
			j.expect(j.find(0, nil), c.want...)
		})
	}
	// The folder of a project is not one it made for something.
	for _, dir := range []string{"temp-2", "build", "下载sdk"} {
		j := newJob(t, "claudecode")
		j.run("ls 片头/" + dir + "; cd 片头/ && tar -xf a.zip")
		j.put(`片头\旁白.wav`, 100)
		j.put(`片头\`+dir+`\cc.exe`, 40)
		j.put(`片头\`+dir+`\photo.jpg`, 0.2)
		j.end("好了。")
		j.expect(j.find(old, nil))
	}

	// Nor is a word in its name one for a place like temp.
	for name, c := range map[string]struct {
		run         string
		files, want []string
	}{
		"a project called like one": {`cd 视频下载器/ && ` + download, []string{`视频下载器\temp\sdk.zip`, `视频下载器\temp\photos\photo.jpg`}, []string{`视频下载器\temp\sdk.zip`}},
		"a folder with more name":   {`curl -L https://example.com/sdk.zip -o 临时资料/sdk.zip`, []string{`临时资料\sdk.zip`, `临时资料\photo.jpg`}, []string{`临时资料\sdk.zip`}},
		"a parcel there":            {`dotnet build -c Debug`, []string{`obj\Debug\app.pdb`, `obj\Debug\a.zip`}, nil},
		"what is built":             {`dotnet build -c Debug`, []string{`obj\Debug\app.pdb`, `obj\Debug\a.json`}, []string{`obj\Debug`}},
		"a sound there":             {`dotnet build -c Debug`, []string{`obj\Debug\app.pdb`, `obj\Debug\会议.m4a`}, nil},
		"unpacked":                  {`tar -xf a.zip -C extracted`, []string{`extracted\app.pdb`, `extracted\logo.png`}, []string{"extracted"}},
		"a picture in a profile":    {`msedge --headless --user-data-dir=edge-cache`, []string{`edge-cache\Default\app.pdb`, `edge-cache\Default\a.png`}, nil},
		"one that is gone":          {`curl -L https://example.com/sdk.zip -o 临时资料/sdk.zip; curl -L https://example.com/a.zip -o 临时资料/a.zip`, []string{`临时资料\sdk.zip`, `临时资料\photo.jpg`}, []string{`临时资料\sdk.zip`}},
		"a picture there":           {`dotnet build -c Debug`, []string{`obj\Debug\app.pdb`, `obj\Debug\photo.jpg`}, nil},
		"a parcel it built":         {`cmake --build build`, []string{`build\app.pdb`, `build\a.zip`}, []string{"build"}},
	} {
		t.Run(name, func(t *testing.T) {
			j := newJob(t, "claudecode")
			j.run(c.run)
			for _, f := range c.files {
				mb := 0.2
				if filepath.Base(f) == "sdk.zip" || filepath.Base(f) == "app.pdb" {
					mb = 40
				}
				j.put(f, mb)
			}
			j.end("好了。")
			j.expect(j.find(old, nil), c.want...)
		})
	}

	// Another conversation counts, whichever is read first, but not one about
	// something else that says a common name.
	for _, c := range []struct {
		from, run string
		want      []string
		days      int
	}{
		{"", "python shoot.py --out temp/photos", []string{`temp\sdk.zip`}, 0},
		{"", "python shoot.py --out temp/photos", []string{`temp\sdk.zip`}, 2},
		{"", "python shoot.py --out temp/photos/a.png", []string{`temp\sdk.zip`}, 0},
		{"", "python shoot.py --out temp/photos/a.png", []string{`temp\sdk.zip`}, 2},
		{"", "mv temp/a temp/photos", []string{`temp\sdk.zip`}, 2},
		{t.TempDir(), "python shoot.py photo.jpg", []string{`temp\sdk.zip`}, 0},
	} {
		j := ago(t, 6, "做一个片头")
		j.run(download)
		j.made(thing{`temp\sdk.zip`, 40, 5}, thing{`temp\photos\photo.jpg`, 0.2, 30})
		at(j, 170, func() { j.run("python look.py temp/photos temp/photos/photo.jpg") })
		at(j, 200, func() { j.end("好了。") })
		first := &job{t: t, root: j.root, from: cmp.Or(c.from, j.root), began: j.began.Add(-time.Hour - time.Duration(c.days)*24*time.Hour), agent: "claudecode"}
		first.ask("截几张图")
		first.run(c.run)
		first.end("好了。")
		j.expect(j.find(0, nil, first.sessions()...), c.want...)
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
