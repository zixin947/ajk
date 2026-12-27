package leftover

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/testenv"
)

// What an agent answered tells something where nobody knows what the user said.
func TestAnAnswerAlone(t *testing.T) {
	testenv.Home(t)
	long := strings.Repeat("这一段只说首页的按钮应该放在哪里。", 40)
	for _, c := range []struct {
		answer, want string
		w            remark
	}{
		{"好的。", "", remark{}},
		{"首页一次读了所有订单，所以慢。", "learns", remark{}},
		{"不客气。", "pleased", remark{}},
		{"祝开会顺利。", "pleased", remark{}},
		{"不客气，字幕也好了。", "sounds", remark{}},
		{"不客气，还要别的吗？", "back learns", remark{}},
		{"不客气。" + long, "learns", remark{}},

		{"把字幕调大，画面放慢。", "echo", remark{}},
		{"把字幕调大。", "sounds", remark{}},
		{"把字幕调大。" + long, "learns", remark{}},
		{"把字幕调大，画面放慢。" + long, "learns", remark{}},
		{"字幕年后再改。", "back sounds", remark{}},
		{"字幕和画面年后再改。", "back echo later", remark{}},
		{"字幕和画面年后再改。" + long[:len(long)/2], "back echo", remark{}},
		{"把字幕调大，画面放慢？", "back echo", remark{}},
		{"押金退了。" + long + "\n字幕调大，画面也放慢吗？", "back echo", remark{}},
		{"押金退了。" + long + "\n字幕调大吗？", "back learns", remark{}},
		{"押金退了，字幕调大，画面也放慢吗？" + long, "back learns", remark{}},
		{"押金退了。" + long + "\n把字幕调大，画面放慢。", "learns", remark{}},
		{"可以叫“三分钟上手”。要不要我改上去？", "learns", remark{}},
		{"要不要我把字幕改了？", "back sounds", remark{}},
		{"首页一次读了所有订单，需要的话我改。", "", remark{}},

		{"按钮已经改好了，首页也是。", "did learns", remark{}},
		{"按钮改好了，首页也改吗？", "back learns", remark{}},
		{"按钮改好了，第 2 条还没动。", "did undone", remark{}},
		{"按钮改好了，表格还没动。", "did undone", remark{}},

		{"录屏我不动。", "kept sounds vows", remark{}},
		{"录屏我不动。" + long, "learns", remark{}},
		{"3 条接口都还在。", "", remark{}},
		{"那几段还在。", "kept", remark{}},
		{"好，先放着。", "vows", remark{}},
		{"旧的接口先放着。" + strings.Repeat("新的那个上线以后再换。", 6), "", remark{}},

		{"`temp` 120 MB，`dist` 3 GB。录屏我不动。", "sounds tidies vows", remark{}},
		{"`temp` 120 MB。", "", remark{}},
		{"`temp` 有 120 MB，不用的话可以删。", "learns tidies", remark{}},
		{"都看过了。", "tidies", remark{tidies: true}},
		{"用不着的那些都可以删。", "learns", remark{}},

		{"録画はそのまま残しておきます", "learns strange", remark{}},
		{"녹화 파일은 그대로 둘게요", "learns strange", remark{}},
		{"動画編集機能を追加しました", "learns strange", remark{}},
		{"はい。", "", remark{}},
		{"标题按你说的写成了「ありがとう」，按钮上的那几个字也用同一句，其余的地方没有动。", "learns", remark{}},
		{"los videos se quedan como están, no toco nada", "sounds strange", remark{}},
		{"Listo, dejo todo como estaba hasta nuevo aviso", "learns strange", remark{}},
		{"Listo, dejo todo", "", remark{}},
		{"De map is niet aangeraakt en alles staat er nog", "learns strange", remark{}},
		{"No voy a tocar nada de lo que has hecho", "learns strange", remark{}},
		{"5 μs 以内就返回，α 和 β 都测过了。", "learns", remark{}},
		{"Renamed fourteen files, all tests pass", "did learns", remark{}},
		{"The mail server closes idle connections early", "learns", remark{}},
	} {
		w := c.w
		w.answers(strings.ToLower(c.answer))
		got := []string{}
		for name, is := range map[string]bool{"echo": w.echo, "back": w.back, "later": w.later, "did": w.did, "kept": w.kept, "pleased": w.pleased, "sounds": w.sounds,
			"learns": w.learns, "undone": w.undone, "tidies": w.tidies, "vows": w.vows, "strange": w.strange} {
			if is {
				got = append(got, name)
			}
		}
		slices.Sort(got)
		if strings.Join(got, " ") != c.want || !w.replied {
			t.Errorf("%.60s: %v, want %q", c.answer, got, c.want)
		}
		if (w.text == "") != (len([]rune(c.answer)) > short) {
			t.Errorf("%.60s: text %q", c.answer, w.text)
		}
	}
}

