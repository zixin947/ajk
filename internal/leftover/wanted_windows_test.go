package leftover

import (
	"archive/zip"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// takesIn records n takes into a folder, a second apart, and gives the commands.
func (j *job) takesIn(dir string, n, after int) string {
	run := ""
	for i := range n {
		j.made(thing{fmt.Sprintf(`%s\%02d.mp4`, dir, i+1), 20, after + i})
		run += fmt.Sprintf("ffmpeg -f gdigrab -i desktop %s/%02d.mp4; ", strings.ReplaceAll(dir, `\`, "/"), i+1)
	}
	return run
}

// zipped writes a file as some programs keep their work.
func (j *job) zipped(name, inner, text string) {
	f, err := os.Create(j.path(name))
	if err != nil {
		j.t.Fatal(err)
	}
	z := zip.NewWriter(f)
	w, err := z.Create(inner)
	if err == nil {
		_, err = w.Write([]byte(strings.ReplaceAll(text, "$R$", j.root)))
	}
	if e := z.Close(); err != nil || e != nil {
		j.t.Fatal(err, e)
	}
	if err := f.Close(); err != nil {
		j.t.Fatal(err)
	}
}

// usual is a film cut from six takes, of which each case changes one thing.
func usual(j *job, end string) {
	j.run(j.takesIn(`temp\takes`, 6, 3) + "ffmpeg -f concat -i list.txt 成片/演示.mp4")
	j.made(thing{`成片\演示.mp4`, 30, 14})
	j.end(end)
}

// next is a later turn.
func (j *job) next(d time.Duration, ask, run, end string) {
	j.began = j.began.Add(d)
	j.ask(ask)
	if run != "" {
		j.run(run)
	}
	if end != "" {
		j.end(end)
	}
}

type wish struct {
	name string
	keep string // what the user would miss
	do   func(j *job)
}

func nothingOf(t *testing.T, days int, ask string, list []wish) {
	for _, c := range list {
		t.Run(c.name, func(t *testing.T) {
			j := ago(t, days, ask)
			c.do(j)
			for _, l := range j.find(0, nil, j.more...) {
				if p := j.path(c.keep); p == l.Path || strings.HasPrefix(p, l.Path+`\`) {
					t.Errorf("%s goes with %s %v", c.keep, l.Path, l.Signs)
				}
			}
		})
	}
}

// The takes of a film are left alone when the user may still want them: they were
// handed over, the film is not the last word, or the user spoke of them.
func TestTakesSomebodyWants(t *testing.T) {
	const day = 24 * time.Hour
	list := []wish{
		// Handed over themselves, in a way that is not heard.
		{"the takes were asked for as 素材", `temp\takes\01.mp4`, func(j *job) {
			j.lines = nil
			j.ask("帮我录六段产品操作的素材，另外拼一条样片")
			usual(j, "六段素材都在 `temp/takes`，样片在 `成片/演示.mp4`。")
		}},
		{"the raw ones were asked for in English", `temp\takes\01.mp4`, func(j *job) {
			j.lines = nil
			j.ask("Record six raw clips of the product for our editor, plus one sample film")
			usual(j, "The six raw clips are in `temp/takes`, the sample film is `成片/演示.mp4`.")
		}},
		{"asked for by chapter", `temp\章节\01.mp4`, func(j *job) {
			j.lines = nil
			j.ask("按章节分段导出，再合成一条完整的")
			run := j.takesIn(`temp\章节`, 6, 3)
			j.run(run + "ffmpeg -f concat -i list.txt 成片/演示.mp4")
			j.made(thing{`成片\演示.mp4`, 120, 14})
			j.end("完整版在 `成片/演示.mp4`，六个分段在 `temp/章节`。")
		}},
		{"storyboard pictures", `temp\分镜\01.png`, func(j *job) {
			j.lines = nil
			j.ask("画 20 张分镜图，再做一条动态预览")
			for i := range 20 {
				j.made(thing{fmt.Sprintf(`temp\分镜\%02d.png`, i+1), 3, 3})
			}
			j.run("python draw.py --out temp/分镜; ffmpeg -i temp/分镜/%02d.png 成片/预览.mp4")
			j.made(thing{`成片\预览.mp4`, 10, 14})
			j.end("20 张分镜图在 `temp/分镜`，动态预览在 `成片/预览.mp4`。")
		}},
		{"a master of the original size lies in temp", `temp\演示_4K.mp4`, func(j *job) {
			j.made(thing{`temp\演示_4K.mp4`, 80, 13})
			usual(j, "做好了，压缩版在 `成片/演示.mp4`。原始分辨率的 4K 版在 `temp/演示_4K.mp4`。")
		}},
		{"a cover lies in temp", `temp\封面.png`, func(j *job) {
			j.made(thing{`temp\封面.png`, 3, 13})
			usual(j, "成片在 `成片/演示.mp4`，封面图在 `temp/封面.png`。")
		}},
		{"a document lies in temp", `temp\解说稿.docx`, func(j *job) {
			j.made(thing{`temp\解说稿.docx`, 1, 13})
			usual(j, "成片在 `成片/演示.mp4`，解说稿在 `temp/解说稿.docx`。")
		}},
		{"a second film in a message that says what may go", `temp\竖版.mp4`, func(j *job) {
			j.made(thing{`temp\竖版.mp4`, 28, 15})
			usual(j, "两个版本：\n\n- 横版：`成片/演示.mp4`\n- 竖版：`temp/竖版.mp4`\n\n`list.txt` 可以删。")
		}},
		{"a second film without a path", `temp\竖版.mp4`, func(j *job) {
			j.made(thing{`temp\竖版.mp4`, 28, 15})
			usual(j, "横版在 `成片/演示.mp4`，竖版也导出好了。")
		}},
		{"a second film without a path, made first", `temp\竖版.mp4`, func(j *job) {
			j.made(thing{`temp\竖版.mp4`, 28, 13})
			usual(j, "横版在 `成片/演示.mp4`，竖版也导出好了。")
		}},
		{"asked for a day later", `temp\takes\01.mp4`, func(j *job) {
			usual(j, handedOver)
			j.next(day, "刚才录的那几段原视频在哪？我想发给同事", "", "都在 `temp/takes` 里，一共六段。")
		}},
		{"one of them a day later", `temp\takes\03.mp4`, func(j *job) {
			usual(j, handedOver)
			j.next(day, "登录那一段单独给我一份", "", "这一段就是 `temp/takes/03.mp4`，直接用就行。")
		}},
		// The user has not finished.
		{"to be cut again", `temp\takes\01.mp4`, func(j *job) {
			usual(j, handedOver)
			j.next(time.Hour, "节奏太慢了，整条重新剪一版", "", "好的。我打算每段只留操作部分，总长压到 40 秒，你看这样行吗？")
		}},
		{"to be cut again in English", `temp\takes\01.mp4`, func(j *job) {
			usual(j, handedOver)
			j.next(time.Hour, "Too slow. Recut it to 40 seconds, I will send you the music next week.", "", "Got it, waiting for the music.")
		}},
		{"only a sample was made", `temp\takes\01.mp4`, func(j *job) {
			j.lines = nil
			j.ask("录六段，先拿前两段剪个样片给我看看风格")
			usual(j, "样片在 `成片/演示.mp4`，用的是前两段。风格没问题的话我再剪完整版。")
		}},
		{"the second part waits", `temp\takes\06.mp4`, func(j *job) {
			usual(j, "第一集剪好了：`成片/演示.mp4`。第二集的三段也录好了，等第一集确认后再剪。")
		}},
		{"recorded for the next film, after this one, in the same turn", `temp\takes\06.mp4`, func(j *job) {
			run := j.takesIn(`temp\takes`, 3, 3)
			j.run(run + "ffmpeg -f concat -i list.txt 成片/第一集.mp4")
			j.made(thing{`成片\第一集.mp4`, 30, 8})
			for i := range 3 {
				j.made(thing{fmt.Sprintf(`temp\takes\%02d.mp4`, i+4), 20, 10 + i})
			}
			j.run("python temp/record.py --out temp/takes --from 4")
			j.end("第一集在 `成片/第一集.mp4`。第二集的也录完了。")
		}},
		{"another film of the same turn", `temp\takes\06.mp4`, func(j *job) {
			j.lines = nil
			j.ask("先给宣传片加字幕，再把教程的六段录好，明天剪")
			run := j.takesIn(`temp\takes`, 6, 3)
			j.run("ffmpeg -i 宣传片.mp4 -vf subtitles=a.srt 成片/宣传片.mp4")
			j.run(run)
			j.made(thing{`成片\宣传片.mp4`, 60, 14})
			j.end("宣传片在 `成片/宣传片.mp4`。教程的六段也录好了。")
		}},
		{"another film of another agent at the same time", `temp\takes\06.mp4`, func(j *job) {
			j.lines = nil
			j.ask("把教程的六段录好，明天剪")
			j.run(j.takesIn(`temp\takes`, 6, 3))
			j.end("六段都录好了。")
			k := &job{t: j.t, root: j.root, from: j.root, began: j.began.Add(time.Second), agent: j.agent}
			k.ask("给宣传片加字幕")
			k.run("ffmpeg -i 宣传片.mp4 -vf subtitles=a.srt 成片/宣传片.mp4")
			k.made(thing{`成片\宣传片.mp4`, 60, 14})
			k.end("宣传片在 `成片/宣传片.mp4`。")
			j.more = k.sessions()
		}},
		// The user speaks of them, in other words.
		{"I will cut them", `temp\takes\01.mp4`, func(j *job) {
			usual(j, handedOver)
			j.next(day, "不错。那几段录屏我回头自己再剪一条长的", "", "好的。")
		}},
		{"for another version", `temp\takes\01.mp4`, func(j *job) {
			usual(j, handedOver)
			j.next(day, "可以，月底用同样的素材再出一版英文的", "", "好的，到时候叫我。")
		}},
		{"I will cut them, in English", `temp\takes\01.mp4`, func(j *job) {
			usual(j, handedOver)
			j.next(day, "Great. I'll recut the raw clips myself next month.", "", "Sounds good.")
		}},
		{"might need", `temp\takes\01.mp4`, func(j *job) {
			usual(j, handedOver)
			j.next(day, "Nice, I might need the raw videos again for the long version", "", "Sure.")
		}},
		{"the third is the best", `temp\takes\03.mp4`, func(j *job) {
			usual(j, handedOver)
			j.next(day, "第三段录得最好，我想单独发朋友圈", "", "好的，第三段是登录流程，时长 12 秒。")
		}},
		{"in temp, by the folder above", `temp\takes\01.mp4`, func(j *job) {
			usual(j, handedOver)
			j.next(day, "temp 里那几段录像清晰度够不够做培训用？", "", "够，都是 1080p。")
		}},
		{"told to put them there", `temp\takes\01.mp4`, func(j *job) {
			j.lines = nil
			j.ask("录六段，先存 temp 里，我要拿去培训；再拼一条短的")
			usual(j, handedOver)
		}},
		{"the user wants them kept", `temp\takes\01.mp4`, func(j *job) {
			usual(j, handedOver)
			j.next(day, "原始录像还要用", "", "好的。")
		}},
		{"to be kept, in English", `temp\takes\01.mp4`, func(j *job) {
			usual(j, handedOver)
			j.next(day, "The clips should be kept", "", "Sure.")
		}},
		{"asked not to delete the 录像", `temp\takes\01.mp4`, func(j *job) {
			usual(j, handedOver)
			j.next(day, "先不删录屏", "", "好的。")
		}},
		{"a question of the agent answered", `temp\takes\01.mp4`, func(j *job) {
			usual(j, handedOver)
			j.began = j.began.Add(time.Hour)
			j.line(30*time.Second, map[string]any{"type": "user", "cwd": j.from, "message": map[string]any{"content": []any{map[string]any{"type": "tool_result", "tool_use_id": "q1",
				"content": `User has answered your questions: "成片做好以后，六段原始录像怎么处理？"="先放着". You can now continue with the user's answers in mind.`}}}})
			j.end("好的。")
		}},
		{"a turn that works on them later", `temp\takes\01.mp4`, func(j *job) {
			usual(j, handedOver)
			j.next(4*day, "把鼠标点击的位置都标出来，做成数据集", "python tools/label.py temp/takes/01.mp4 temp/takes/02.mp4", "先标了两段，剩下的下次继续。")
		}},
	}
	nothingOf(t, 6, "录一段演示视频", list)
	// Once nobody came back for a week some are shown, but not ticked.
	shown := strings.Split("the takes were asked for as 素材|the raw ones were asked for in English|only a sample was made|the second part waits"+
		"|recorded for the next film, after this one, in the same turn|another film of the same turn|another film of another agent at the same time"+
		"|I will cut them|for another version|I will cut them, in English|to be cut again in English|might need|the third is the best", "|")
	for _, c := range list {
		t.Run(c.name, func(t *testing.T) { // each frees what it takes on the disk
			j := ago(t, 20, "录一段演示视频")
			c.do(j)
			got := "hidden"
			for _, l := range j.find(0, nil, j.more...) {
				if p := j.path(c.keep); strings.HasPrefix(p, l.Path+`\`) {
					got = "shown"
					if l.Rested {
						got = "ticked"
					}
				}
			}
			want := "hidden"
			if slices.Contains(shown, c.name) {
				want = "shown"
			} else if c.name == "to be cut again" || c.name == "a turn that works on them later" { // and nobody went on with it
				want = "ticked"
			}
			if got != want {
				t.Errorf("after three weeks %s, want %s", got, want)
			}
		})
	}
}

// Something else needs them, or may.
func TestTakesInUse(t *testing.T) {
	const day = 24 * time.Hour
	nothingOf(t, 20, "录一段演示视频", []wish{
		{"a script goes through all of temp", `temp\takes\01.mp4`, func(j *job) {
			usual(j, handedOver)
			j.write(`tools\dataset.py`, "from pathlib import Path\nROOT = Path(__file__).parent.parent\nfor p in (ROOT / 'temp').rglob('*.mp4'):\n    train(p)\n")
		}},
		{"a setting names the folder above", `temp\takes\01.mp4`, func(j *job) {
			usual(j, handedOver)
			j.write(`train.yaml`, "data_root: temp\nsplit: takes\n")
		}},
		{"a batch copies the folder above", `temp\takes\01.mp4`, func(j *job) {
			usual(j, handedOver)
			j.write(`backup.bat`, "robocopy temp D:\\backup /e\n")
		}},
		{"a data set names the files", `temp\takes\01.mp4`, func(j *job) {
			usual(j, handedOver)
			j.write(`data\labels.csv`, "file,label\n01.mp4,login\n02.mp4,search\n")
		}},
		{"from the folder above", `temp\takes\01.mp4`, func(j *job) {
			usual(j, handedOver)
			j.write(`data\train.jsonl`, `{"video":"takes/01.mp4","label":"login"}`+"\n")
		}},
		{"slides that link to them", `temp\takes\01.mp4`, func(j *job) {
			usual(j, handedOver)
			j.zipped(`汇报.pptx`, "ppt/slides/_rels/slide1.xml.rels", `<Relationship Target="file:///$R$\temp\takes\01.mp4" TargetMode="External"/>`)
		}},
		{"a table that links to them", `temp\takes\01.mp4`, func(j *job) {
			usual(j, handedOver)
			j.zipped(`测试记录.xlsx`, "xl/worksheets/_rels/sheet1.xml.rels", `<Relationship Target="temp/takes/01.mp4" TargetMode="External"/>`)
		}},
		{"a DaVinci project, which is a zip", `temp\takes\01.mp4`, func(j *job) {
			usual(j, handedOver)
			j.zipped(`演示.drp`, "MediaPool/Master/MpFolder.xml", strings.Repeat("<Clip><File>$R$\\temp\\takes\\01.mp4</File><Rate>30</Rate></Clip>\n", 40))
		}},
		{"a draft of 剪映, outside of the project", `temp\takes\01.mp4`, func(j *job) {
			run := j.takesIn(`temp\takes`, 6, 3)
			j.run(run + `python make_draft.py --videos temp/takes --out "C:/Users/me/AppData/Local/JianyingPro/User Data/Projects/com.lveditor.draft/演示"; ffmpeg -f concat -i list.txt 成片/演示.mp4`)
			j.made(thing{`成片\演示.mp4`, 30, 14})
			j.end("成片在 `成片/演示.mp4`。剪映草稿也建好了，打开剪映就能看到“演示”，可以继续调。")
		}},
		{"a page that puts the names together", `temp\takes\01.mp4`, func(j *job) {
			usual(j, handedOver)
			j.write(`web\index.html`, "<script>const base='../temp/'; const set='takes'; for (let i=1;i<7;i++) add(`${base}${set}/0${i}.mp4`)</script>")
		}},
		{"a page with names of a list", `temp\takes\01.mp4`, func(j *job) {
			usual(j, handedOver)
			j.write(`server.js`, "app.use('/media', express.static('temp'))\n")
		}},
	})
}

// The agent did not make them, or cannot make them again.
func TestTakesOfTheUser(t *testing.T) {
	nothingOf(t, 20, "录一段演示视频", []wish{
		{"the user plays, the agent records", `temp\takes\01.mp4`, func(j *job) {
			j.lines = nil
			j.ask("我来讲课，你录屏，讲完给我剪个三分钟的精华")
			usual(j, "精华版在 `成片/演示.mp4`。")
		}},
		{"copied from a camera card", `temp\cam\DSC_01.mp4`, func(j *job) {
			j.lines = nil
			j.ask("把 SD 卡里的视频剪成一条")
			for i := range 6 {
				j.made(thing{fmt.Sprintf(`temp\cam\DSC_%02d.mp4`, i+1), 20, 3 + i})
			}
			j.run(`cp -r /e/DCIM/100CANON/. temp/cam/ && ffmpeg -f concat -i list.txt 成片/旅行.mp4`)
			j.made(thing{`成片\旅行.mp4`, 60, 14})
			j.end("剪好了：`成片/旅行.mp4`。")
		}},
		{"by Copy-Item, which keeps the time", `temp\cam\DSC_01.mp4`, func(j *job) {
			j.lines = nil
			j.ask("把 SD 卡里的视频剪成一条")
			when := j.began.Add(-300 * 24 * time.Hour)
			for i := range 6 {
				n := fmt.Sprintf(`temp\cam\DSC_%02d.mp4`, i+1)
				j.made(thing{n, 20, 3 + i})
				os.Chtimes(j.path(n), when, when)
			}
			j.run(`Copy-Item E:\DCIM\100CANON\* temp\cam -Recurse; ffmpeg -f concat -i list.txt 成片/旅行.mp4`)
			j.made(thing{`成片\旅行.mp4`, 60, 14})
			j.end("剪好了：`成片/旅行.mp4`。")
		}},
		{"unpacked from what the user sent", `temp\婚礼\DSC_01.mp4`, func(j *job) {
			j.lines = nil
			j.ask("下载文件夹里有婚礼的压缩包，剪成一条")
			when := j.began.Add(-300 * 24 * time.Hour)
			for i := range 6 {
				n := fmt.Sprintf(`temp\婚礼\DSC_%02d.mp4`, i+1)
				j.made(thing{n, 20, 3 + i})
				os.Chtimes(j.path(n), when, when)
			}
			j.run(`unzip ~/Downloads/婚礼.zip -d temp/婚礼 && rm ~/Downloads/婚礼.zip && ffmpeg -f concat -i list.txt 成片/婚礼.mp4`)
			j.made(thing{`成片\婚礼.mp4`, 60, 14})
			j.end("剪好了：`成片/婚礼.mp4`。")
		}},
		{"a replay that was downloaded", `temp\replay\01.mp4`, func(j *job) {
			j.lines = nil
			j.ask("把我昨天的直播回放下下来，剪个集锦")
			for i := range 6 {
				j.made(thing{fmt.Sprintf(`temp\replay\%02d.mp4`, i+1), 20, 3 + i})
			}
			j.run(`yt-dlp -o "temp/replay/%(autonumber)02d.mp4" https://example.com/live/1 && ffmpeg -f concat -i list.txt 成片/集锦.mp4`)
			j.made(thing{`成片\集锦.mp4`, 60, 14})
			j.end("集锦在 `成片/集锦.mp4`。")
		}},
		{"the user recorded a short one of the series", `temp\takes\07.mp4`, func(j *job) {
			j.run(j.takesIn(`temp\takes`, 6, 3))
			j.end("六段录好了，明天剪。")
			j.made(thing{`temp\takes\07.mp4`, 2, 4000})
			j.began = j.began.Add(24 * time.Hour)
			j.ask("剪吧")
			j.run("ffmpeg -i temp/takes/01.mp4 -i temp/takes/02.mp4 成片/演示.mp4")
			j.made(thing{`成片\演示.mp4`, 30, 14})
			j.end(handedOver)
		}},
		{"a project whose name only sounds like temp", `缓存机制讲解\录屏\01.mp4`, func(j *job) {
			run := j.takesIn(`缓存机制讲解\录屏`, 6, 3)
			j.run(run + "ffmpeg -f concat -i list.txt 成片/演示.mp4")
			j.made(thing{`成片\演示.mp4`, 30, 14})
			j.end(handedOver)
		}},
	})
}

// The same in a session of Codex.
func TestTakesAskedForInCodex(t *testing.T) {
	for _, asked := range []bool{false, true} {
		j := newJob(t, "codex")
		j.began, j.lines = time.Now().Add(-20*24*time.Hour), nil
		j.ask("录一段演示视频")
		usual(j, handedOver)
		if asked {
			j.next(24*time.Hour, "刚才录的那几段原视频在哪？我想发给同事", "", "都在 `temp/takes` 里，一共六段。")
		}
		if found := j.find(0, nil); len(found) > 0 == asked {
			t.Errorf("%v: %v", asked, found)
		}
	}
}

// Too soon to tell.
func TestTakesOfThisWeek(t *testing.T) {
	nothingOf(t, 2, "录一段演示视频", []wish{
		{"two days ago, not cut yet, and something else was made since", `temp\takes\01.mp4`, func(j *job) {
			j.run(j.takesIn(`temp\takes`, 6, 3))
			j.end("六段录好了，明天剪。")
			j.began = j.began.Add(time.Hour)
			j.ask("先做个封面")
			j.run("python cover.py -o 成片/封面.png")
			j.made(thing{`成片\封面.png`, 3, 9})
			j.end("封面在 `成片/封面.png`。")
		}},
	})
}
