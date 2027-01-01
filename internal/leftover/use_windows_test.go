package leftover

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/testenv"
)

const build_, done_ = "npm run build", "改好了。"

// tool is a call of any tool, with its answer.
func (j *job) tool(name string, input map[string]any) {
	j.number++
	id := fmt.Sprint("t", j.number)
	if j.agent == "dsh" {
		j.line(time.Second, dshCall(id, name, input))
		j.line(20*time.Second, dshBack(id, ""))
		return
	}
	if j.agent == "codex" {
		b, _ := json.Marshal(input)
		j.line(time.Second, map[string]any{"type": "response_item", "payload": map[string]any{"type": "function_call", "name": name, "arguments": string(b), "call_id": id}})
		j.line(20*time.Second, map[string]any{"type": "response_item", "payload": map[string]any{"type": "function_call_output", "call_id": id}})
		return
	}
	j.line(time.Second, map[string]any{"type": "assistant", "cwd": j.from, "message": map[string]any{"stop_reason": "tool_use", "content": []any{map[string]any{"type": "tool_use", "name": name, "id": id, "input": input}}}})
	j.line(20*time.Second, map[string]any{"type": "user", "cwd": j.from, "message": map[string]any{"content": []any{map[string]any{"type": "tool_result", "tool_use_id": id, "content": "ok"}}}})
}

// talk is a new conversation on that day, opened in a folder of the project, or
// at a full path.
func (m month) talk(day int, from string, do func(k *job)) {
	if !filepath.IsAbs(from) && !strings.HasPrefix(from, `\\`) {
		from = filepath.Join(m.root, from)
	}
	k := &job{t: m.t, root: m.root, from: from, began: m.at(day), agent: m.agent}
	do(k)
	m.more = append(m.more, k.sessions()...)
}

func (m month) asked(day int, from, ask, run, end string) {
	m.talk(day, from, func(k *job) {
		k.ask(ask)
		if run != "" {
			k.run(run)
		}
		k.end(end)
	})
}

func (m month) judged(day int) (string, int) {
	m.t.Helper()
	got, days := "hidden", 0
	for _, l := range m.find(time.Until(m.at(day).Add(6*time.Hour)), nil, m.more...) {
		if got, days = "listed", l.Days; l.Rested {
			got = "ticked"
		}
	}
	return got, days
}

// What goes through a folder one by one, and does more than to look, uses all of it.
func TestThroughAFolder(t *testing.T) {
	testenv.Home(t)
	for low, want := range map[string]bool{
		`for f in $(find temp -name '*.mp4'); do ffmpeg -i $f x; done`:           true,
		`for f in $(find temp -name '*.mp4'); do ls -la "$f"; done`:              false,
		`ls temp/*/*.mp4 | while read f; do python a.py "$f"; done`:              true,
		`ls temp | while read f; do python a.py "$f"; done`:                      true,
		`ls temp | while read f; do ls "$f"; done`:                               false,
		`ls temp/*/*.mp4; npm run build`:                                         false,
		`ls temp/*/*.mp4`:                                                        false,
		`for f in temp/*/*.mp4; do ffprobe "$f"; done`:                           true,
		`foreach ($f in gci temp) { ffmpeg -i $f.fullname x }`:                   true,
		`gci temp -recurse | foreach-object { ffmpeg -i $_ x }`:                  true,
		`gci temp -recurse | sort-object length`:                                 false,
		`python -c "import os; print(sum(1 for _ in os.walk('temp')))" > n.json`: true,
		`python a.py temp`: false,
	} {
		if got := swept(busily(low), "temp"); got != want {
			t.Errorf("%s: %v", low, got)
		}
	}
}