// A word for deleting may be about anything, until the agent goes through how large
// things are, or deletes some.
func TestWhoMakesRoom(t *testing.T) {
	testenv.Home(t)
	for name, c := range map[string]struct {
		ask, run, end string
		room, alone   bool
	}{
		"it lists what is there":         {"旧的都删了", "", "`temp` 120 MB，`dist` 3 GB。", true, true},
		"it weighs it":                   {"旧的都删了", "du -sh temp", "看过了。", true, true},
		"it deletes some":                {"旧的都删了", "rm -rf dist", "删了。", true, false},
		"it deletes what was in the way": {"清理一下空间", "rm -rf dist", "删了。", true, false},
		"it does something else":         {"数字看不清", "npm run build", "换了张大的。", false, false},
		"it lists what is there, too":    {"数字看不清", "", "图是 30 MB 和 42 MB。", true, true},
		"they never spoke of that":       {"数字太小", "", "图是 30 MB 和 42 MB。", false, true},
		"small ones are worth no word":   {"数字看不清", "", "图是 300 KB 和 420 KB。", false, false},
		"where passing files go":         {"临时文件都放到 temp", "", "好的。", true, false},
		"they spoke of the film":         {"把视频里的字删掉", "", "视频 30 MB，字幕 1 MB。", false, true},
		"they asked for room":            {"清理一下空间", "npm run build", "好了。", true, false},
	} {
		h := &hearer{t: &talk{}, person: true, open: map[string]int{}, woods: &woods{}}
		h.films(user, c.ask)
		if c.run != "" {
			h.run("1", c.run, "", false)
		}
		h.films(final, strings.ToLower(c.end))
		if w := h.t.words[0]; w.tidies != c.room || w.alone().tidies != c.alone {
			t.Errorf("%s: %v by what they said, %v without", name, w.tidies, w.alone().tidies)
		}
	}
}

// The same, when it looked into something else after that.
func TestWhoLooksAtMoreMakesRoom(t *testing.T) {
	for run, want := range map[string]string{"du -sh temp dist": "ticked", "ls -la docs": "asked"} {
		t.Run(run, func(t *testing.T) {
			m := filmed(t, "claudecode")
			m.began = m.at(2)
			m.ask("旧的可以删了")
			m.run(run)
			m.run("cat notes.txt")
			m.end("要清哪些？")
			m.elsewhere("", 3, 4, 5)
			if got := m.seen(6)["temp"]; got != want {
				t.Errorf("%q, want %q", got, want)
			}
		})
	}
}

