package leftover

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/zixin947/ajk/internal/testenv"
)

// heard plays messages of one session and tells what must stay after them, and
// what they only spoke of.
func heard(t *testing.T, w *woods, cwd string, say ...any) map[voice]string {
	t.Helper()
	h := hearer{ctx: t.Context(), t: &talk{}, woods: w, cwd: cwd, person: true, open: map[string]int{}}
	if n := w.at(cwd); n != nil {
		h.home = w.tree(n)
	}
	for i := 0; i < len(say); i += 2 {
		h.now++
		h.hear(say[i].(voice), strings.ToLower(say[i+1].(string)), "", false, [workCount]bool{})
	}
	last := map[voice]map[string]bool{shared: {}, stay: {}}
	for _, m := range h.t.names {
		if last[m.voice] != nil {
			last[m.voice][m.n.path()] = true
		}
	}
	out := map[voice]string{}
	for v, list := range last {
		out[v] = strings.Join(slices.Sorted(maps.Keys(list)), " ")
	}
	return out
}

func film() *woods {
	return forest(`J:\film`, "frames/a.jpg", "tools/x.exe", "tools/clean.exe", "scripts/run.py", "data/raw/1.csv", ".venv/lib.pyd", "交付/报告.pdf", "成片/a.mp4", "草稿/a.png", "temp/old.zip", "temp/pack/a.dll", "test-images/a.png", "素材/a.png", "素材 旧/b.png", "output files/b.png", "deliver/a.mp4", "output/b.mp4", "models/a.onnx")
}

// What the user and the agent told each other of is no leftover, whatever they
// said about it. An agent at work talks to itself.
func TestWhatIsSpokenOf(t *testing.T) {
	testenv.Home(t)
	w := film()
	for text, want := range map[string]string{
		"`frames\\` 约 1.4 GB，不再剪辑就可以删，用 `scripts\\` 里的脚本能重新生成。": "frames scripts",
		"程序启动时会读 `frames\\`。":       "frames",
		"原始帧在 frames。":              "frames",
		"把 temp 清掉，frames 跳过":       "frames temp",
		"see J:\\film\\data\\raw":   `data\raw`,
		"素材在素材里，成片放 output":         "output 成片 素材",
		"把字幕调大一点":                   "",
		"we rendered 1200 pictures": "",
	} {
		for _, v := range []voice{user, final} {
			if got := heard(t, w, `J:\film`, v, text); got[shared] != want {
				t.Errorf("voice %d, %s\n%q, want %q", v, text, got[shared], want)
			}
		}
		if got := heard(t, w, `J:\film`, told, text); got[shared] != "" {
			t.Errorf("at work, %s: %q", text, got[shared])
		}
	}
	// Another word of an agent is no name of something far down. The user's is.
	deep := forest(`J:\web`, "temp/profile/cache/index/a")
	if got := heard(t, deep, `J:\web`, final, "the index is rebuilt"); got[shared] != "" {
		t.Errorf("a word: %q", got[shared])
	}
	if got := heard(t, deep, `J:\web`, user, "rebuild the index"); got[shared] != `temp\profile\cache\index` {
		t.Errorf("the user's: %q", got[shared])
	}
}