// Used means not in the list for three days, and as good as used means in the
// list, but not ticked for as long.
func TestWhatIsAUse(t *testing.T) {
	const ask = "给录像都出一份字幕"
	for name, c := range map[string]struct {
		want string // on the day after
		do   func(m month)
	}{
		"from a folder that is gone": {"hidden", func(m month) { m.asked(4, "web", ask, "ffmpeg -i ../temp/takes/02.mp4 -t 5 bg.webm", done_) }},
		"by where the shell is":      {"hidden", func(m month) { m.asked(4, "", ask, `whisper "$PWD/temp/takes/02.mp4"`, done_) }},
		"in the folder itself":       {"hidden", func(m month) { m.asked(4, `temp\takes`, ask, `for f in *.mp4; do whisper "$f"; done`, done_) }},
		"after a look at it":         {"hidden", func(m month) { m.asked(4, "", ask, "ls temp/takes; whisper temp/takes/02.mp4", done_) }},
		"to clear a noise": {"hidden", func(m month) {
			m.asked(4, "", "把第二段里的杂音清掉，给我听听", "ffmpeg -i temp/takes/02.mp4 -af afftdn temp/02_try.wav", done_)
		}},
		"while making room": {"hidden", func(m month) {
			m.asked(4, "", "腾点空间，把片段压小一些", "ffmpeg -i temp/takes/02.mp4 -crf 30 temp/02_small.mp4", done_)
		}},
		"by a script that is gone": {"hidden", func(m month) {
			m.talk(4, "", func(k *job) {
				k.ask(ask)
				k.tool("Write", map[string]any{"file_path": m.path(`temp\label.py`), "content": "for i in range(1, 7):\n    mark('temp/takes/%02d.mp4' % i)\n"})
				k.run("python temp/label.py && rm temp/label.py")
				k.end(done_)
			})
		}},
		"by a tool of another program": {"hidden", func(m month) {
			m.talk(4, "", func(k *job) {
				k.ask(ask)
				k.tool("mcp__video__describe", map[string]any{"path": m.path(`temp\takes\02.mp4`)})
				k.end(done_)
			})
		}},
		"by a tool that is given a list": {"hidden", func(m month) {
			m.talk(4, "", func(k *job) {
				k.ask(ask)
				k.tool("mcp__video__add_to_playlist", map[string]any{"draft": map[string]any{"clips": []any{map[string]any{"path": m.path(`temp\takes\02.mp4`)}}}})
				k.end(done_)
			})
		}},
		"by a list in a file": {"hidden", func(m month) {
			m.asked(4, "", ask, "ls temp/takes/*.mp4 > files.txt && python tools/label.py files.txt", done_)
		}},
		"by the user": {"hidden", func(m month) {
			m.asked(4, "", "<bash-input>start temp/takes/02.mp4</bash-input>", "", done_)
		}},

		"by a pattern":     {"listed", func(m month) { m.asked(4, "", ask, `for f in temp/*/0*.mp4; do whisper "$f"; done`, done_) }},
		"through the rest": {"listed", func(m month) { m.asked(4, "", ask, `find temp -name "*.mp4" -exec whisper {} \;`, done_) }},
		"by a script that goes through its folder": {"listed", func(m month) {
			m.write(`temp\stats.py`, "from pathlib import Path\nfor p in Path(__file__).parent.rglob('*.mp4'):\n    mark(p)\n")
			m.asked(4, "", ask, "python temp/stats.py", done_)
		}},
		"by a script another one starts": {"listed", func(m month) {
			m.write(`temp\cut.py`, "import os\nos.system('ffprobe temp/takes/02.mp4')\n")
			m.write(`temp\all.bat`, "python %~dp0cut.py\n")
			m.asked(4, "", ask, `temp\all.bat`, done_)
		}},
		"from another project": {"listed", func(m month) {
			m.asked(4, m.t.TempDir(), ask, `whisper "`+m.path(`temp\takes\02.mp4`)+`"`, done_)
		}},
		"from the folder above": {"listed", func(m month) {
			m.asked(4, filepath.Dir(m.root), ask, "cd "+filepath.Base(m.root)+" && whisper temp/takes/02.mp4", done_)
		}},
		"spoken of in another project": {"listed", func(m month) {
			m.asked(4, m.t.TempDir(), "片头就用 "+m.path(`temp\takes\03.mp4`)+" 这一段", "", "好的，等音乐定了我就做。")
		}},
		"to be recorded anew": {"listed", func(m month) {
			m.asked(4, "", "录屏第二段鼠标挡住了按钮，得重录", "", "要连第三段一起吗？")
		}},

		"a look at it":       {"ticked", func(m month) { m.asked(4, "", "首页打不开了", "ls -la temp/takes | sort; npm run build", done_) }},
		"a look at the list": {"ticked", func(m month) { m.asked(4, "", "一共几段？", "cat temp/takes/list.txt", done_) }},
		"a search for a word": {"ticked", func(m month) {
			m.asked(4, "", "把动画改快一点", `rg -n "takes" src`, done_)
		}},
		"a list of all there is": {"ticked", func(m month) {
			m.talk(4, "", func(k *job) {
				k.ask("项目里有哪些文件")
				k.tool("Glob", map[string]any{"pattern": "**/*.mp4", "path": m.path("temp/takes")})
				k.run("Get-ChildItem temp -Name | Select-Object -Last 18")
				k.end(done_)
			})
		}},
		"how large it is": {"ticked", func(m month) { m.asked(4, "", "temp/takes 占了多少空间？", "du -sh temp/takes", "120 MB。") }},
		"a look from another project": {"ticked", func(m month) {
			m.asked(4, m.t.TempDir(), "看看那个项目", "python - <<'EOF'\nimport os\nprint(os.path.getsize(r'"+m.path(`temp\takes\02.mp4`)+"'))\nEOF", done_)
		}},
		"the film": {"listed", func(m month) { m.asked(4, "", "成片多大", "ffprobe 成片/演示.mp4", "30 MB。") }},
	} {
		t.Run(name, func(t *testing.T) {
			m := filmed(t, "claudecode")
			m.elsewhere("", 2, 3, 5)
			c.do(m)
			if got, days := m.judged(5); got != c.want || got == "listed" && days != 1 {
				t.Errorf("%s after %d days, want %s", got, days, c.want)
			}
		})
	}
}