// The words of the user may leave takes alone for longer, and never for less long:
// whatever goes at once with them would, too, had they only said thanks.
func TestTheirWordsOnlyHoldBack(t *testing.T) {
	said := map[string][2]string{ // with what the agent ran, and answered
		"可以删了，录屏都不要了": {"", "好的。"}, "录屏可以清掉": {"", "好，需要的话我来删。"}, "都行，你看着办": {"", "好，先放着。"},
		"谢谢，很好": {"", "不客气。"}, "谢谢，收工": {"", "好的。"}, "结尾太急了": {"", "可以再停两秒。"}, "首页打不开": {"npm test", "修好了。"},
		"what's fat in here": {"du -sh temp dist", "temp 120 MB, dist 80 MB."}, "這條片子唔使改喇": {"", "好，唔改。"},
		"清理一下空间": {"du -sh temp", "先列给你看看。"}, "标题怎么写？": {"", "可以叫“三分钟上手”。"},
	}
	n := 0
	for text, then := range said {
		for _, days := range []int{4, 6, 9, 12} {
			t.Run(fmt.Sprint(text, " ", days), func(t *testing.T) { // each frees what it takes on the disk
				seen := func(text, end string) string {
					m := filmed(t, "claudecode")
					m.spoke(2)
					m.said(3, text, then[0], end)
					m.elsewhere("", 4, 5, 6)
					return m.seen(days)["temp"]
				}
				with, without := seen(text, then[1]), seen("谢谢", "不客气。")
				if with == "ticked" && without != "ticked" {
					t.Errorf("%q with their words, %q without", with, without)
				}
				if with == "ticked" {
					n++
				}
			})
		}
	}
	if n == 0 {
		t.Error("none is ever left alone for long enough, which tells nothing")
	}
}

// An agent that does nothing and says little has nodded at something. Nobody can tell
// at what, unless the user only said thanks, asked something, or wants the film to be
// another way.
func TestANod(t *testing.T) {
	testenv.Home(t)
	for _, c := range []struct {
		ask, end string
		want     bool
	}{
		{"那堆年底审计要看", "好的。", true},
		{"那堆年底审计要看", "", false},
		{"那堆年底审计要看", strings.Repeat("审计的事我记下了。", 17), false},
		{strings.Repeat("那堆年底审计要看。", 40), "好的。", true},
		{"谢谢", "好的。", false},
		{"谢谢！", "好的。", false},
		{"谢谢，那堆年底审计要看", "好的。", true},
		{"谢谢，大家都看了", "不客气。", false},
		{"谢谢，最后那下闪了闪", "随时叫我改。", true},
		{"还行，那堆年底审计要看", "不客气。", true},
		{"端口是哪个", "3000。", false},
		{"那堆能给审计吗", "可以。", true},
		{"那堆能给审计吗", "可以，里面没有客户的名字和电话。", false},
		{"片尾的音乐换一首", "好的。", false},
		{"视频换一条", "好的。", false},
		{"视频那边校长要存", "好的。", true},
		{"那几个换谁都得看", "好的。", true},
		{"这里头太乱", "`temp` 120 MB，`dist` 3 GB。", false},
		// It has no doubt that they are done.
		{"那堆年底审计要看", "祝审计顺利。", false},
		{"那堆年底审计要看", "祝审计顺利，我再改一下。", true},
		{"那堆年底审计要看", "祝审计顺利。要不要我也去？", true},
	} {
		h := &hearer{t: &talk{}, person: true}
		h.films(user, c.ask)
		h.films(final, strings.ToLower(c.end))
		if got := h.t.words[0].nodded; got != c.want {
			t.Errorf("%.40s / %.40s: %v", c.ask, c.end, got)
		}
	}
	h := &hearer{t: &talk{}, person: true, open: map[string]int{}, woods: &woods{}}
	h.films(user, "那堆年底审计要看")
	h.run("1", "ls temp", "", false)
	h.films(final, "都在。")
	if h.t.words[0].nodded {
		t.Error("it had a look")
	}
}

