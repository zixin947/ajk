package leftover

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// month is a film of the first day, and what happened on others. All of it is at
// noon, so that no case depends on when the tests run.
type month struct {
	*job
	first time.Time
}

func (m month) at(day int) time.Time { return m.first.AddDate(0, 0, day-1) }

// spoke is a day on which the user has the same agent do something.
func (m month) spoke(days ...int) {
	for _, d := range days {
		m.said(d, "接下来把首页的按钮改成蓝色", "npm run build", "改好了。")
	}
}

func (m month) said(day int, ask, run, end string) {
	m.began = m.at(day)
	m.next(0, ask, run, end)
}

func (m month) Edited(day int, ask, file, end string) {
	m.began = m.at(day)
	m.ask(ask)
	if m.agent == "codex" {
		m.line(time.Second, map[string]any{"type": "response_item", "payload": map[string]any{"type": "custom_tool_call", "name": "apply_patch", "call_id": "p1", "input": "*** Begin Patch\n*** Update File: " + m.path(file) + "\n@@\n-a\n+b\n*** End Patch"}})
	} else {
		m.tool("Edit", map[string]any{"file_path": m.path(file), "old_string": "a", "new_string": "b"})
	}
	m.end(end)
}

// elsewhere is another conversation, opened in a folder of the project.
func (m month) elsewhere(folder string, days ...int) {
	for _, d := range days {
		k := &job{t: m.t, root: m.root, from: filepath.Join(m.root, folder), began: m.at(d), agent: m.agent}
		k.ask("把首页的按钮改成蓝色")
		k.run("npm run build")
		k.end("改好了。")
		m.more = append(m.more, k.sessions()...)
	}
}

// away is work on another project.
func (m month) away(days ...int) {
	for _, d := range days {
		m.asked(d, m.t.TempDir(), "加个登录页", "npm run build", "加好了。")
	}
}

func filmed(t *testing.T, agent string) month {
	y, m, d := time.Now().AddDate(0, 0, -30).Date()
	j := month{newJob(t, agent), time.Date(y, m, d, 12, 0, 0, 0, time.Local)}
	j.began, j.lines = j.first, nil
	j.ask("录一段演示视频")
	usual(j.job, handedOver)
	return j
}

const again_ = "ffprobe temp/takes/02.mp4"