func TestMustStay(t *testing.T) {
	testenv.Home(t)
	w := film()
	for text, want := range map[string]string{
		"不要删：\n- `frames\\`\n- `tools\\`":            "frames tools",
		"不要删\n- `frames`\n- `tools`":                 "frames tools",
		"不要删以下文件夹：\nframes\ntools":                   "frames tools",
		"`frames\\` 不能删除，`tools\\` 随时可以删。":           "frames tools", // too much rather than too little
		"please do not delete `data/raw`.":           `data\raw`,
		"`tools\\` cannot be deleted while it runs.": "tools",
		"`frames\\` 先留着。":                            "frames",
		"保留 frames。":                                 "frames",
		"`frames\\` 我还要用。":                           "frames",
		"不用删 `frames\\`。":                            "frames",
		"Keep `frames/`.":                            "frames",
		"I still need `frames/`.":                    "frames",
		"不要直接清空 `temp`。":                             "temp",
		"`temp/` 不要删。":                               "temp",
		"temp 不要删，我还要用":                              "temp",
		"temp不要删":                                    "temp",
		"别删素材":                                       "素材",
		"frames不要删，template 随便":                      "frames",
		"data/raw不要删":                                `data\raw`,
		"J:\\film\\data\\raw不要删":                     `data\raw`,
		"don't delete temp.":                         "temp",
		"不要删temp/":                                   "temp",
		"不要删temp\\pack":                              `temp\pack`,
		"不要删：temp/pack":                              `temp\pack`,
		"不要删（temp/pack）":                             `temp\pack`,
		"不要删“temp/pack”":                             `temp\pack`,
		"不要删，temp/pack":                              `temp\pack`,
		"请把temp/保留":                                  "temp",
		"@temp/ 不要删":                                 "temp",
		"不要删 ./temp":                                 "temp",
		"不要删 .\\temp":                                "temp",
		"temp 先不删":                                   "temp",
		"禁止删除 temp":                                  "temp",
		"temp 不准删":                                   "temp",
		"不要误删 temp":                                  "temp",
		"temp 不要给我删了":                                "temp",
		"temp 我后面还要":                                 "temp",
		"temp 正在用，别的随便":                              "temp",
		"temp 有用":                                    "temp",
		"不要碰 temp":                                   "temp",
		"temp 不能丢":                                   "temp",
		"temp 不要刪，還要用":                               "temp",
		"dont delete temp":                           "temp",
		"don't ever delete temp":                     "temp",
		"temp must be kept":                          "temp",
		"temp is still in use":                       "temp",
		"don't wipe temp":                            "temp",
		"leave temp as is":                           "temp",
		"temp 里是我的东西\n不要删":                           "temp",
		"temperature 不要删":                            ".", // not here, so it may be anything
		"my-temp 不要删":                                ".",
		"D:\\other\\temp 不要删":                        "",
		"set-content 'temp/gone.py' -encoding utf8，保留中文。": "",
	} {
		if got := heard(t, w, `J:\film`, user, text); got[stay] != want {
			t.Errorf("%s\nmust stay %q, want %q", text, got[stay], want)
		}
	}
	const report = "## 不要动\n- `frames` 不要碰\n- `tools`\n- 不要直接清空 `temp`。里面的 `data` 有报告引用\n\n## 别的\n- `output`"
	if got := heard(t, w, `J:\film`, final, report); got[stay] != "data frames temp tools" {
		t.Errorf("a list with claims in it: %q", got[stay])
	}
	// Words that only look like it, and lines that only stand below.
	long := "\n" + strings.Repeat("这是一段很长的任务说明。", 40)
	for _, c := range []struct {
		v          voice
		text, want string
	}{
		{user, "像在用户电脑上那样干活，成品放 `output`", ""},
		{user, "不用 c 盘的 temp", ""},
		{user, "c 盘 temp 里的东西留着", ""},
		{user, "j 盘的 temp 留着", "temp"},
		{user, "- 旧的先改名保留\n- 用 `temp` 放临时文件" + long, ""},
		{user, "要保留的：\n- 成片，在 `output`\n- `素材`\n\n别的：\n- `temp`" + long, "output 成片 素材"},
		{user, "要保留的：\n\noutput\n素材\n\n用 temp 放临时文件" + long, "output 素材"},
		{user, "- 保留：\n  - `output`\n  - `素材`\n- 试跑：\n  - `temp`" + long, "output 素材"},
		{final, "- `output/b.mp4`：没有用任何采样素材。\n\n**占用**：\n- `frames` 是原始帧", ""},
		{final, "- 它会覆盖现有的 mp4，想保留就先另存一份\n\n**占用**\n- `frames` 是原始帧", ""},
		{final, "`frames` 只在重新剪辑时用得到，不剪的话可以删。", ""},
		{final, "`frames` 可以删，`tools` 留着。", "tools"},
		{final, "`frames` 可以删，但我建议留着。", "frames"},
		{final, "确认过 `frames` 外没有留下东西。", ""},
		{final, "`frames` 里留下了 1200 张图。", ""},
		{final, "`tools` 是重新渲染要用的。", "tools"},
		{final, "成片在 `output`。\n\n## 不要动\n`frames` 是原始帧。\n\n`tools` 是工具。\n\n## 别的\n`temp`", "frames tools"},
		{final, "不要删 `成片 v2`，成片在 `output`。", "output 成片"}, // it may mean that
		{final, "成片在 `output`。不要删 `gone`。", ""},
	} {
		if got := heard(t, w, `J:\film`, c.v, c.text); got[stay] != c.want {
			t.Errorf("voice %d, %s\nmust stay %q, want %q", c.v, c.text, got[stay], c.want)
		}
	}
	// At work, an agent says of one thing what it keeps, not of the last one.
	for text, want := range map[string]string{
		"正在导出 `frames\\`。每段动作前保留 2 秒。": "",
		"渲染到 `output\\`，保留透明通道。":       "",
		"完整导出 `data/raw` 已保留。":         `data\raw`,
		"`frames\\` 是原始帧。不要删。":         "frames",
		"接下来要用 `tools\\x.exe` 渲染。":     "",
	} {
		if got := heard(t, w, `J:\film`, told, text); got[stay] != want {
			t.Errorf("at work, %s: %q, want %q", text, got[stay], want)
		}
	}
	// To ask whether it is needed is not to say so. To ask for it is.
	for text, want := range map[string]string{
		"frames 还要用吗？": "", "是否还需要 frames？": "", "do you still need frames?": "", "查一下 frames 有没有被别处引用": "", "check whether frames is still in use": "", "frames 能不能先留着？": "frames", "frames 是不是不要删比较好？": "frames",
	} {
		if got := heard(t, w, `J:\film`, user, text); got[stay] != want {
			t.Errorf("a question, %s: %q, want %q", text, got[stay], want)
		}
	}
	// An agent's plain words are not the names of files far down.
	deep := forest(`J:\web`, "temp/profile/cache/index/a", "temp/x.zip")
	for text, want := range map[string]string{
		"keep the retained resources and drop the broad index.": "",
		"do not delete `index`.":                                `temp\profile\cache\index`,
		"do not delete temp/profile/cache/index.":               `temp\profile\cache\index`,
		"do not delete the cache/index folder.":                 `temp\profile\cache\index`,
	} {
		if got := heard(t, deep, `J:\web`, final, text); got[stay] != want {
			t.Errorf("%s: %q, want %q", text, got[stay], want)
		}
	}
	if got := heard(t, deep, `J:\web`, user, "do not delete the index"); got[stay] != `temp\profile\cache\index` {
		t.Errorf("the user: %q", got[stay])
	}
	// All of one name, since it does not say which.
	many := forest(`J:\web`, "app/temp/frames/1.jpg", "web/temp/frames/1.jpg", "a/b/frames/1.jpg", "c/frames/1.jpg", "d/frames/1.jpg")
	if got := heard(t, many, `J:\web`, user, "`frames` 不要删"); strings.Count(got[stay], "frames") != 5 {
		t.Errorf("namesakes: %q", got[stay])
	}
}