// What an agent asked says what the answer is about. If that was no film, and not
// whether something may go, a nod at it says nothing of the takes.
func TestAnAnswerToTheAgent(t *testing.T) {
	testenv.Home(t)
	for _, c := range []struct {
		end, ask string
		want     bool
	}{
		{"桶上的二维码印好了。要不要我出一版桶贴模板？", "先不搞，等厂里报价", false},
		{"要不要我出一版桶贴模板？桶上的二维码印好了。", "先不搞，等厂里报价", true},
		{"桶上的二维码印好了。", "先不搞，等厂里报价", true},
		{"要不要我出一版桶贴模板？", strings.Repeat("先不搞，等厂里报价。", 7), true},
		{"要不要我把素材也整理一下？", "先不搞，等厂里报价", true},
		{"要不要我把配乐换掉？", "先不搞，等厂里报价", true},
		{"要不要我把那几段的顺序换一下？", "先不搞，等厂里报价", true},
		{"要不要我把总长压到 40 秒？", "先不搞，等厂里报价", true},
		{"要不要我把旧的都删掉？", "先不搞，等厂里报价", true},
	} {
		h := &hearer{t: &talk{}, person: true}
		h.films(user, "每桶油要挂报告")
		h.films(final, c.end)
		h.films(user, c.ask)
		h.films(final, "好的。")
		h.films(user, c.ask)
		h.films(final, "好的。")
		if got := h.t.words[1].nodded; got != c.want {
			t.Errorf("%s / %.40s: %v", c.end, c.ask, got)
		}
		if !h.t.words[2].nodded {
			t.Errorf("%s / %.40s: said once more, it answers nothing", c.end, c.ask)
		}
		h.films(final, c.end)
		h.films(user, c.ask)
		h.films(user, c.ask)
		if h.t.words[len(h.t.words)-1].tells {
			t.Errorf("%s / %.40s: only the first of two answers it", c.end, c.ask)
		}
	}
	m := filmed(t, "claudecode")
	m.said(2, "每桶油要挂报告", "npm test", "挂上了。要不要我出一版桶贴模板？")
	m.next(time.Minute, "先不搞", "", "好，先放着。")
	m.elsewhere("", 3, 4, 5, 6)
	if got := m.seen(6)["temp"]; got != "ticked" {
		t.Errorf("what it leaves alone is the label: %q", got)
	}
}