// The takes of a finished film are ticked once the user worked on the project on
// three days without them. Days away from it are none.
func TestThreeDaysOfWork(t *testing.T) {
	const hidden, listed, ticked = "hidden", "listed", "ticked"
	for _, c := range []struct {
		name string
		look int // the day, at six in the evening
		want string
		days int
		do   func(m month)
	}{
		{"the day it was done", 1, hidden, 0, func(m month) {}},
		{"the next day", 2, listed, 1, func(m month) { m.spoke(2) }},
		{"the third day of work since", 4, ticked, 3, func(m month) { m.spoke(2, 3, 4) }},
		{"the day before that", 3, listed, 2, func(m month) { m.spoke(2, 3) }},
		{"back from a journey", 7, listed, 1, func(m month) { m.spoke(7) }},
		{"used again on the day after", 8, hidden, 0, func(m month) { m.spoke(7); m.said(8, "看看第二段多长", again_, "三秒。") }},
		{"and not since", 10, hidden, 0, func(m month) { m.spoke(7); m.said(8, "看看第二段多长", again_, "三秒。"); m.spoke(9, 10) }},
		{"for three days", 11, ticked, 3, func(m month) { m.spoke(7); m.said(8, "看看第二段多长", again_, "三秒。"); m.spoke(9, 10, 11) }},
		{"a week, and two days of work in it", 8, ticked, 2, func(m month) { m.spoke(7, 8) }},
		{"three days after a journey", 9, ticked, 3, func(m month) { m.spoke(7, 8, 9) }},
		{"six days, and nobody came back", 7, listed, 0, func(m month) {}},
		{"a week, and nobody came back", 8, ticked, 0, func(m month) {}},
		{"left for another project", 8, ticked, 0, func(m month) { m.away(3, 4, 5) }},
		{"not for a week yet", 7, listed, 0, func(m month) { m.away(2, 3, 4, 5, 6, 7) }},
		{"a week, and the user was there on the last day", 8, ticked, 1, func(m month) { m.spoke(8) }},
		{"back from a long journey", 15, ticked, 1, func(m month) { m.spoke(15) }},
		{"used once more", 9, hidden, 0, func(m month) { m.said(3, "看看第二段多长", again_, "三秒。") }},
		{"and then left alone", 10, ticked, 0, func(m month) { m.said(3, "看看第二段多长", again_, "三秒。") }},
		{"a week after a wish", 10, ticked, 0, func(m month) { m.said(3, "第二段视频再快一点", "", "要快多少？") }},
		{"a week after it was put off", 10, listed, 0, func(m month) { m.said(3, "这个视频下周再剪一版竖的", "", "好的。") }},
		{"put off a while ago", 9, hidden, 0, func(m month) { m.said(3, "这个视频下周再剪一版竖的", "", "好的。") }},
		{"to be kept for ever", 28, hidden, 0, func(m month) { m.said(3, "录屏帮我留着", "", "好的。") }},
		{"many words on one day", 7, listed, 1, func(m month) { m.spoke(7, 7, 7, 7) }},
		{"new conversations about the same project", 6, ticked, 3, func(m month) { m.elsewhere("", 4, 5, 6) }},
		{"one of them in the folder of another film", 6, listed, 2, func(m month) { m.elsewhere("", 4, 5); m.elsewhere("第二部", 6) }},
		{"a new film of them", 9, listed, 0, func(m month) {
			m.spoke(3, 4, 5)
			m.said(8, "再出一条短的", "ffmpeg -i temp/takes/01.mp4 成片/短.mp4", "在 `成片/短.mp4`。")
			m.made(thing{`成片\短.mp4`, 10, 9})
		}},
		{"looked at to make room", 5, ticked, 3, func(m month) { m.spoke(2, 3); m.said(4, "清理一下空间", "du -sh temp/takes", "占 120 MB。") }},
		{"by a script that names them", 5, listed, 1, func(m month) {
			m.write(`temp\cut.py`, "import os\nos.system('ffprobe temp/takes/02.mp4')\n")
			m.spoke(2, 3)
			m.said(4, "跑一下检查", "python temp/cut.py", "没有问题。")
			m.spoke(5)
		}},
		{"asked for more of it, and nothing came", 5, hidden, 0, func(m month) {
			m.spoke(2)
			m.said(3, "第二段视频再快一点", "", "要快多少？")
			m.spoke(4, 5)
		}},
		{"and dropped", 6, listed, 3, func(m month) {
			m.spoke(2)
			m.said(3, "第二段视频再快一点", "", "要快多少？")
			m.spoke(4, 5, 6)
		}},
		{"and dropped for a week", 10, ticked, 3, func(m month) {
			m.spoke(2)
			m.said(3, "第二段视频再快一点", "", "要快多少？")
			m.spoke(4, 5, 6)
		}},
		{"and done after all", 7, ticked, 3, func(m month) {
			m.said(2, "第二段视频再快一点", "", "要快多少？")
			m.said(3, "两倍", "ffmpeg -i temp/takes/02.mp4 成片/演示.mp4", "重新剪好了，还是 `成片/演示.mp4`。")
			m.made(thing{`成片\演示.mp4`, 30, 9})
			m.spoke(4, 5, 6)
		}},
		{"for next week", 9, hidden, 0, func(m month) {
			m.said(3, "这个视频下周再剪一版竖的", "", "好的。")
			m.spoke(4, 5, 6, 7, 8, 9)
		}},
		{"a week after that, and work all along", 10, listed, 0, func(m month) {
			m.said(3, "这个视频下周再剪一版竖的", "", "好的。")
			m.spoke(4, 5, 6, 7, 8, 9, 10)
		}},
		{"only talk on that day", 4, ticked, 3, func(m month) { m.spoke(2, 3); m.said(4, "标题怎么写？", "", "可以叫“三分钟上手”。") }},
		{"every day only talk", 5, ticked, 4, func(m month) {
			for d := 2; d <= 5; d++ {
				m.said(d, "标题怎么写？", "", "可以叫“三分钟上手”。")
			}
		}},
		{"a log was read", 4, ticked, 3, func(m month) {
			m.spoke(2, 3)
			m.said(4, "登录报 500", "tail -n 200 logs/app.log", "密码过期了。")
		}},
		{"what may be a wish", 6, listed, 2, func(m month) { m.spoke(2, 3); m.said(4, "尺寸要大一号的", "", "好的。"); m.spoke(5, 6) }},
		{"and three days later", 7, listed, 3, func(m month) { m.spoke(2, 3); m.said(4, "尺寸要大一号的", "", "好的。"); m.spoke(5, 6, 7) }},
		{"what the agent did not get", 6, listed, 2, func(m month) {
			m.spoke(2, 3)
			m.said(4, "怎么前面这么赶", "ls", "具体是哪里？")
			m.spoke(5, 6)
		}},
		{"the script that made it was read", 6, listed, 2, func(m month) {
			m.write(`temp\cut.py`, "import os\nos.system('ffprobe temp/takes/02.mp4')\n")
			m.spoke(2, 3)
			m.said(4, "前面那块短一点", "cat temp/cut.py", "把第二段裁掉两秒就行。")
			m.spoke(5, 6)
		}},
		{"and changed", 6, listed, 2, func(m month) {
			m.write(`temp\cut.py`, "import os\nos.system('ffprobe temp/takes/02.mp4')\n")
			m.spoke(2, 3)
			m.Edited(4, "前面那块短一点", `temp\cut.py`, "改好了，还没有跑。")
			m.spoke(5, 6)
		}},
		{"other work, and few words", 4, ticked, 3, func(m month) {
			m.said(2, "可以，先把权限做了", "go test ./role", "做好了。")
			m.said(3, "函数太长了，拆开", "go test ./role", "拆好了。")
			m.spoke(4)
		}},
		{"a commit that says takes", 5, ticked, 4, func(m month) {
			m.spoke(2, 3, 5)
			m.said(4, "提交一下", `git add docs && git commit -m "docs: say how long setup takes"`, "提交好了。")
		}},
		{"how large it is", 5, ticked, 4, func(m month) {
			m.spoke(2, 3, 5)
			m.said(4, "C 盘快满了，看看哪些东西大", "du -sh temp", "`temp` 有 120 MB，node_modules 有 900 MB。")
		}},
		{"tomorrow is not over", 3, listed, 2, func(m month) { m.spoke(2, 3, 4) }},
	} {
		for _, agent := range []string{"claudecode", "codex"} {
			t.Run(c.name+" "+agent, func(t *testing.T) {
				m := filmed(t, agent)
				c.do(m)
				got, days := hidden, 0
				for _, l := range m.find(time.Until(m.at(c.look).Add(6*time.Hour)), nil, m.more...) {
					if got, days = listed, l.Days; l.Rested {
						got = ticked
					}
				}
				if got != c.want || days != c.days {
					t.Errorf("%s after %d days, want %s after %d", got, days, c.want, c.days)
				}
			})
		}
	}
}