func TestShortKeepPhraseDoesNotEraseAFileClaim(t *testing.T) {
	if got := claims("keep this small file `temp/contract.zip`", user); len(got) == 0 {
		t.Fatal("lost a file preservation claim")
	}
	if got := claims("keep it lean", user); len(got) != 0 {
		t.Fatal("treated a general style request as a file preservation claim:", got)
	}
}

// The user answers an offer without naming it again.
func TestAnswerToAnOffer(t *testing.T) {
	testenv.Home(t)
	w := film()
	const offer = "`素材\\` 可以删。要我现在删掉吗？"
	for answer, want := range map[string]string{
		"不要，我还要用": "素材", "先留着": "素材", "不要删": "素材", "别，这些图是客户给的": "素材", "no, keep it": "素材", "等一下": "素材",
		"好": "", "删吧": "", "你觉得要不要改成扫当前目录": "", "要不要都行，删": "",
	} {
		if got := heard(t, w, `J:\film`, final, offer, user, answer); got[stay] != want {
			t.Errorf("%s: %q", answer, got)
		}
	}
	if got := heard(t, w, `J:\film`, final, offer, user, "把字幕调大一点"); got[stay] != "" {
		t.Errorf("no answer: %q", got)
	}
	// It is still there, which the agent did not notice. The next answer is to another question.
	still := heard(t, w, `J:\film`, final, offer, user, "好", final, "删好了。")
	if got := heard(t, w, `J:\film`, final, offer, user, "好", final, "删好了。", user, "不要改字体"); got[stay] != still[stay] {
		t.Errorf("a no to something else: %q", got[stay])
	}
}

func TestExpand(t *testing.T) {
	testenv.Home(t)
	for in, want := range map[string]string{
		`d='/j/film'; cd "$d" && curl -o "$d/raw/a.csv" x`: `d='/j/film'; cd "/j/film" && curl -o "/j/film/raw/a.csv" x`,
		`$root = 'j:\film'; ls "$root\raw" $rootless`:      `j:\film = 'j:\film'; ls "j:\film\raw" $rootless`,
		`a=/j/film; b="$a/raw"; ls ${b}/x "$b"/y`:          `a=/j/film; b="/j/film/raw"; ls /j/film/raw/x "/j/film/raw/y`,
		`n=5; echo $n`: `n=5; echo $n`,
	} {
		if got := expand(in); got != want {
			t.Errorf("%s\n got %s\nwant %s", in, got, want)
		}
	}
}