// What nobody can make out is never said to be settled, and what is left to do waits
// for a week. Each is said on the third day, with other work on the two after it.
func TestWhatIsMadeOut(t *testing.T) {
	const ticked, listed, unclear, asked, again = "ticked", "listed", "unclear", "asked", ""
	for name, c := range map[string]struct {
		ask, run, end string
		soon, late    string // when they had worked on three days, with that one, and after two weeks
	}{
		"nothing":                           {"谢谢，发出去了", "", "不客气。", ticked, ticked},
		"thanks, and something else":        {"谢谢，就是最后那下有点急", "", "随时叫我改。", unclear, unclear},
		"thanks with news":                  {"演示给校长看了，说挺好，谢谢", "", "太好了，有需要随时说。", ticked, ticked},
		"to keep them, in other words":      {"那几个文件年底评审还得翻出来", "", "懂了，我把它们当原件，评审前不收拾。", unclear, unclear},
		"the same, and only a nod":          {"食堂那边的原档校长要存", "", "好的。", unclear, unclear},
		"the same, asked":                   {"那几个能给评审用吗", "", "行。", unclear, unclear},
		"a word for room, and a nod":        {"以后清理的时候绕开那堆", "", "明白，我会绕开它们。", unclear, unclear},
		"to wait":                           {"先压着，出差回来定", "", "好，先压着。", unclear, unclear},
		"nobody answered":                   {"先压着，出差回来定", "", "", asked, ticked},
		"a question":                        {"标题写成三分钟上手，行不行", "", "可以，比原来那个短，也说清楚了要多久。", ticked, ticked},
		"a question about facts":            {"端口是多少来着", "", "3000。", asked, ticked},
		"a long answer":                     {"登录这块我想简单点", "", strings.Repeat("可以只留手机号，密码和验证码二选一。", 10), ticked, ticked},
		"it did that":                       {"按钮放右边", "npm run build", "放过去了。", ticked, ticked},
		"it looked at something":            {"看一下日志", "tail logs/app.log", "没有报错。", ticked, ticked},
		"how large it is to be":             {"能压到 10MB 以内吗，群里发不了", "", "现在 38 MB，压到 10 MB 会糊，要不缩到 40 秒？", asked, ticked},
		"the same, and it weighed it":       {"给老板看的能不能再精简些", "du -h 成片/演示.mp4", "可以，要压到多长？", again, ticked},
		"a wish that did not work out":      {"结尾再停两秒", "ffmpeg -i 成片/演示.mp4 /dev/null", "试了两次都导不出来。", again, ticked},
		"one of two is not done":            {"登录页修一下，另外最后那下闪得太快", "npm test", "登录页修好了。闪得快那个我还没动。", asked, ticked},
		"the same, with a cross":            {"补一下安装步骤，再换网址", "npm test", "✅ 安装步骤\n❌ 网址", asked, ticked},
		"the same, in English":              {"bump node and hold the final frame", "npm test", "Node is on 22. I didn't get to the final frame.", asked, ticked},
		"used while things were weighed":    {"说明书里的图换一张", "du -h docs; python crop.py temp/takes/01.mp4", "换好了，两张是 3 MB 和 4 MB。", again, ticked},
		"used after others were left out":   {"同步一下", `robocopy dist D:\bak /e /xd node_modules && python grab.py temp/takes/01.mp4`, "同步好了。", again, ticked},
		"used one by one":                   {"每段出一张长图", `for f in $(find temp -name '*.mp4'); do python sheet.py "$f" docs; done`, "出好了。", listed, ticked},
		"used as they are listed":           {"每段出一张长图", `ls temp/*/*.mp4 | while read f; do python sheet.py "$f" docs; done`, "出好了。", again, ticked},
		"only looked at as they are listed": {"每段多大", `ls temp/takes/*.mp4 | while read f; do ls -la "$f"; done`, "都是几十兆。", ticked, ticked},
		"only looked at one by one":         {"每段多大", `for f in $(find temp -name '*.mp4'); do ls -la "$f"; done`, "都是几十兆。", ticked, ticked},
		"in Dutch, with a word of ours":     {"laat ze staan", "", "De map is niet aangeraakt, alles blijft gewoon staan zoals het was, ook de rest van wat er in staat, en dat blijft ook zo tot je het zelf weg doet of iemand anders er iets mee wil.", unclear, unclear},
	} {
		t.Run(name, func(t *testing.T) {
			m := filmed(t, "claudecode")
			m.began = m.at(3)
			m.ask(c.ask)
			if c.run != "" {
				m.run(c.run)
			}
			if c.end != "" {
				m.end(c.end)
			}
			m.elsewhere("", 4, 5)
			if soon, late := m.seen(6)["temp"], m.seen(17)["temp"]; soon != c.soon || late != c.late {
				t.Errorf("%q and %q, want %q and %q", soon, late, c.soon, c.late)
			}
		})
	}
}

// Whoever talks in a way nobody here can read may have said anything, so their
// takes are shown, and never said to be left alone for long enough.
func TestALanguageNobodyReads(t *testing.T) {
	for name, c := range map[string]struct {
		soon, late string
		do         func(m month)
	}{
		"in the conversation it was made in": {"unclear", "unclear", func(m month) {
			m.said(2, "録画は消さないでね", "", "わかりました、残しておきます。")
		}},
		"in another one, with other work": {"unclear", "unclear", func(m month) {
			m.asked(2, "", "録画は消さないで、ボタンを直して", "npm test", "直しました。録画は残します。")
		}},
		"in another project": {"ticked", "ticked", func(m month) {
			m.asked(2, m.t.TempDir(), "ボタンを直して", "npm test", "直しました。確認してください。")
		}},
		"before there were any": {"ticked", "ticked", func(m month) {
			m.asked(-3, "", "ボタンを直して", "npm test", "直しました。確認してください。")
		}},
		"the agent answers so that anyone can": {"ticked", "ticked", func(m month) { m.said(2, "ボタンを直して", "npm test", "按钮改好了。") }},
	} {
		t.Run(name, func(t *testing.T) {
			m := filmed(t, "claudecode")
			c.do(m)
			m.elsewhere("", 3, 4, 5, 6)
			if got := [2]string{m.seen(6)["temp"], m.seen(30)["temp"]}; got != [2]string{c.soon, c.late} {
				t.Errorf("%q, want %q and %q", got, c.soon, c.late)
			}
		})
	}
}