// The words of the user count as well, but not those about something else. Some
// day they want more of the film, on the next four they do other work. What
// nobody can tell starts the days anew, and hides nothing.
func TestWordsAboutTheFilm(t *testing.T) {
	const back = "要改成什么样？"
	for name, c := range map[string]struct {
		want string
		days int
		do   func(m month)
	}{
		"I will cut them":         {"hidden", 0, func(m month) { m.said(2, "不错。那几段录屏我回头自己剪一条长的", "", "好的。") }},
		"the same in English":     {"hidden", 0, func(m month) { m.said(2, "Perfect. I'll cut the raw clips myself on the weekend", "", "Sounds good.") }},
		"I need them":             {"hidden", 0, func(m month) { m.said(2, "好，那几段我周末要用", "", "好的。") }},
		"for somebody else":       {"hidden", 0, func(m month) { m.said(2, "好的，周末我把那几段原片发给客户", "", "好的。") }},
		"some is still to be cut": {"hidden", 0, func(m month) { m.said(2, "后三段视频等配音好了接着弄", "", "好的。") }},
		"another one next year":   {"hidden", 0, func(m month) { m.said(2, "挺好，年后再出个英文版", "", "好的。") }},
		"keep them":               {"hidden", 0, func(m month) { m.said(2, "录屏以后培训还会用到", "", "好的。") }},
		"do not lose them":        {"hidden", 0, func(m month) { m.said(2, "年底总结还得用这几条，别弄丢了", "", "好的。") }},
		"a longer one some day": {"hidden", 0, func(m month) {
			m.said(2, "save those recordings somewhere safe, might do a longer one at some point", "", "Will do.")
		}},
		"another one after the release": {"hidden", 0, func(m month) {
			m.said(2, "等新版界面上线了再补录一段", "", "好的，到时候告诉我。")
		}},
		"nobody may touch them": {"hidden", 0, func(m month) { m.asked(2, "", "录屏先别动，产品那边还要挑几段", "", "好的。") }},
		"in English":            {"hidden", 0, func(m month) { m.asked(2, "", "Don't touch the recordings yet", "", "Sure.") }},
		"another one after the launch": {"hidden", 0, func(m month) {
			m.said(2, "we should record another one once the new UI is out", "", "Sure, tell me when.")
		}},
		"the other way round": {"hidden", 0, func(m month) { m.said(2, "Once the new UI ships we'll record one more part", "", "Sure.") }},
		"the same in other words": {"hidden", 0, func(m month) {
			m.asked(2, "", "Hang on to the screen captures, marketing may want to reuse them", "", "Got it.")
		}},
		"for a show in March": {"hidden", 0, func(m month) {
			m.said(2, "my boss wants a 30s version for the trade show in march", "", "Which part should it show?")
		}},
		"somebody has yet to decide": {"hidden", 0, func(m month) {
			m.said(2, "先这样吧，老板嫌前面那块太长，等他定了再弄", "", "好的。")
		}},

		"the ending":         {"listed", 4, func(m month) { m.said(2, "刚才那个结尾能不能慢一点", "", back) }},
		"the music":          {"listed", 4, func(m month) { m.said(2, "配乐换一个，这个不好听", "python tools/find_music.py", back) }},
		"no praise":          {"listed", 4, func(m month) { m.said(2, "可以短些吗", "", back) }},
		"too much of it":     {"listed", 4, func(m month) { m.said(2, "太赶了", "", back) }},
		"clean up the voice": {"listed", 4, func(m month) { m.said(2, "Clean up the audio a bit please", "", "How much?") }},
		"yes to another one": {"listed", 4, func(m month) {
			m.said(2, "首页改好了吗", build_, "改好了。要不要我再剪一个 15 秒的竖版？")
			m.next(time.Hour, "好啊", "", "好的，稍等。")
		}},
		"the title of the film": {"listed", 4, func(m month) { m.asked(2, "", "演示视频的二维码要换成新的", "", back) }},

		"no word for it":       {"listed", 4, func(m month) { m.said(2, "光标晃来晃去的，看着晕", "", "知道了。") }},
		"how to change it":     {"listed", 4, func(m month) { m.said(2, "怎么把价格那页去掉，已经涨价了", "", "可以的。") }},
		"it only looked":       {"listed", 4, func(m month) { m.said(2, "前面那块能不能短点", "ls 成片", "可以，裁掉两秒就行。") }},
		"the agent has to ask": {"listed", 4, func(m month) { m.said(2, "the beginning is boring", "ls", "What would you like instead?") }},

		"a question": {"ticked", 5, func(m month) {
			m.said(2, "what does the select do without a default", "", "It blocks. With a default it goes on at once.")
		}},
		"asked to explain": {"ticked", 5, func(m month) {
			m.said(2, "can you explain what the retry helper does?", "cat src/retry.ts", "It tries three times.")
		}},
		"with an offer": {"ticked", 5, func(m month) {
			m.said(2, "标题怎么写？", "", "可以叫“三分钟上手”。要不要我改上去？")
		}},
		"wait for the tests":     {"ticked", 5, func(m month) { m.said(2, "等测试跑完了再提交", "npm test", done_) }},
		"the third item":         {"ticked", 5, func(m month) { m.said(2, "日志里剪贴板那条删掉", "npm test", done_) }},
		"questions for hiring":   {"ticked", 5, func(m month) { m.said(2, "Write ten interview questions, we're hiring", "npm test", "Done.") }},
		"temp is not for git":    {"ticked", 5, func(m month) { m.said(2, "put temp into .gitignore", "git status --short", "Done.") }},
		"git passes it over":     {"ticked", 5, func(m month) { m.said(2, "git status is full of junk", "npm test", "Added `temp/` to .gitignore.") }},
		"where passing files go": {"ticked", 5, func(m month) { m.said(2, "以后临时文件都放到 temp 里，别放根目录", "npm test", done_) }},
		"the same to another":    {"ticked", 5, func(m month) { m.asked(2, "", "put temp files into temp, not the root", "npm test", done_) }},
		"what the user put there": {"hidden", 0, func(m month) {
			m.asked(2, "", "我把几个文件放到 temp 里了，看看", "ls temp", "看到了。")
		}},
		"what is in the project": {"ticked", 5, func(m month) {
			m.asked(2, "", "介绍一下目录结构", `cmd /c "dir /s /b temp\takes"`, "- `src`：代码\n- `temp/takes`：六段视频\n- `成片`：做好的")
		}},
		"what takes up room": {"ticked", 5, func(m month) {
			m.asked(2, "", "这个项目怎么占了这么大地方？", "du -sh temp/takes", "- `node_modules` 1.1 GB\n- `temp/takes` 120 MB")
		}},
		"a database is reset":   {"ticked", 5, func(m month) { m.asked(2, "", "演示环境的数据库重置一下", "npm run db:reset", done_) }},
		"thanks":                {"ticked", 5, func(m month) { m.said(2, "可以了，谢谢", "", "不客气。") }},
		"a piece of code":       {"ticked", 5, func(m month) { m.said(2, "这段样式单独放一个文件", build_, done_) }},
		"a login, 登录的 as in 录的": {"ticked", 5, func(m month) { m.asked(2, "", "把登录的按钮和之前一样改成蓝色", build_, done_) }},
		"take a look":           {"ticked", 5, func(m month) { m.asked(2, "", "Take a look at that error in the login page", build_, done_) }},
		"room on the disk": {"ticked", 5, func(m month) {
			m.said(2, "temp 文件夹太大了，清理一下", "du -sh temp", "先列给你看看。")
		}},
		"other work, done with an edit": {"ticked", 5, func(m month) {
			m.began = m.at(2)
			m.ask("把首页的按钮改成蓝色")
			m.tool("Edit", map[string]any{"file_path": m.path("index.html"), "old_string": "red", "new_string": "blue"})
			m.end(done_)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			m := filmed(t, "claudecode")
			c.do(m)
			m.elsewhere("", 3, 4, 5, 6)
			if got, days := m.judged(6); got != c.want || days != c.days {
				t.Errorf("%s after %d days, want %s after %d", got, days, c.want, c.days)
			}
			// Two days after a wish it is not forgotten yet.
			if got, _ := m.judged(4); (got == "ticked") != (c.days == 5) {
				t.Errorf("on the fourth day: %s", got)
			}
		})
	}
}