// What a helper is told is no word of the user, and what the model finds is never
// ticked, however old.
func TestWhatDoesNotCount(t *testing.T) {
	m := filmed(t, "claudecode")
	m.began = m.first.Add(time.Minute)
	m.made(thing{`temp\sdk.zip`, 300, 7})
	m.run("curl -L https://example.com/sdk.zip -o temp/sdk.zip")
	m.end(handedOver)
	m.elsewhere("", 2, 3, 4, 5, 6)
	for i, s := range m.more {
		helper := filepath.Join(t.TempDir(), "a", "subagents", "agent-1.jsonl")
		if err := errors.Join(os.MkdirAll(filepath.Dir(helper), 0700), os.Rename(s.Path, helper)); err != nil {
			t.Fatal(err)
		}
		m.more[i].Path = helper
	}
	ticks := func(day int) map[string]bool {
		out := map[string]bool{}
		for _, l := range m.job.find(time.Until(m.at(day)), nil, m.more...) {
			out[filepath.Base(l.Path)] = l.Rested
		}
		return out
	}
	if got := ticks(7); len(got) != 2 || got["takes"] || got["sdk.zip"] {
		t.Errorf("a helper counts: %v", got)
	}
	m.spoke(7, 8, 9)
	if got := ticks(10); len(got) != 2 || !got["takes"] || got["sdk.zip"] {
		t.Errorf("after three days: %v", got)
	}
}

// Takes no film came of are listed a week after they were used last, and
// never ticked: they may be the only ones.
func TestTakesOfNoFilm(t *testing.T) {
	for _, c := range []struct {
		name string
		look int
		want bool
		do   func(m month)
	}{
		{"for some days", 7, false, func(m month) { m.end("先录到这里。") }},
		{"for a week", 8, true, func(m month) { m.end("先录到这里。") }},
		{"and other work goes on", 25, true, func(m month) { m.end("先录到这里。"); m.spoke(5, 10, 15, 20, 24) }},
		{"they were what was asked for", 25, false, func(m month) { m.end("六段视频都在 `temp/takes`。") }},
		{"to be cut later", 25, true, func(m month) { m.end("六段视频都在 `temp/takes`，明天再剪。") }},
		{"to be kept", 25, false, func(m month) { m.end("先录到这里。"); m.said(2, "录的都留着", "", "好的。") }},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := filmed(t, "claudecode")
			m.gone(`成片\演示.mp4`)
			m.began, m.lines = m.first, nil
			m.ask("录一段演示视频")
			m.run(m.takesIn(`temp\takes`, 6, 3))
			c.do(m)
			found := m.find(time.Until(m.at(c.look).Add(6*time.Hour)), nil, m.more...)
			if len(found) != 0 != c.want || c.want && (found[0].Rested || !slices.Contains(found[0].Signs, "undone")) {
				t.Errorf("%+v", found)
			}
		})
	}
}

// Whoever works on another project and looks into this one has not used it.
func TestAScriptReadFromElsewhere(t *testing.T) {
	m := filmed(t, "claudecode")
	m.write(`temp\cut.py`, "import os\nos.system('ffprobe temp/takes/02.mp4')\n")
	m.spoke(2, 3, 4)
	other := &job{t: t, root: m.root, from: t.TempDir(), began: m.at(6), agent: m.agent}
	other.ask("那个项目里的脚本是怎么写的？")
	other.run(`python "` + m.path(`temp\cut.py`) + `"`)
	other.end("看过了。")
	found := m.job.find(0, nil, other.sessions()...)
	if len(found) != 1 || !found[0].Rested || found[0].Days != 3 {
		t.Errorf("%+v", found)
	}
}
