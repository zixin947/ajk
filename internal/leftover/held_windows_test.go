package leftover

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/testenv"
)

// seen says of each folder of takes that is listed on a day whether it is ticked,
// and why not.
func (m month) seen(day int) map[string]string {
	m.t.Helper()
	out := map[string]string{}
	for _, l := range m.find(time.Until(m.at(day).Add(6*time.Hour)), nil, m.more...) {
		name, _ := filepath.Rel(m.root, l.Path)
		out[filepath.ToSlash(name)] = "listed"
		if l.Rested {
			out[filepath.ToSlash(name)] = "ticked"
		}
		for _, why := range []string{"undone", "spoken", "offered", "unclear", "long", "asked"} {
			if slices.Contains(l.Signs, why) {
				out[filepath.ToSlash(name)] = why
			}
		}
	}
	return out
}

// second is another film, of takes in a folder of their own.
func (m month) second(day int, dir, film string) {
	m.began = m.at(day)
	m.ask("再给老师录一条，两段拼起来")
	m.run(m.takesIn(dir, 2, 3) + "ffmpeg -f concat -i list.txt " + film)
	m.made(thing{strings.ReplaceAll(film, "/", `\`), 30, 9})
	m.end("做好了，在 `" + film + "`。")
}

// What the agent answered tells what the user meant, where their own words do
// not. Four days of other work follow, and then a month.
func TestTheAnswerTells(t *testing.T) {
	for name, c := range map[string]struct {
		soon, late string
		do         func(m month)
	}{
		"a complaint without a word for films": {"asked", "ticked", func(m month) {
			m.said(2, "那边回话了：前面十几秒都不知道在讲啥，差点给关了", "", "确实没有重点，直接从结果开场会好些。你点头我就重剪。")
		}},
		"the same, and it was about something else": {"ticked", "ticked", func(m month) {
			m.said(2, "那边回话了：打开十几秒都不知道在干啥，差点给关了", "", "首页一次读了所有订单，所以慢。")
		}},
		"to another agent, with wrong letters": {"asked", "ticked", func(m month) {
			m.asked(2, "", "你做的那个流成的是品，开头那断在加快一点", "", "是整段提速，还是只剪掉前面九秒？")
		}},
		"whether it can be mailed": {"listed", "ticked", func(m month) {
			m.asked(4, "", "上回弄起那个好大一坨哦，邮箱甩得出去不", "ls -lh 成片", "`成片/演示.mp4` 是 41 MB，邮箱一般只收 25 MB。")
		}},
		"whether the folder can": {"ticked", "ticked", func(m month) {
			m.asked(4, "", "上回弄起那个好大一坨哦，邮箱甩得出去不", "ls -lh 成片", "`成片` 是 41 MB，邮箱一般只收 25 MB。")
		}},
		"the same in another project": {"ticked", "ticked", func(m month) {
			m.asked(2, m.t.TempDir(), "你做的那个流成的是品，开头那断在加快一点", "", "是整段提速，还是只剪掉前面九秒？")
		}},
		"done with all but the film": {"asked", "ticked", func(m month) {
			m.asked(2, "", "两件事：找零算错了，改一下；上回那个介绍片最后的码闪一下就没了", "npm test", "找零改好了。第 2 条还没动。")
		}},
		"to be kept, in no words for that": {"spoken", "spoken", func(m month) {
			m.asked(2, "", "日期变成数字了，改下。还有录屏那两条长的不着急收拾", "npm test", "日期好了。录屏我不动。")
		}},
		"the same in English": {"spoken", "spoken", func(m month) {
			m.asked(2, "", "Don't be too tidy with those captures. And rename the label", "npm test", "Renamed. I'll leave the captures alone.")
		}},
		"an agent says it after it made the film": {"ticked", "ticked", func(m month) {
			m.said(1, "录屏剪得再紧一点", "ffmpeg -i temp/takes/01.mp4 成片/演示.mp4", "剪好了，还是 `成片/演示.mp4`。录屏都留着。")
			m.made(thing{`成片\演示.mp4`, 30, 9})
		}},
		"to be kept, in two halves": {"spoken", "spoken", func(m month) {
			m.asked(2, "", "代码推上去。录像太大就别传了，但是本地的得给我留好", "git push", "推上去了，录像没有传。")
		}},
		"something else is to be kept": {"ticked", "ticked", func(m month) {
			m.asked(2, "", "代码推上去。旧接口先留好，还有两家店没换", "git push", "推上去了。")
		}},
		"takes are the name of something else": {"ticked", "ticked", func(m month) {
			m.asked(2, "", "录像功能加个暂停按钮", "npm test", "暂停按钮加好了。")
		}},
		"they were spoken of": {"spoken", "spoken", func(m month) {
			m.asked(2, "", "上次那些录屏审计要看", "npm test", "知道了。")
		}},
		"they were copied by another project": {"listed", "ticked", func(m month) {
			m.asked(4, m.t.TempDir(), "首屏加个循环背景", `cp "`+filepath.ToSlash(m.path(`temp\takes\02.mp4`))+`" pics/`, "换上了。")
		}},
		"new ones were": {"ticked", "ticked", func(m month) {
			m.asked(2, "", "手机上录屏会自动停", "npm test", "修好了。")
		}},
	} {
		t.Run(name, func(t *testing.T) {
			m := filmed(t, "claudecode")
			c.do(m)
			m.elsewhere("", 3, 4, 5, 6)
			if got := m.seen(6)["temp"]; got != c.soon {
				t.Errorf("after four days: %q, want %q", got, c.soon)
			}
			if got := m.seen(30)["temp"]; got != c.late {
				t.Errorf("after a month: %q, want %q", got, c.late)
			}
		})
	}
}

// The takes of several films lie in one folder. Each goes by its own days, and one
// that is not due holds back no other.
func TestSeveralFilmsInOneFolder(t *testing.T) {
	for _, c := range []struct {
		name string
		look int
		want map[string]string
		do   func(m month)
	}{
		{"one is new", 9, map[string]string{"temp/takes": "ticked", "temp/second": "listed"}, func(m month) {
			m.second(8, `temp\second`, "成片/老师.mp4")
		}},
		{"one was made just now", 8, map[string]string{"temp/takes": "ticked"}, func(m month) {
			m.second(8, `temp\second`, "成片/老师.mp4")
		}},
		{"both are done", 20, map[string]string{"temp": "ticked"}, func(m month) {
			m.second(8, `temp\second`, "成片/老师.mp4")
		}},
		{"one is due, next to a folder of something else", 20, map[string]string{"temp/takes": "ticked"}, func(m month) {
			m.began = m.first
			m.made(thing{`temp\logs\a.log`, 2, 9})
		}},
		{"neither is due", 3, map[string]string{"temp": "listed"}, func(m month) {
			m.second(2, `temp\second`, "成片/老师.mp4")
		}},
		{"one was never cut", 20, map[string]string{"temp/takes": "ticked", "temp/second": "undone", "temp/third": "ticked"}, func(m month) {
			m.began = m.at(2)
			m.ask("再录两段，先不剪")
			m.run(m.takesIn(`temp\second`, 2, 3))
			m.end("录好了。")
			m.second(3, `temp\third`, "成片/老师.mp4")
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := filmed(t, "codex")
			c.do(m)
			if got := m.seen(c.look); fmt.Sprint(got) != fmt.Sprint(c.want) {
				t.Errorf("%v, want %v", got, c.want)
			}
		})
	}
}

// Two folders are recorded in one turn, and only one is cut then. The other one waits.
func TestOneOfTwoIsCut(t *testing.T) {
	const cut = "ffmpeg -i temp/rec/报工/01.mp4 -i temp/rec/报工/02.mp4 成片/报工.mp4"
	for name, c := range map[string]struct {
		run  []string
		want map[string]string
	}{
		"by its name":                {[]string{cut}, map[string]string{"temp/rec/报工": "ticked", "temp/rec/验布": "undone"}},
		"it looked at the other one": {[]string{"ls temp/rec/验布", cut}, map[string]string{"temp/rec/报工": "ticked", "temp/rec/验布": "undone"}},
		"it copied the other one":    {[]string{"cp -r temp/rec/验布 docs/", cut}, map[string]string{"temp": "ticked"}},
		"it copied it a day later":   {[]string{cut, "+cp temp/rec/验布/01.mp4 docs/"}, map[string]string{"temp/rec/报工": "ticked", "temp/rec/验布": "undone"}},
		"another one copied it then": {[]string{cut, "&cp temp/rec/验布/01.mp4 docs/"}, map[string]string{"temp/rec/报工": "ticked", "temp/rec/验布": "undone"}},
		"it was cut again by name":   {[]string{"ffmpeg -f concat -i list.txt 成片/报工.mp4", "+" + cut}, map[string]string{"temp": "ticked"}},
		"a script goes through them": {[]string{"python temp/join.py temp/rec/报工 成片/报工.mp4"}, map[string]string{"temp/rec": "ticked"}},
		"with the other one":         {[]string{"ffmpeg -i temp/rec/报工/01.mp4 -i temp/rec/验布/01.mp4 成片/报工.mp4"}, map[string]string{"temp": "ticked"}},
		"by no name":                 {[]string{"ffmpeg -f concat -i list.txt 成片/报工.mp4"}, map[string]string{"temp": "ticked"}},
	} {
		t.Run(name, func(t *testing.T) {
			m := month{newJob(t, "claudecode"), filmed(t, "claudecode").first}
			m.began, m.lines = m.at(1), nil
			m.ask("报工那条录好剪出来，验布也录上")
			next := ""
			if strings.HasPrefix(c.run[0], "python") {
				m.wrote(`temp\join.py`, "import moviepy\nfor d in ['rec/报工', 'rec/验布']: moviepy.join(d)\n")
			}
			for _, dir := range []string{`temp\rec\报工`, `temp\rec\验布`} {
				m.run(m.takesIn(dir, 2, 3))
				m.began = m.began.Add(2 * time.Minute)
			}
			for _, run := range c.run {
				if later, ok := strings.CutPrefix(run, "+"); ok { // the next day
					next = later
					continue
				}
				if beside, ok := strings.CutPrefix(run, "&"); ok { // in another conversation, at the same time
					m.talk(1, "", func(k *job) {
						k.began = m.began
						k.ask("验布那段给我一份")
						k.run(beside)
						k.end("拷好了。")
					})
					continue
				}
				m.run(run)
				m.began = m.began.Add(2 * time.Minute)
			}
			m.made(thing{`成片\报工.mp4`, 30, -110})
			m.end("报工剪好了，在 `成片/报工.mp4`。")
			if next != "" {
				m.said(2, "接着弄", next, "好了。")
			}
			m.elsewhere("", 3, 4, 5)
			if got := m.seen(12); fmt.Sprint(got) != fmt.Sprint(c.want) {
				t.Errorf("%v, want %v", got, c.want)
			}
		})
	}
}

// Another film in the same conversation is no word about the first.
func TestAnotherFilmInTheSameConversation(t *testing.T) {
	m := filmed(t, "claudecode")
	m.second(6, `temp\second`, "成片/老师.mp4")
	if got := m.seen(8); got["temp/takes"] != "ticked" {
		t.Errorf("%v", got)
	}
}

// A command that went to a folder means the file there, and no other one that is
// called the same.
func TestTheSameNameInAnotherFolder(t *testing.T) {
	for name, c := range map[string]struct{ run, want string }{
		"in the folder it went to":     {"cd 素材 && ffmpeg -i 02.mp4 -c:v libx264 02_small.mp4", "ticked"},
		"with a slash":                 {"cd ./素材/ && ffmpeg -i 02.mp4 -c:v libx264 02_small.mp4", "ticked"},
		"in that of the takes":         {"cd temp/takes && ffmpeg -i 02.mp4 -c:v libx264 02_small.mp4", ""},
		"in one that does not have it": {"cd src && ffmpeg -i 02.mp4 -c:v libx264 02_small.mp4", "listed"},
		"in one of two":                {"cd 素材 && ls && cd ../temp/takes && ffmpeg -i 02.mp4 -c:v libx264 02_small.mp4", ""},
	} {
		t.Run(name, func(t *testing.T) {
			m := filmed(t, "claudecode")
			m.put(`素材\02.mp4`, 5)
			m.write(`src\a.go`, "package a")
			m.spoke(2, 3, 4)
			m.asked(5, "", "这个文件网页放不出来，转一下", c.run, done_)
			if got := m.seen(5)["temp"]; got != c.want {
				t.Errorf("%q, want %q", got, c.want)
			}
		})
	}
}

// The same, to the agent that made the film: a use of them would be a wish.
func TestTheSameNameToTheSameAgent(t *testing.T) {
	for run, want := range map[string]string{
		"cd 素材 && ffmpeg -i 02.mp4 -c:v libx264 02_small.mp4":         "ticked",
		"cd temp/takes && ffmpeg -i 02.mp4 -c:v libx264 02_small.mp4": "",
	} {
		t.Run(run, func(t *testing.T) { // each frees what it takes on the disk
			m := filmed(t, "claudecode")
			m.put(`素材\02.mp4`, 5)
			m.spoke(2, 3, 4)
			m.said(5, "这个文件网页放不出来，转一下", run, done_)
			if got := m.seen(5)["temp"]; got != want {
				t.Errorf("%q, want %q", got, want)
			}
		})
	}
}

// To hand in work is to do something, though it reads and writes no file here.
func TestCommittedWork(t *testing.T) {
	m := filmed(t, "codex")
	m.said(2, "把今天改的都提交上去", "git add -A && git commit -m x && git push", "推上去了。")
	m.spoke(3, 4)
	if got := m.seen(4)["temp"]; got != "ticked" {
		t.Errorf("%q", got)
	}
}

// A script that records some pages takes seconds for each. What takes much longer
// was watched, and is not ticked by itself.
func TestALongRecording(t *testing.T) {
	for _, c := range []struct {
		name  string
		takes int
		want  string
	}{
		{"two of them in 21 minutes", 2, "long"},
		{"three of them", 3, "ticked"},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := month{newJob(t, "claudecode"), filmed(t, "claudecode").first}
			m.began, m.lines = m.first, nil
			m.ask("把监控窗口录下来，剪成两分钟")
			said := func(after time.Duration, who string, content map[string]any) {
				m.line(after, map[string]any{"type": who, "cwd": m.from, "message": map[string]any{"content": []any{content}}})
			}
			said(time.Second, "assistant", map[string]any{"type": "tool_use", "name": "Bash", "id": "long", "input": map[string]any{"command": "ffmpeg -f gdigrab -i desktop -f segment temp/takes/%d.mp4"}})
			for i := range c.takes {
				m.made(thing{fmt.Sprintf(`temp\takes\%d.mp4`, i), 20, 60 + 300*i})
			}
			said(21*time.Minute, "user", map[string]any{"type": "tool_result", "tool_use_id": "long"})
			m.began = m.began.Add(22 * time.Minute)
			m.run("ffmpeg -i temp/takes/0.mp4 -i temp/takes/1.mp4 成片/演示.mp4")
			m.made(thing{`成片\演示.mp4`, 30, 9})
			m.end(handedOver)
			if got := m.seen(20)["temp"]; got != c.want {
				t.Errorf("%q, want %q", got, c.want)
			}
		})
	}
}

// Each thing an answer may tell, and what keeps it from telling that.
func TestWhatAnAnswerTells(t *testing.T) {
	testenv.Home(t)
	long := strings.Repeat("这一段只说首页的按钮应该放在哪里。", 40)
	for _, c := range []struct {
		name, answer string
		w            remark
		want         string
	}{
		{"two words of the craft", "把字幕调大，画面放慢。", remark{}, "echo"},
		{"one of them", "把字幕调大。", remark{}, ""},
		{"one, and the user spoke of films", "把字幕调大。", remark{speaks: true}, "echo"},
		{"one, and of music", "把字幕调大。", remark{sounds: true}, "echo sounds"},
		{"one, and of the picture", "把字幕调大。", remark{text: "画面太小"}, "echo"},
		{"one, and of that", "把字幕调大。", remark{text: "上次那个"}, "echo"},
		{"only the name of a file", "在 `成片/画面.mp4`。", remark{speaks: true}, ""},
		{"two in a long answer", "把字幕调大，画面放慢。" + long, remark{}, ""},

		{"a question", "要多快？", remark{}, "back"},
		{"an offer, after a question", "叫“三分钟”。要不要我改上去？", remark{learns: true}, ""},
		{"a question, after a question", "你说的是哪一页？", remark{learns: true}, "back"},
		{"an offer", "好的。要不要我改上去？", remark{}, "back"},
		{"it waits for a word about the film", "你点头我就把字幕和画面都改了。", remark{looked: true}, "back echo"},
		{"about the film the user spoke of", "你点头我就改。", remark{speaks: true, looked: true}, "back"},
		{"about the music", "你点头我就改。", remark{sounds: true, looked: true, text: "配乐"}, "back sounds"},
		{"about what is to change", "记下了。", remark{alters: true}, "back"},
		{"the same, and it did something", "记下了。", remark{alters: true, looked: true}, ""},
		{"about anything", "记下了。", remark{}, ""},

		{"it is put off", "字幕和画面年后再改。", remark{}, "back echo later"},
		{"something is", "年后再改。", remark{}, ""},
		{"it was put off", "行。", remark{later: true}, "later"},
		{"until the user says so", "等你看完，字幕和画面都改。", remark{}, "back echo"},
		{"in a long answer", "字幕、画面、镜头、片头、配音、时长年后再改。" + long[:len(long)/2], remark{}, "back echo"},

		{"other work is done", "改好了。", remark{}, "did"},
		{"on films", "改好了。", remark{speaks: true}, ""},
		{"on the music", "改好了。", remark{sounds: true, text: "配乐"}, "sounds"},
		{"going by the answer", "字幕和画面改好了。", remark{}, "echo"},
		{"and it has a question", "改好了，还要别的吗？", remark{}, "back"},

		{"the takes are there", "录屏都还在。", remark{text: "都在吗"}, "kept"},
		{"in a message nobody could take in", "录屏都还在。", remark{}, ""},
		{"after other work", "改好了。录屏都还在。", remark{text: "改一下", looked: true}, "did"},
		{"after other work, and the user asked", "录屏都还在。", remark{text: "素材呢", looked: true}, "echo kept"},
		{"after other work, and those from before are to stay", "录屏都还在。", remark{text: "上次的别扔", keeps: true, looked: true}, "echo kept"},
		{"after other work, and something is to stay", "录屏都还在。", remark{text: "接口别扔", keeps: true, looked: true}, ""},
		{"in a long answer about something else", "录屏都还在。" + long, remark{text: "都在吗"}, ""},
		{"in a long answer, and the user spoke of them", "录屏都还在。" + long, remark{text: "素材都在", raw: true}, "kept"},

		{"praise", "不客气。", remark{pleased: true}, "pleased"},
		{"what sounded like it", "把字幕调大，画面放慢？", remark{pleased: true}, "back echo"},
		{"praise, and an offer", "要不要我把字幕调大，画面放慢？", remark{pleased: true}, "back echo pleased"},
		{"praise, and what is in the film", "字幕和画面都没动。", remark{pleased: true}, "echo pleased"},
		{"praise, and a question", "还有别的吗？", remark{pleased: true}, "back pleased"},

		{"praise with news, and it would do it again", "每段多停 2 秒会好些，需要的话我重拼一版。", remark{pleased: true, text: "发了，有几个人说看着眼睛累"}, "back echo"},
		{"short praise, and the same", "每段多停 2 秒会好些，需要的话我重拼一版。", remark{pleased: true, text: "发了，很好"}, "back echo pleased"},
		{"praise with news, and it only answers", "每段停 3 秒，字幕也大。", remark{pleased: true, text: "发了，有几个人说看着眼睛累"}, "echo pleased"},
		{"praise with news, and it waits for something else", "需要的话我改首页。", remark{pleased: true, text: "发了，有几个人说看着眼睛累"}, "pleased"},

		{"how long it is", "字幕从 1:02 开始。", remark{}, "echo"},
		{"the time of day", "接口从 7:10 到 7:25 很慢。", remark{}, ""},

		{"a page has a sound as well", "提示音换了。", remark{sounds: true, text: "声音太小", looked: true}, ""},
		{"if nothing was done", "提示音可以换。", remark{sounds: true, text: "声音太小"}, "sounds"},
		{"if the answer has it, too", "声音大了一倍。", remark{sounds: true, text: "声音太小", looked: true}, "sounds"},
		{"if the user spoke of films", "提示音换了。", remark{sounds: true, speaks: true, text: "声音太小", looked: true}, "sounds"},
		{"if the answer is about the film", "画面和镜头都改了。", remark{sounds: true, text: "声音太小", looked: true}, "echo sounds"},
		{"a page has no soundtrack", "提示音换了。", remark{sounds: true, text: "配乐太小", looked: true}, "sounds"},
	} {
		w := c.w
		w.took = &remark{}
		w.answered(c.answer)
		got := []string{}
		for name, is := range map[string]bool{"echo": w.echo, "back": w.back, "later": w.later, "did": w.did, "kept": w.kept, "pleased": w.pleased, "sounds": w.sounds} {
			if is {
				got = append(got, name)
			}
		}
		slices.Sort(got)
		if strings.Join(got, " ") != c.want || !w.replied {
			t.Errorf("%s: %v, want %q", c.name, got, c.want)
		}
	}
}

func TestWhatAMessageTells(t *testing.T) {
	testenv.Home(t)
	for text, want := range map[string]string{
		"好":             "pleased",
		"好，留着":          "keeps",
		"好，但是太快":        "alters",
		"原片别删":          "alters keeps spares speaks",
		"都删了，除了录屏":      "spares speaks",
		"除了录屏都发我":       "raw speaks",
		"直播页打开":         "event",
		"直播打开":          "event live",
		"值班台今晚录到十点":     "event live",
		"下周出视频":         "speaks waits",
		"下周做字幕":         "sounds waits",
		"下周合成":          "waits",
		"下周做报表":         "",
		"视频打开":          "speaks",
		"视频等封面到了再接着弄":   "alters keeps later sounds speaks waits",
		"等封面到了再接着弄":     "alters keeps later sounds",
		"清理一下":          "tidies",
		"录屏都在":          "raw speaks",
		"上次的录屏都在":       "past raw speaks",
		"上次的录屏都在。录屏很清楚": "past raw speaks",
		"录屏太短":          "alters speaks",
		"录屏在哪":          "speaks",
		"录屏重录":          "speaks",
		"录屏合成":          "speaks",
		"录屏清掉":          "speaks",
		"录屏都在吗":         "speaks",
		"临时文件放 temp":    "tidies",
		"视频的临时文件放 temp": "speaks",
		"临时文件别删":        "alters keeps",
		"清理一下，重新渲染":     "",
		"旧的删掉":          "alters clears",
		"视频旧的删掉":        "alters speaks",
		"旧的别删掉":         "alters keeps",
		"背景音乐删掉":        "alters sounds",
		"旧的删掉，重新渲染":     "alters",
		"清理一下，旧的删掉":     "alters tidies",
		"清理一下视频里的字幕":    "sounds speaks",
	} {
		h := &hearer{t: &talk{}, person: true}
		h.films(user, text)
		got := []string{}
		if len(h.t.words) > 0 {
			w := h.t.words[0]
			for name, is := range map[string]bool{"pleased": w.pleased, "keeps": w.keeps, "alters": w.alters, "raw": w.raw, "spares": w.spares, "speaks": w.speaks,
				"event": w.event, "live": w.live, "waits": w.waits, "later": w.later, "sounds": w.sounds, "tidies": w.tidies, "clears": w.clears, "past": w.past} {
				if is {
					got = append(got, name)
				}
			}
		}
		slices.Sort(got)
		if strings.Join(got, " ") != want {
			t.Errorf("%s: %v, want %q", text, got, want)
		}
	}
}