// What happens only once cannot be recorded again. A film may as well be for it.
// Who wants every take as well has it as soon as the film.
func TestRecordedOnlyOnce(t *testing.T) {
	for ask, want := range map[string]string{
		"明天下午我线上答辩，帮我把屏幕录下来，剪个精华":                                                      "hidden",
		"晚上的比赛录下来剪个集锦":                                                                 "hidden",
		"今晚八点的线上宣讲录下来，剪个三分钟的给没来的人看":                                                    "hidden",
		"今天下午三点的分享录下来，剪短一点":                                                            "hidden",
		"Record tonight's keynote and cut a recap":                                     "hidden",
		"六个功能点各录一条，再合成一条总的，单条的我也要发":                                                    "hidden",
		"把十二月做的三个功能慢一点的那版录一下，剪成一条":                                                     "ticked",
		"把今天做完的三个功能录下来，剪成一条":                                                           "ticked",
		"Record my thesis defense this afternoon and cut a recap":                      "hidden",
		"把发布会要演示的三个功能录下来剪成一条":                                                          "ticked",
		"把三个功能录下来剪成一条，客户开会要放":                                                          "ticked",
		"Film the new cart for the sales meeting this afternoon. Record it and cut it": "ticked",
		"仓库明早就搬走，今晚帮我盯着三个监控录，剪个一分钟的":                                                   "hidden",
	} {
		t.Run(ask, func(t *testing.T) { // each frees what it takes on the disk
			m := filmed(t, "claudecode")
			m.lines, m.began = nil, m.first
			m.ask(ask)
			usual(m.job, handedOver)
			m.spoke(2, 3, 4)
			if got, _ := m.judged(4); got != want {
				t.Error(got)
			}
		})
	}
}