// Who wants room, or something gone, answers what the agent lists, even if it asks
// nothing.
func TestAListToAnswer(t *testing.T) {
	for ask, want := range map[string]string{"盘满了，看看什么最占地方": "", "旧的都删了吧": "", "看看有些什么": "ticked"} {
		t.Run(ask, func(t *testing.T) {
			m := filmed(t, "claudecode")
			m.put(`dist\pack.bin`, 5)
			m.talk(2, "", func(k *job) {
				k.ask(ask)
				k.run("ls dist temp")
				k.end("1. `dist`，构建缓存\n2. `temp/takes`，录屏")
				k.next(5*time.Minute, "2 等我看完", "npm run build", "好的，构建过了。")
			})
			if got := m.seen(20)["temp"]; got != want {
				t.Errorf("%q, want %q", got, want)
			}
		})
	}
}

// Silence is no yes. An agent asks whether some things may go, and they are still
// there: whatever the user said, it was not that they may.
func TestWhatWasSpared(t *testing.T) {
	const list, ask = "1. `dist`，320 MB\n2. `temp/takes`，120 MB\n", "要删吗？"
	for name, c := range map[string]struct {
		end, run string
		want     string
	}{
		"the other one went":                    {list + ask, "rm -rf dist", "offered"},
		"by its path":                           {list + ask, `rm -rf "./dist/"`, "offered"},
		"nothing went":                          {list + ask, "npm run build", "offered"},
		"something else did":                    {list + ask, "rm -f old.log", "offered"},
		"a short name tells nothing":            {"1. `out`，320 MB\n2. `temp/takes`，120 MB\n" + ask, "rm -rf out", "offered"},
		"nobody asked":                          {list, "npm run build", "ticked"},
		"nobody asked, and one went":            {list, "rm -rf dist", "ticked"},
		"it asked about the other one":          {"`temp/takes` 有 120 MB。`dist` 随时可以删。", "rm -rf dist", "ticked"},
		"it asked, and said more":               {list + ask + "用不着的都可以删。", "rm -rf dist", "offered"},
		"it said that both may":                 {"`dist` 和 `temp/takes` 都可以删。", "rm -rf dist", "offered"},
		"nobody asked, and nothing went":        {"`dist` 和 `temp/takes` 都可以删。", "npm run build", "ticked"},
		"nobody asked, and something else went": {"`dist` 和 `temp/takes` 都可以删。", "rm -f old.log", "ticked"},
		"nobody asked, and it is short":         {"`out` 和 `temp/takes` 都可以删。", "rm -rf out", "ticked"},
		"it asked about these by name":          {"`dist` 有 320 MB。\n`temp/takes` 要删掉吗？", "rm -rf dist", "offered"},
		"it asked about others by name":         {"`temp/takes` 有 120 MB。\n`dist` 和 `docs` 要删掉吗？", "rm -rf dist", "ticked"},
	} {
		t.Run(name, func(t *testing.T) {
			m := filmed(t, "claudecode")
			m.put(`dist\pack.bin`, 5)
			m.put(`docs\a.pdf`, 5)
			m.talk(2, "", func(k *job) {
				k.ask("qwz rtkl vbn")
				k.run("du -sh dist temp")
				k.end(c.end)
				k.next(5*time.Minute, "qwz", c.run, "弄好了。")
			})
			if got := m.seen(20)["temp"]; got != c.want {
				t.Errorf("%q, want %q", got, c.want)
			}
		})
	}
}
