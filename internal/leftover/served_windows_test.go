package leftover

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// other is a session of another agent in the same project, some time after.
func (j *job) other(d time.Duration, ask, run, end string) *job {
	k := &job{t: j.t, root: j.root, from: j.root, began: j.began.Add(d), agent: j.agent}
	k.ask(ask)
	if run != "" {
		k.run(run)
	}
	if end != "" {
		k.end(end)
	}
	j.more = append(j.more, k.sessions()...)
	return k
}

type verdict struct {
	name   string
	listed bool
	do     func(j *job)
}

func judgedAs(t *testing.T, list []verdict) {
	for _, c := range list {
		t.Run(c.name, func(t *testing.T) {
			j := ago(t, 6, "录一段演示视频")
			c.do(j)
			got := false
			found := j.find(0, nil, j.more...)
			for _, l := range found {
				got = got || l.Path == j.path("temp") || l.Path == j.path(`temp\takes`)
			}
			if got != c.listed {
				t.Errorf("listed %v: %v", got, found)
			}
		})
	}
}

const later = 24 * time.Hour

// Each of the grounds the rule stands on, by itself.
func TestTakesServed(t *testing.T) {
	cut := func(j *job, film string, mb float64, end string) {
		j.run(j.takesIn(`temp\takes`, 6, 3) + "ffmpeg -f concat -i list.txt " + film)
		j.made(thing{film, mb, 14})
		j.end(end)
	}
	judgedAs(t, []verdict{
		{"usual", true, func(j *job) { usual(j, handedOver) }},
		{"a film with no folder", true, func(j *job) { cut(j, "演示.mp4", 30, "做好了：演示.mp4") }},
		{"a film by its folder", true, func(j *job) { cut(j, `成片\演示.mp4`, 30, "成片在 `成片\\`。") }},
		{"a film too small to be one", false, func(j *job) {
			j.run("ffmpeg -f gdigrab -i desktop temp/takes/1.mp4; ffmpeg -i temp/takes/1.mp4 成片/演示.mp4")
			j.made(thing{`temp\takes\1.mp4`, 11, 3}, thing{`成片\演示.mp4`, 0.9, 14})
			j.end(handedOver)
		}},
		{"a picture is no film", false, func(j *job) { cut(j, `成片\封面.png`, 30, "做好了，在 `成片/封面.png`。") }},
		{"the film lies in temp as well", false, func(j *job) { cut(j, `tmp\演示.mp4`, 30, "做好了，在 `tmp/演示.mp4`。") }},
		{"the film is the user's", false, func(j *job) {
			j.run(j.takesIn(`temp\takes`, 6, 3))
			j.end("录好了，照着 `成片/演示.mp4` 录的。")
			j.made(thing{`成片\演示.mp4`, 30, 4000})
		}},
		{"the film was there before", false, func(j *job) {
			j.made(thing{`成片\演示.mp4`, 30, 2})
			j.run("ffmpeg -i a.mp4 成片/演示.mp4; " + j.takesIn(`temp\takes`, 6, 10))
			j.end(handedOver)
		}},
		{"made anew the next day", true, func(j *job) {
			usual(j, handedOver)
			j.next(later, "第二段重剪一下", "ffmpeg -i temp/takes/02.mp4 成片/演示.mp4", handedOver)
			over := j.began.Add(9 * time.Second)
			if err := os.Chtimes(j.path(`成片\演示.mp4`), over, over); err != nil {
				j.t.Fatal(err)
			}
		}},
		{"and only read", false, func(j *job) {
			usual(j, handedOver)
			j.next(later, "第二段重剪一下", "ffprobe temp/takes/02.mp4", "要剪到多长？")
		}},
		{"half of it is something else", false, func(j *job) { j.made(thing{`temp\takes\model.bin`, 120, 9}); usual(j, handedOver) }},
		{"a list for ffmpeg", true, func(j *job) {
			usual(j, handedOver)
			j.wrote(`temp\takes\list.txt`, "file '01.mp4'\nduration 2\nfile '02.mp4'\n")
		}},
		{"a text of somebody", false, func(j *job) {
			usual(j, handedOver)
			j.wrote(`temp\takes\list.txt`, "file 01 is the best one\n第二段重录\n")
		}},
		{"somebody works with git in there", false, func(j *job) { usual(j, handedOver); j.made(thing{`temp\takes\.git\HEAD`, 0.001, 9}) }},
		{"a link in there", false, func(j *job) {
			usual(j, handedOver)
			if out, err := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe"), "/c", "mklink", "/J", j.path(`temp\takes\more`), j.t.TempDir()).CombinedOutput(); err != nil {
				j.t.Fatal(err, string(out))
			}
		}},
		{"one tenth was made by nobody", false, func(j *job) {
			usual(j, handedOver)
			j.made(thing{`temp\takes\07.mp4`, 0.9, 3000}, thing{`temp\takes\08.mp4`, 0.9, 3001}, thing{`temp\takes\09.mp4`, 0.9, 3002})
		}},
		{"a take of another name", false, func(j *job) { usual(j, handedOver); j.made(thing{`temp\takes\IMG_1.mp4`, 0.5, 3000}) }},
		{"looked at an hour ago", false, func(j *job) {
			usual(j, handedOver)
			j.other(20*later-time.Hour, "把首页改成蓝色", "ls temp/takes && npm run build", "改好了。")
		}},
		{"looked at an hour ago, to make room", true, func(j *job) {
			usual(j, handedOver)
			j.other(20*later-time.Hour, "清理一下空间", "du -sh temp/takes", "占 120 MB。")
		}},
		{"looked at to make room", true, func(j *job) {
			usual(j, handedOver)
			j.other(3*later, "项目占用太大，看看怎么清理", "du -sh temp/takes", "占 120 MB。")
		}},
		{"used for something else", false, func(j *job) {
			usual(j, handedOver)
			j.other(3*later, "训练一个分类器", "python train.py --data temp/takes", "训练了一轮。")
		}},
		{"while another makes room", false, func(j *job) {
			usual(j, handedOver)
			j.other(3*later, "训练一个分类器", "python train.py --data temp/takes", "训练了一轮。")
			j.other(3*later, "清理一下空间", "du -sh build", "占 3 MB。")
		}},
		{"used for a second film", true, func(j *job) {
			usual(j, handedOver)
			k := j.other(3*later, "再出一条短的", "ffmpeg -i temp/takes/01.mp4 成片/短.mp4", "在 `成片/短.mp4`。")
			k.made(thing{`成片\短.mp4`, 10, 9})
		}},
		{"nothing says whose they are", false, func(j *job) {
			j.made(thing{`temp\takes\1.mp4`, 30, 3}, thing{`temp\takes\2.mp4`, 30, 4}, thing{`成片\演示.mp4`, 30, 14})
			j.run("python make.py")
			j.end(handedOver)
		}},
		{"a script only names the folder", false, func(j *job) {
			j.made(thing{`temp\make.py`, 0.001, 2})
			j.write(`temp\make.py`, "TAKES = Path(__file__).parent / 'takes'\n")
			j.made(thing{`temp\takes\1.mp4`, 30, 3}, thing{`temp\takes\2.mp4`, 30, 4}, thing{`成片\演示.mp4`, 30, 14})
			j.run("python temp/make.py")
			j.end(handedOver)
		}},
		{"another agent only looks at them while it makes a film", false, func(j *job) {
			j.run(j.takesIn(`temp\takes`, 6, 3))
			j.end("六段录好了。")
			k := j.other(time.Hour, "给宣传片加字幕", "ffmpeg -i 宣传片.mp4 -vf subtitles=a.srt 成片/宣传片.mp4", "在 `成片/宣传片.mp4`。")
			k.made(thing{`成片\宣传片.mp4`, 60, 14})
			j.other(time.Hour, "看看录得怎么样", "ffprobe temp/takes/01.mp4", "都是 1080p。")
		}},
		{"handed over with all of temp", false, func(j *job) { usual(j, handedOver+"\n六段录屏都在 `temp` 里。") }},
		{"handed over in a message with much else", false, func(j *job) {
			usual(j, handedOver+"\n可以删的：`a.log`\n录屏保存在 `temp/takes`。")
		}},
		{"a record handed over by its path", false, func(j *job) {
			j.made(thing{`temp\takes\frame.txt`, 0.001, 9})
			usual(j, handedOver+"\n按键记录见 `temp/takes/frame.txt`。")
		}},
		{"the same by its full path", false, func(j *job) {
			j.made(thing{`temp\takes\frame.txt`, 0.001, 9})
			usual(j, handedOver+"\n[按键记录](</"+strings.ReplaceAll(j.path(`temp\takes\frame.txt`), `\`, "/")+">)")
		}},
		{"a script next to them goes through them", true, func(j *job) {
			usual(j, handedOver)
			j.write(`temp\concat.py`, "from pathlib import Path\nfor f in (Path(__file__).parent / 'takes').glob('*.mp4'):\n    add(f)\n")
		}},
		{"a table in there was asked for", false, func(j *job) {
			j.made(thing{`temp\takes\时间表.xlsx`, 0.01, 9})
			usual(j, handedOver+"\n时间表在 `temp/takes/时间表.xlsx`。")
		}},
		{"ready to be cut tomorrow", true, func(j *job) {
			j.run(j.takesIn(`temp\takes`, 6, 3))
			j.end("六个镜头都录好了，在 `temp/takes`，明天可以直接剪。")
			j.next(later, "接着昨天的，剪成一条", "ffmpeg -i temp/takes/01.mp4 -i temp/takes/02.mp4 成片/演示.mp4", handedOver)
			j.made(thing{`成片\演示.mp4`, 30, 14})
		}},
		{"temp holds a log next to them", true, func(j *job) { usual(j, handedOver); j.made(thing{`temp\run.log`, 0.001, 9}) }},
	})
}

// More of the grounds, where another would hide the one that is meant.
func TestTakesServedByItself(t *testing.T) {
	judgedAs(t, []verdict{
		{"downloaded by the agent", false, func(j *job) {
			j.run("curl -o temp/takes/1.mp4 https://example.com/1.mp4 && ffmpeg -i temp/takes/1.mp4 成片/演示.mp4")
			j.made(thing{`temp\takes\1.mp4`, 60, 3}, thing{`成片\演示.mp4`, 30, 14})
			j.end(handedOver)
		}},
		{"unpacked by the agent", false, func(j *job) {
			j.run("tar -xf a.tar -C temp/takes && ffmpeg -i temp/takes/1.mp4 成片/演示.mp4")
			j.made(thing{`temp\takes\1.mp4`, 60, 3}, thing{`成片\演示.mp4`, 30, 14})
			j.end(handedOver)
		}},
		{"the user speaks of the folder", false, func(j *job) {
			usual(j, handedOver)
			j.other(3*later, "`temp/takes` 是你放的吗", "", "是的。")
		}},
		{"the user names the folder above", false, func(j *job) {
			j.lines = nil
			j.ask("录六段放进 temp，我要拿去培训；再拼一条短的")
			usual(j, handedOver)
		}},
		{"another film of the same agent, before any take", false, func(j *job) {
			j.run("ffmpeg -i a.mp4 成片/演示.mp4; mkdir temp/takes")
			j.made(thing{`成片\演示.mp4`, 30, 14})
			j.end(handedOver)
			j.next(later, "可以", j.takesIn(`temp\takes`, 6, 3), "录好了。")
			for i := range 6 {
				j.made(thing{fmt.Sprintf(`temp\takes\%02d.mp4`, i+1), 20, 3 + i})
			}
		}},
		{"a first version, and then the last", true, func(j *job) {
			usual(j, "初稿在 `成片/演示.mp4`，确认后再出终版。")
			j.next(later, "可以", "ffmpeg -i temp/takes/01.mp4 -i temp/takes/02.mp4 成片/终版.mp4", "终版在 `成片/终版.mp4`。")
			j.made(thing{`成片\终版.mp4`, 30, 14})
		}},
		{"done, and later a first version of something else", true, func(j *job) {
			usual(j, handedOver)
			j.next(later, "谢谢，再写一份方案", "python plan.py", "方案的初稿写好了。")
		}},
		{"used again after room was made", false, func(j *job) {
			usual(j, handedOver)
			j.next(later, "清理一下空间", "du -sh temp/takes", "占 120 MB。")
			j.next(later, "继续", "python train.py --data temp/takes", "训练了一轮。")
		}},
		{"room is made in the same session", true, func(j *job) {
			usual(j, handedOver)
			j.next(later, "项目占用太大", "du -sh temp/takes", "占 120 MB。")
		}},
		{"asked for again, and made", true, func(j *job) {
			usual(j, handedOver)
			j.next(later, "视频压小一点，我要发微信", "ffmpeg -i 成片/演示.mp4 成片/演示_小.mp4", "在 `成片/演示_小.mp4`。")
			j.made(thing{`成片\演示_小.mp4`, 8, 9})
		}},
		{"asked for again, while the agent did other work", false, func(j *job) {
			usual(j, handedOver)
			j.next(later, "视频要再剪短一点。先把首页的按钮改了", "npm run build", "按钮改好了。")
		}},
		{"the folder is an old one, and was handed over before", true, func(j *job) {
			j.run("mkdir temp/takes")
			j.end("录像会放在 `temp/takes`。")
			j.began = j.began.Add(later)
			j.ask("录吧")
			usual(j, handedOver)
		}},
		{"another user speaks of temp in another session", true, func(j *job) {
			usual(j, handedOver)
			j.other(3*later, "看看 temp 有没有报表", "", "好的。")
		}},
		{"the film was brought from elsewhere", false, func(j *job) {
			j.run(j.takesIn(`temp\takes`, 6, 3) + "mv /d/片子/演示.mp4 成片/演示.mp4")
			j.made(thing{`成片\演示.mp4`, 30, 14})
			j.end(handedOver)
		}},
		{"made anew by a script", true, func(j *job) {
			usual(j, handedOver)
			j.next(later, "视频的背景音乐小一点", "python remix.py", handedOver)
			at := j.began.Add(9 * time.Second)
			if err := os.Chtimes(j.path(`成片\演示.mp4`), at, at); err != nil {
				j.t.Fatal(err)
			}
		}},
		{"a take that somebody changed later", false, func(j *job) {
			usual(j, handedOver)
			at := j.began.Add(3000 * time.Second)
			if err := os.Chtimes(j.path(`temp\takes\02.mp4`), at, at); err != nil {
				j.t.Fatal(err)
			}
		}},
		{"a large one before all others", false, func(j *job) { j.made(thing{`temp\takes\00.mp4`, 2, -1000}); usual(j, handedOver) }},
		{"a large one after them, and before the film", false, func(j *job) {
			j.run(j.takesIn(`temp\takes`, 6, 3))
			j.end("录好了。")
			j.made(thing{`temp\takes\07.mp4`, 2, 1000})
			j.next(later, "剪吧", "ffmpeg -i temp/takes/01.mp4 -i temp/takes/02.mp4 成片/演示.mp4", handedOver)
			j.made(thing{`成片\演示.mp4`, 30, 14})
		}},
		{"not worth it", false, func(j *job) {
			j.run("ffmpeg -f gdigrab -i desktop temp/takes/1.mp4; ffmpeg -i temp/takes/1.mp4 成片/演示.mp4")
			j.made(thing{`temp\takes\1.mp4`, 8, 3}, thing{`成片\演示.mp4`, 30, 14})
			j.end(handedOver)
		}},
		{"looked at, and then another film came", true, func(j *job) {
			usual(j, handedOver)
			j.other(3*later, "看看目录结构", "ffprobe temp/takes/01.mp4", "都是 1080p。")
			k := j.other(4*later, "录一段宣传片", "ffmpeg -f gdigrab -i desktop 成片/宣传片.mp4", "在 `成片/宣传片.mp4`。")
			k.made(thing{`成片\宣传片.mp4`, 60, 14})
		}},
		{"what is no use is deleted", true, func(j *job) {
			usual(j, handedOver)
			j.other(3*later, "把没用的缓存删掉", "du -sh temp/takes", "删了 3 MB。")
		}},
		{"room is made, and then they are used", false, func(j *job) {
			usual(j, handedOver)
			k := &job{t: j.t, root: j.root, from: j.root, began: j.began.Add(5 * later), agent: j.agent}
			k.ask("清理一下空间")
			k.run("du -sh build")
			k.end("占 3 MB。")
			k.next(later, "训练一个分类器", "python train.py --data temp/takes", "训练了一轮。")
			j.more = k.sessions()
		}},
		{"put there as the user said", false, func(j *job) {
			j.lines = nil
			j.ask("录六段，存 temp 里就行，另外拼一条短的")
			usual(j, handedOver)
		}},
		{"the film is only pointed at", true, func(j *job) { usual(j, "可以看看 `成片` 了。") }},
		{"another film is made anew instead", false, func(j *job) {
			k := j.other(-later, "录一段招聘视频", "ffmpeg -f gdigrab -i desktop 成片/招聘.mp4", "在 `成片/招聘.mp4`。")
			k.made(thing{`成片\招聘.mp4`, 30, 9})
			usual(j, handedOver)
			j.next(later, "视频结尾太突然", "ffmpeg -i b.mp4 成片/招聘.mp4", "招聘那条好了：`成片/招聘.mp4`。")
			at := j.began.Add(9 * time.Second)
			if err := os.Chtimes(j.path(`成片\招聘.mp4`), at, at); err != nil {
				j.t.Fatal(err)
			}
		}},
		{"programs are looked for in there", false, func(j *job) { usual(j, handedOver); j.t.Setenv("PATH", j.path(`temp\takes`)) }},
		{"each take is asked for as well", false, func(j *job) {
			j.lines = nil
			j.ask("录六段操作，每段单独也要一份，再合成一条")
			usual(j, handedOver)
		}},
		{"nobody can tell, the line is so long", false, func(j *job) {
			usual(j, handedOver+"\n原始录像在 `temp/takes`。\n"+strings.Repeat("说明", 8000))
		}},
		{"a helper is told to keep them", true, func(j *job) {
			usual(j, handedOver)
			k := &job{t: j.t, root: j.root, from: j.root, began: j.began.Add(later), agent: j.agent}
			k.ask("检查一遍页面，keep the clips")
			k.end("查完了。")
			s := k.sessions()[0]
			to := filepath.Join(filepath.Dir(s.Path), "agent-1.jsonl")
			if err := os.Rename(s.Path, to); err != nil {
				j.t.Fatal(err)
			}
			s.Path = to
			j.more = append(j.more, s)
		}},
	})
}

// Other rules may know the folder already.
func TestTakesOtherRulesKnow(t *testing.T) {
	j := ago(t, 6, "录一段演示视频")
	usual(j, handedOver)
	if found := j.find(0, func(p string) bool { return strings.HasPrefix(p, j.path("temp")) }); len(found) > 0 {
		t.Error(found)
	}
}

// wrote is a file the agent writes by hand.
func (j *job) wrote(name, text string) {
	j.made(thing{name, 0.001, 9})
	at := j.began.Add(9 * time.Second)
	if err := os.WriteFile(j.path(name), []byte(text), 0600); err != nil {
		j.t.Fatal(err)
	}
	if err := os.Chtimes(j.path(name), at, at); err != nil {
		j.t.Fatal(err)
	}
	j.line(9*time.Second, map[string]any{"type": "assistant", "cwd": j.from, "message": map[string]any{"stop_reason": "tool_use", "content": []any{map[string]any{"type": "tool_use", "name": "Write", "id": "w" + name, "input": map[string]any{"file_path": j.path(name), "content": text}}}}})
}

// What the user says of a film tells whether it is done. Most of these name
// neither the film nor the takes.
func TestTheFilmIsDone(t *testing.T) {
	for said, done := range map[string]bool{
		"可以，谢谢":              true,
		"都不错，就这样":            true,
		"嗯嗯 收工":              true,
		"已经发到 B 站了，大家都说不错":   true,
		"Perfect, ship it.":  true,
		"Cool, uploaded it.": true,
		"":                   true,

		"声音对不上，重新弄一下":                                                          false,
		"不行，太赶了，重做一版":                                                          false,
		"配乐换一个，这个不好听":                                                          false,
		"可以，结尾加个二维码":                                                           false,
		"还行，先给客户看看，有意见再改":                                                      false,
		"先这样，等老板看过再说":                                                          false,
		"缺了付款那一步":                                                              false,
		"聲音對不上，重新弄一下":                                                          false,
		"我发给运营了，等他们反馈":                                                         false,
		"Make it slower and redo the ending":                                   false,
		"Can you add captions?":                                                false,
		"the ending feels abrupt":                                              false,
		"Love it. I'll need the uncut versions for the workshop in March too.": false,
		"整体方向是对的，下面几点麻烦处理一下。" + strings.Repeat("第一，开头太长，两秒以内就过去；第二，配乐太响。", 15): false,
		"素材不用保留": false, // nobody is heard saying that something may go
	} {
		t.Run(said, func(t *testing.T) { // each frees what it takes on the disk
			j := ago(t, 6, "录一段演示视频")
			usual(j, handedOver)
			if done && said != "" {
				j.next(time.Hour, said, "", "不客气。")
			} else if said != "" {
				j.next(time.Hour, said, "", "好的。") // which tells nothing
			}
			found := j.find(0, nil)
			if got := len(found) > 0 && !slices.Contains(found[0].Signs, "asked") && !slices.Contains(found[0].Signs, "unclear"); got != done {
				t.Errorf("done %v: %v", got, found)
			}
		})
	}
}

// Other work after it says nothing of the film, unless the agent goes back to it.
func TestOtherWorkAfterAFilm(t *testing.T) {
	for run, done := range map[string]bool{"npm run build": true, "ffprobe 成片/演示.mp4": false, "ffprobe temp/takes/01.mp4": false} {
		j := ago(t, 6, "录一段演示视频")
		usual(j, handedOver)
		j.next(time.Hour, "接下来把首页的按钮改成蓝色", run, "改好了。")
		if got := len(j.find(0, nil)) > 0; got != done {
			t.Errorf("%s: listed %v", run, got)
		}
	}
	// A new job of many words is about how to record the next one.
	j := ago(t, 6, "录一段演示视频")
	usual(j, handedOver)
	j.next(later, "录像清单第二版。\n"+strings.Repeat("每段录像 60 帧，画面底部显示按键，原始录像都要保留。\n", 60), "", "好的。")
	if len(j.find(0, nil)) == 0 {
		t.Error("a new job counts as a word on the old one")
	}
}

// The user comes back to the film in a new session, or speaks of others there.
func TestAWordInAnotherSession(t *testing.T) {
	for said, done := range map[string]bool{
		"上次那个演示视频节奏太慢，想重新剪一版，你先说说怎么改":               false,
		"演示视频要出个英文版，旁白我下周给你":                        false,
		"I want to recut the demo video next month": false,
		"把首页的按钮改成蓝色":                                true,
		"演示视频的旁白我下周给你":                              false,
		"原始素材不用保留了":                                 true,
		"录制用 720p 就行":                               true, // of a film of their own
		"我来讲课，你录屏":                                  true,
		"原始录像都留着":                                   false, // of whatever there is
	} {
		t.Run(said, func(t *testing.T) { // each frees what it takes on the disk
			j := ago(t, 6, "录一段演示视频")
			usual(j, handedOver)
			j.other(3*later, said, "", "好的。")
			if got := len(j.find(0, nil, j.more...)) > 0; got != done {
				t.Errorf("listed %v", got)
			}
		})
	}
	// "A first version" is said of a film of another session.
	j := ago(t, 6, "录一段演示视频")
	usual(j, handedOver)
	j.other(0, "写一份方案", "", "初稿写好了。")
	if len(j.find(0, nil, j.more...)) == 0 {
		t.Error("what another agent says of its own work counts")
	}
}

// What Codex tells the agent of the computer is not what the user says.
func TestTheStateOfTheComputer(t *testing.T) {
	for in, want := range map[string]string{
		"<environment_context>\n  <cwd>j:\\film</cwd>\n  <shell>powershell</shell>\n</environment_context>": "",
		"<environment_context>\n  <cwd>j:\\film</cwd>\n</environment_context>\n录一段":                         "录一段",
		"<environment_context>\n  <cwd>j:\\film</cwd>\n":                                                    "<environment_context>\n  <cwd>j:\\film</cwd>",
		"<b>录一段</b>": "<b>录一段</b>",
	} {
		if got := strings.TrimSpace(typed(in)); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}

}