// Another cut, or the same film made anew, is a use of what it came from.
func TestTheFilmMadeAnew(t *testing.T) {
	for name, do := range map[string]func(m month){
		"under another name": func(m month) {
			m.said(3, "这个视频再快一点", "ffmpeg -i 成片/演示.mp4 -filter:v setpts=0.8*PTS 成片/演示2.mp4", "在 `成片/演示2.mp4`。")
			m.made(thing{`成片\演示2.mp4`, 20, 9})
		},
		"in its place": func(m month) {
			if err := os.Remove(m.path(`成片\演示.mp4`)); err != nil {
				t.Fatal(err)
			}
			m.said(3, "这个视频再快一点", "ffmpeg -i list.txt temp/new.mp4; mv -f temp/new.mp4 成片/演示.mp4", "在 `成片/演示.mp4`。")
			m.made(thing{`成片\演示.mp4`, 30, 9})
		},
	} {
		t.Run(name, func(t *testing.T) {
			m := filmed(t, "claudecode")
			do(m)
			m.elsewhere("", 4, 5, 6)
			if got, days := m.judged(5); got != "listed" || days != 2 {
				t.Errorf("two days after: %s, %d", got, days)
			}
			if got, days := m.judged(6); got != "ticked" || days != 3 {
				t.Errorf("three days after: %s, %d", got, days)
			}
		})
	}
}