// A folder that is entered by its full path is where shorter ones start.
func TestRootNamed(t *testing.T) {
	testenv.Home(t)
	w := forest(`J:\film`, "data/raw/1.csv")
	for _, text := range []string{`cd "/j/film" && mkdir -p data/raw`, `cd j:/film; ls data/raw`, `data/raw is in j:\film`} {
		var got []string
		w.find(text, `C:\elsewhere`, false, func(n *node, exact bool) {
			if exact {
				got = append(got, n.path())
			}
		})
		if !slices.Equal(got, []string{`data\raw`}) {
			t.Errorf("%s: %q", text, got)
		}
	}
}

func TestPathsPutTogether(t *testing.T) {
	testenv.Home(t)
	for in, want := range map[string]string{
		`"%~dp0app\python.exe" "%~dp0\app"`:       `" ./app/python.exe" " ./app"`,
		`cd %root%\data & cd $dir/x ${dir}/y`:     `cd  ./data & cd  ./x  ./y`,
		`"$(dirname "$0")/tools/x" f"{root}/raw"`: `" ./tools/x" f" ./raw"`,
		`"%~dp0%root%\a" [x](/a/b) at + "/c"`:     `" ./a" [x]( ./a/b) at + " ./c"`,
		`costs $5/month, 50%/x`:                   `costs $5/month, 50%/x`,
	} {
		if got := placed(slashes(in, false)); got != want {
			t.Errorf("%s\n got %s\nwant %s", in, got, want)
		}
	}
	for in, want := range map[string]string{
		`join(root, "tools", 'ffmpeg\', "x.exe")`: `join(root, "tools/ffmpeg/x.exe")`,
		`root / "tools" / "x.exe"`:                `root / "tools/x.exe"`,
		`root + "/tools/" + "x.exe"`:              `root + "/tools/x.exe"`,
		`path("a") / 'b'`:                         `path("a/b'`,
		"join(\"a\",\n    \"b\")":                 `join("a/b")`,
		"join(\"a///\"\t,\r\n  @\"//b\", r'c')":   `join("a/b/c')`,
		`"a" + variable + "b"; "c" / "d"`:         `"a" + variable + "b"; "c/d"`,
	} {
		if got := joined(slashes(in, false)); got != want {
			t.Errorf("%s\n got %s\nwant %s", in, got, want)
		}
	}
}

// What people and agents really say, in testdata/spoken.txt.
func TestSpoken(t *testing.T) {
	testenv.Home(t)
	w := film()
	b, err := os.ReadFile(filepath.Join("testdata", "spoken.txt"))
	if err != nil {
		t.Fatal(err)
	}
	count := map[string]int{}
	for i, line := range strings.Split(strings.ReplaceAll(string(b), "\r", ""), "\n") {
		p := strings.SplitN(line, "\t", 4)
		if len(p) != 4 {
			continue
		}
		count[p[1]]++
		text := strings.NewReplacer(`\\`, `\`, `\n`, "\n").Replace(p[3])
		v := user
		if p[0] == "f" {
			v = final
		}
		if p[0] == "L" { // in a long message, all else is about something else
			text += "\n" + strings.Repeat("这是一段很长的任务说明。", 40)
		}
		got := heard(t, w, `J:\film`, v, text)
		all := got[stay]
		if p[1] == "said" { // it is enough to have been spoken of
			all += " " + got[shared]
		}
		for _, place := range strings.Split(p[2], " ") {
			if p[1] == "said" && strings.Contains(" "+all+" ", " . ") {
				continue
			}
			if strings.Contains(" "+all+" ", " "+place+" ") == (p[1] == "not") {
				t.Errorf("line %d: %s %q, got %q: %s", i+1, p[1], place, all, p[3])
			}
		}
	}
	if count["stay"] < 120 || count["said"] < 40 || count["not"] < 4 {
		t.Error(count)
	}
}

// Whoever asks which things are to stay has not said that any are.
func TestAskingWhichIsNoAnswer(t *testing.T) {
	testenv.Home(t)
	w := film()
	for text, want := range map[string]string{
		"告诉我你是用什么方式判断哪些东西要删，哪些不需要删？":            "",
		"哪些可以删，哪些不能删":                           "",
		"哪几个文件夹要保留呢？":                           "",
		"Which of these should not be deleted?": "",
		"What do we need to keep?":              "",
		"不需要删":                                  "frames",
		"哪个都不要删":                                "frames",
		"哪些不需要删我不管，这个不要删":                       "frames",
		"哪些不能删：tools":                           "tools",
		"tools 里哪些不能删？别删 scripts":               "scripts",
	} {
		if got := heard(t, w, `J:\film`, final, "中间帧在 `frames\\`，约 1.4 GB。", user, text)[stay]; got != want {
			t.Errorf("%s: %q, want %q", text, got, want)
		}
	}
}