// Agents and programs write to an agent as well. A day counts when the user did.
func TestWhoWasThere(t *testing.T) {
	message := func(text string, more map[string]any) func(k *job) {
		return func(k *job) {
			line := map[string]any{"type": "user", "cwd": k.from, "message": map[string]any{"content": text}}
			for key, v := range more {
				line[key] = v
			}
			k.line(0, line)
		}
	}
	meta := func(source any) func(k *job) {
		return func(k *job) {
			k.line(0, map[string]any{"type": "session_meta", "payload": map[string]any{"cwd": k.from, "source": source}})
			k.ask("Run the build and report.")
		}
	}
	for name, c := range map[string]struct {
		agent string
		days  int
		say   func(k *job)
	}{
		"a schedule":           {"claudecode", 0, message("<scheduled-task name=\"daily\">\nRun the build.\n</scheduled-task>", nil)},
		"a team mate":          {"claudecode", 0, message("<teammate-message teammate_id=\"lead\">\nRun the build.\n</teammate-message>", nil)},
		"another conversation": {"claudecode", 0, message("Run the build.", map[string]any{"origin": map[string]any{"kind": "peer"}})},
		"a program":            {"claudecode", 0, message("Run the build.", map[string]any{"entrypoint": "sdk-cli"})},
		"for a helper":         {"claudecode", 0, message("Run the build.", map[string]any{"isSidechain": true})},
		"in the queue": {"claudecode", 0, func(k *job) {
			k.line(0, map[string]any{"type": "queue-operation", "operation": "enqueue", "content": "看看构建"})
		}},
		"a line cut off": {"claudecode", 0, func(k *job) {
			k.lines = append(k.lines, `{"type":"assistant","message":{"content":[{"type":"text","text":"half a li`)
		}},
		"to make it shorter": {"claudecode", 0, message("<command-name>/compact</command-name>\n<command-args></command-args>", nil)},
		"by hand":            {"claudecode", 3, message("跑一下构建", map[string]any{"origin": map[string]any{"kind": "human"}})},
		"a command by hand":  {"claudecode", 3, message("<command-message>ship</command-message>\n<command-name>/ship</command-name>", nil)},
		"only a picture": {"claudecode", 3, func(k *job) {
			k.line(0, map[string]any{"type": "user", "cwd": k.from, "message": map[string]any{"content": []any{map[string]any{"type": "image"}}}})
		}},
		"a helper of codex": {"codex", 0, meta(map[string]any{"subagent": map[string]any{"thread_spawn": map[string]any{"depth": 1}}})},
		"codex in a script": {"codex", 0, meta("exec")},
		"standing orders": {"codex", 0, func(k *job) {
			k.ask("# AGENTS.md instructions for J:\\film\n\n<INSTRUCTIONS>\n临时文件放到 temp/ 里。\n</INSTRUCTIONS>")
		}},
		"a command to the shell": {"claudecode", 3, message("<bash-input>git pull --rebase</bash-input>", nil)},
		"codex by hand":          {"codex", 3, meta("vscode")},
	} {
		t.Run(name, func(t *testing.T) {
			m := filmed(t, c.agent)
			for d := 2; d <= 4; d++ {
				m.talk(d, "", func(k *job) {
					c.say(k)
					k.run(build_)
					k.end(done_)
				})
			}
			if got, days := m.judged(4); got == "hidden" || days != c.days {
				t.Errorf("%s after %d days, want %d", got, days, c.days)
			}
		})
	}
}

// One and the same folder has many names.
func TestWhereAConversationWasOpened(t *testing.T) {
	for name, c := range map[string]struct {
		days int
		from func(root string) string
	}{
		"in capitals":               {3, func(root string) string { return strings.ToUpper(filepath.ToSlash(root)) }},
		"by a long name":            {3, func(root string) string { return `\\?\` + root }},
		"with a slash at the end":   {3, func(root string) string { return root + `\` }},
		"in the temporary folder":   {3, func(root string) string { return root + `\temp` }},
		"in a worktree":             {3, func(root string) string { return root + `\.claude\worktrees\blue` }},
		"in another part":           {0, func(root string) string { return root + `\web` }},
		"in one whose name goes on": {0, func(root string) string { return root + "2" }},
		"above it":                  {0, func(root string) string { return filepath.Dir(root) }},
	} {
		t.Run(name, func(t *testing.T) {
			m := filmed(t, "claudecode")
			for d := 2; d <= 4; d++ {
				m.asked(d, c.from(m.root), "把首页的按钮改成蓝色", build_, done_)
			}
			if got, days := m.judged(4); got == "hidden" || days != c.days {
				t.Errorf("%s after %d days, want %d", got, days, c.days)
			}
		})
	}
}

// A key or a database among the takes may be the only one.
func TestTakesWithAKey(t *testing.T) {
	for _, name := range []string{".env", "voice.db", "server.pem"} {
		m := filmed(t, "claudecode")
		m.made(thing{`temp\takes\` + name, 0.01, 5})
		m.spoke(2, 3, 4)
		if got, _ := m.judged(4); got != "hidden" {
			t.Errorf("%s: %s", name, got)
		}
	}
}

// A rename alone does not identify the members at the new path.
func TestTakesWithANewName(t *testing.T) {
	m := filmed(t, "claudecode")
	m.spoke(2, 3)
	if err := errors.Join(os.Rename(m.path(`temp\takes`), m.path(`temp\clips01`))); err != nil {
		t.Fatal(err)
	}
	m.asked(4, "", "把临时文件夹里的名字理一理", "mv temp/takes temp/clips01", done_)
	m.elsewhere("", 5, 6)
	if got, _ := m.judged(6); got != "hidden" {
		t.Errorf("two days after: %s", got)
	}
	m.elsewhere("", 7)
	if got, days := m.judged(7); got != "hidden" {
		t.Errorf("three days after: %s, %d", got, days)
	}
}

func TestGlance(t *testing.T) {
	testenv.Home(t)
	for low, want := range map[string]bool{
		`ls -la temp/takes | sort`:                                  true,
		`$n = (get-childitem temp -recurse | measure-object).count`: true,
		`cd temp; du -sh *`:                                         true,
		`grep -rn "takes" src | head`:                               true,
		`find temp -name "*.mp4"`:                                   true,
		`find temp -name "*.mp4" -exec whisper {} \;`:               false,
		`sed -n '1,9p' src/mini-ui.js`:                              true,
		`sed -i 's/3000/3100/' src/api.js`:                          false,
		`sed -e 's/3000/3100/' --in-place src/api.js`:               false,
		`find temp -name "*.mp4" -delete`:                           false,
		`find temp -name "*.mp4" -exec cp -t old {} +`:              false,
		`get-childitem temp | foreach-object { $_.length }`:         true,
		`ls temp/takes; whisper temp/takes/02.mp4`:                  false,
		`temp/takes/play.exe`:                                       false,
		`cmd //c "dir /s /b temp\takes"`:                            true,
		`cmd.exe /d /s /c dir temp\takes`:                           true,
		`c:\windows\system32\powershell.exe -noprofile -executionpolicy bypass -command get-childitem temp\takes | sort-object length`: true,
		`bash -lc "ls temp && ffprobe temp/takes/01.mp4"`:                                           false,
		`powershell -command ffprobe temp\takes\01.mp4`:                                             false,
		`powershell -file temp\cut.ps1`:                                                             false,
		`get-childitem temp\takes | select-object name, @{n='mb';e={[math]::round($_.length/1mb)}}`: true,
		`$p = "ffprobe"; & $p temp/takes/01.mp4`:                                                    false,
		`python temp/cut.py`:                                                                        false,
	} {
		if got := glance(unwrap(low)); got != want {
			t.Errorf("%s: %v", low, got)
		}
	}
}
