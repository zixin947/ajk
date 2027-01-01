package leftover

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/testenv"
)

func TestWordsInAName(t *testing.T) {
	testenv.Home(t)
	for name, want := range map[string]string{
		"缴费录制":            "[录制 缴费] [缴费]",
		"缴费怎么用":           "[怎么用 缴费] [缴费]",
		"booking-footage": "[booking footage] [booking]",
		"演示":              "[演示] []",
		"01排队":            "[排队] [排队]",
		"32-05":           "[] []",
		"ui_v2":           "[] []",
		"map_view2":       "[map view] [view]",
	} {
		if all, about := wordsIn(name); fmt.Sprint(all, " ", about) != want {
			t.Errorf("%s: %v %v, want %s", name, all, about, want)
		}
	}
}

// Of two films, only the one the user speaks of is not left alone. Where that is
// in doubt, it is this one.
func TestWhichFilmTheyMean(t *testing.T) {
	testenv.Home(t)
	const mine, second, fresh, both, looked = 1, 2, 3, 4, 6 // the conversations: of this film, of the other one, of none, of both, and one that only looked at the other
	say := func(by int, days int64, text string) func(p *plot) {
		return func(p *plot) {
			w := p.said(by, p.at(days, 0))
			w.text = text
			p.say(w)
		}
	}
	// tells names some places at the time the message was sent, or some time after.
	tells := func(v voice, paths string, by int, after int64) func(p *plot) {
		return func(p *plot) {
			for _, path := range strings.Fields(paths) {
				n := p.top.down(path)
				n.said = append(n.said, mention{voice: v, session: by, at: p.at(1, 50) + after})
			}
		}
	}
	for _, c := range []struct {
		name  string
		by    int
		w     remark
		do    func(p *plot)
		want  bool
		later bool
	}{
		{"by the name of the other one", both, remark{text: "缴费那条结尾太急"}, nil, true, false},
		{"in a new conversation", fresh, remark{text: "缴费那条结尾太急"}, nil, true, false},
		{"to the agent that made no other", mine, remark{text: "缴费那条结尾太急"}, nil, false, false},
		{"only the word", fresh, remark{text: "缴费停得太久"}, nil, false, false},
		{"a part of a film", fresh, remark{text: "缴费那段停得太久"}, nil, false, false},
		{"the film is of something else", fresh, remark{text: "缴费改好以后，片子里补一段"}, nil, false, false},
		{"by its own name", fresh, remark{text: "排队那条结尾太急，缴费那条没事"}, nil, false, false},
		{"by part of its own name", fresh, remark{text: "排队时看缴费那条"}, func(p *plot) { p.film.name = "门诊排队叫号屏.mp4" }, false, false},
		{"by the name of the folder above", fresh, remark{text: "排队时看缴费那条"}, func(p *plot) { p.film.name, p.takes.parent.name = "门诊演示.mp4", "temp 排队" }, false, false},
		{"by the name of a take", fresh, remark{text: "缴费那条前面的取号太慢"}, func(p *plot) { p.put("temp/takes/取号.mp4", 50e6, p.at(0, 4)) }, false, false},
		{"like the other one", fresh, remark{text: "开头改成跟缴费那条一个样子"}, nil, false, false},
		{"both of them", fresh, remark{text: "缴费那条结尾太急，另一条也是"}, nil, false, false},
		{"nobody knows what this one is about", fresh, remark{text: "缴费那条结尾太急"}, func(p *plot) { p.film.name = "演示.mp4" }, false, false},
		{"the other one is not there yet", fresh, remark{text: "缴费那条结尾太急"}, func(p *plot) {
			p.top.down("temp/other").first = p.at(9, 0)
		}, false, false},
		{"the user called this one so as well", fresh, remark{text: "缴费那条结尾太急"}, say(mine, 0, "给缴费窗口录一条"), false, false},
		{"another one did", fresh, remark{text: "缴费那条结尾太急"}, say(2, 0, "给缴费窗口录一条"), true, false},
		{"the user did so later", fresh, remark{text: "缴费那条结尾太急"}, say(mine, 2, "缴费窗口怎么走"), true, false},
		{"the user spoke of that before this one", fresh, remark{text: "缴费那条结尾太急"}, func(p *plot) {
			w := p.said(mine, p.at(0, -60))
			w.text = "缴费窗口怎么走"
			p.say(w)
		}, true, false},
		{"the project is called like the other one", fresh, remark{text: "缴费那条结尾太急"}, func(p *plot) { p.top.name = "缴费大厅" }, true, false},
		{"two letters of an English name mean nothing", fresh, remark{text: "缴费那条 question"}, func(p *plot) { p.film.name = "queue.mp4" }, true, false},
		{"an English name does", fresh, remark{text: "缴费那条, then the queue"}, func(p *plot) { p.film.name = "queue.mp4" }, false, false},
		{"the other one has an English name", fresh, remark{text: "the order video drags"}, func(p *plot) { p.top.down("temp/other").name = "order" }, true, false},
		{"which comes first", fresh, remark{text: "order video drags"}, func(p *plot) { p.top.down("temp/other").name = "order" }, true, false},
		{"which is part of another word", fresh, remark{text: "the border video, reorder video"}, func(p *plot) { p.top.down("temp/other").name = "order" }, false, false},
		{"and goes on as one", fresh, remark{text: "the orders video"}, func(p *plot) { p.top.down("temp/other").name = "order" }, false, false},
		{"the second time it is a film", fresh, remark{text: "缴费改了，缴费那条没改"}, nil, true, false},

		{"the takes of it", fresh, remark{text: "对了，缴费你录的那几段给我供着", raw: true}, nil, true, false},
		{"the film of it, to stay", fresh, remark{text: "缴费那条先留着", keeps: true}, nil, true, false},
		{"to stay", fresh, remark{text: "缴费那条的录屏别删", spares: true}, nil, true, false},
		{"to stay, with something else for that film", fresh, remark{text: "录屏别删 缴费那条要来看", spares: true}, nil, false, false},
		{"and no word for the takes", fresh, remark{text: "先别删 缴费那条要来看", keeps: true}, nil, false, false},
		{"it wants something of this one", fresh, remark{text: "缴费那条缺个大厅，视频里头有"}, nil, false, false},
		{"it wants some of these takes", fresh, remark{text: "缴费那条缺个大厅，素材里头有"}, nil, false, false},
		{"it borrows from this one", fresh, remark{text: "缴费那条缺个大厅，从这儿借"}, nil, false, false},
		{"after other words", fresh, remark{text: "先看缴费那条"}, nil, true, false},
		{"the takes of it, with something to stay before that", fresh, remark{text: "先别删 缴费那条录屏要来看", keeps: true}, nil, false, false},
		{"twice", fresh, remark{text: "缴费那条太快，缴费那个视频里的字也小"}, nil, true, false},
		{"until something about the other one", fresh, remark{text: "录屏别删，缴费那条上线再说", spares: true}, nil, false, false},
		{"the same, with a word for that alone", fresh, remark{text: "先留着，缴费那条上线再说", keeps: true}, nil, false, false},
		{"the same, and they only spoke of them", fresh, remark{text: "录屏还在吧，缴费那条上线再说", raw: true}, nil, false, false},

		// The agent tells which one it was about, where nobody knows what the user said.
		{"it says where the other one is", fresh, remark{unread: true, text: "在 temp/other。"}, tells(told, "temp/other", fresh, 0), true, false},
		{"and it names this one as well", fresh, remark{unread: true, text: "在 temp/other。排队那条等你看完。"}, tells(told, "temp/other", fresh, 0), false, false},
		{"when it hands that over", fresh, remark{unread: true, text: "在 temp/other。"}, tells(final, "temp/other", fresh, 0), true, false},
		{"a command names it", fresh, remark{unread: true, text: "好了。"}, tells(command, "temp/other", fresh, 0), false, false},
		{"another one says so", fresh, remark{unread: true, text: "好了。"}, tells(final, "temp/other", 9, 0), false, false},
		{"it said so the day before", fresh, remark{unread: true, text: "好了。"}, tells(final, "temp/other", fresh, -day), false, false},
		{"it says where both are", fresh, remark{unread: true, text: "在 temp。"}, tells(final, "temp/other temp/takes", fresh, 0), false, false},
		{"it says where the other one is, and used the film", fresh, remark{unread: true, text: "在 temp/other。"}, func(p *plot) {
			tells(final, "temp/other", fresh, 0)(p)
			p.film.uses = append(p.film.uses, use{at: p.at(1, 50), by: fresh})
		}, false, false},
		{"and where the film is", fresh, remark{unread: true, text: "在 temp。"}, func(p *plot) {
			tells(final, "temp/other", fresh, 0)(p)
			p.film.said = append(p.film.said, mention{voice: final, session: fresh, at: p.at(1, 50)})
		}, false, false},
		{"the user says where the other one is", fresh, remark{text: "在 temp/other，开头改一下"}, tells(final, "temp/other", fresh, 0), false, false},

		{"it is what they made there", second, remark{text: "先放着，等配音"}, nil, true, false},
		{"the same, hours later", second, remark{text: "先放着，等配音"}, nil, false, true},
		{"by its name, hours later", second, remark{text: "缴费那条先放着"}, nil, true, true},
		{"and about something from before", second, remark{text: "上次那个先放着"}, nil, false, false},
		{"about the first of them", second, remark{text: "第一条讲得太赶"}, nil, false, false},
		{"and to stay", second, remark{text: "原始录屏别删", spares: true}, nil, false, false},
		{"and to be kept", second, remark{text: "先放着，等配音", keeps: true}, nil, false, false},
		{"and they spoke of the takes", second, remark{text: "先放着，等配音", raw: true}, nil, false, false},
		{"in the words the user had for this one", second, remark{text: "叫号的字太小"}, say(mine, 0, "给大厅录一条叫号的"), false, false},
		{"in those the user had later", second, remark{text: "叫号的字太小"}, say(mine, 2, "叫号的声音呢"), true, false},
		{"they only looked at the other one", looked, remark{text: "先放着，等配音"}, nil, false, false},
		{"and at this film as well", second, remark{text: "先放着，等配音"}, func(p *plot) {
			p.film.said = append(p.film.said, mention{voice: command, session: second, at: p.at(1, 9), exact: true})
		}, false, false},
		{"but only later", second, remark{text: "先放着，等配音"}, func(p *plot) {
			p.film.said = append(p.film.said, mention{voice: command, session: second, at: p.at(3, 0), exact: true})
		}, true, false},
		{"and only spoke of this film", second, remark{text: "先放着，等配音"}, func(p *plot) {
			p.film.said = append(p.film.said, mention{voice: told, session: second, at: p.at(1, 9), exact: true})
		}, true, false},
		{"they made it later", second, remark{text: "先放着，等配音"}, func(p *plot) { p.top.down("temp/other").first = p.at(9, 0) }, false, false},
		{"they made it only after that", second, remark{text: "先放着，等配音"}, func(p *plot) {
			p.top.down("temp/other").first = p.at(1, 58)
			p.turns = append(p.turns, span{from: p.at(1, 55), to: p.at(1, 59), by: second})
		}, false, false},
		{"they made both", both, remark{text: "先放着，等配音"}, nil, false, false},
		{"they worked with this film there", 5, remark{text: "先放着，等配音"}, func(p *plot) {
			p.film.said = append(p.film.said, mention{voice: command, session: 5, at: p.at(1, 0), exact: true})
		}, false, false},
		{"they looked at the folder above there", 5, remark{text: "先放着，等配音"}, func(p *plot) {
			p.put("temp/loose.mp4", 50e6, p.at(0, 1))
			p.takes.parent.said = []mention{{voice: command, session: 5, at: p.at(1, 0), exact: true}}
		}, false, false},
		{"they made none", fresh, remark{text: "先放着，等配音"}, nil, false, false},
		{"nothing was heard", second, remark{}, nil, false, false},
	} {
		p := newPlot()
		p.film.name = "排队演示.mp4"
		p.put("temp/other/1.mp4", 50e6, p.at(1, 0))
		o := p.top.down("temp/other")
		o.name = "缴费录制"
		o.said = []mention{{voice: command, session: second, at: p.at(1, 0), exact: true}, {voice: command, session: both, at: p.at(1, 0), exact: true}}
		p.takes.said = append(p.takes.said, mention{voice: command, session: both, at: p.at(0, 3), exact: true})
		for _, by := range []int{second, both, looked} {
			p.turns = append(p.turns, span{from: p.at(1, -5), to: p.at(1, 5), by: by}, span{from: p.at(1, 65), to: p.at(1, 66), by: by})
		}
		p.turns[len(p.turns)-2].from = p.at(1, 2) // this one came after it
		o.said = append(o.said, mention{voice: command, session: looked, at: p.at(1, 3), exact: true})
		if c.do != nil {
			c.do(p)
		}
		at := p.at(1, 50)
		if c.later {
			at = p.at(1, 65)
		}
		c.w.span, c.w.asks = p.said(c.by, at).span, true
		if got := p.others(p.cut(p.takes, p.films()), c.w); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

func TestWhatThereIsToMean(t *testing.T) {
	testenv.Home(t)
	p := newPlot()
	p.put("temp/shots/1.png", 50e6, p.at(0, 1))
	p.put("temp/deep/in/1.mp4", 50e6, p.at(0, 1))
	p.put("素材/1.mp4", 50e6, p.at(0, 1))
	got := []string{}
	for _, n := range p.batches() {
		got = append(got, n.path())
	}
	slices.Sort(got)
	if want := `[temp\deep\in temp\takes 成片\a.mp4]`; fmt.Sprint(got) != want {
		t.Errorf("%v, want %s", got, want)
	}
}

// The same, as an agent tells it: a clinic has a film of its queue, and later one
// of how to pay.
func TestTwoFilmsOfAProject(t *testing.T) {
	for name, c := range map[string]struct {
		queue, pay string // each on the 9th, eight days after the first film
		do         func(m month)
	}{
		"nobody says anything": {"ticked", "listed", func(m month) {}},
		"one is cut again": {"ticked", "listed", func(m month) {
			m.asked(8, "", "缴费那条再出个三十秒的", "ffmpeg -i temp/缴费录制/11.mp4 成片/缴费短.mp4", "成片/缴费短.mp4 好了。")
			m.began = m.at(8)
			m.made(thing{`成片\缴费短.mp4`, 20, 9})
		}},
		"one is to be another way": {"asked", "", func(m month) {
			m.asked(8, "", "缴费那条结尾收得太急，先改报表", "npm run build", "报表好了，片子还没动。")
		}},
		"nobody says which": {"unclear", "", func(m month) {
			m.asked(8, "", "后面再缓一缓", "", "缴费那条的开头还没动，结尾要再停几秒？")
		}},
		// "好，不动。" does not say of which, and both were made by the same agent.
		"one is to stay": {"spoken", "", func(m month) {
			m.said(8, "缴费的原始录屏别删，审计要看", "", "好，不动。")
		}},
		"this one is to stay": {"", "spoken", func(m month) {
			m.said(8, "排队的原始录屏别删，审计要看", "", "好，不动。")
		}},
		"they are to stay": {"", "", func(m month) {
			m.said(8, "原始录屏都别删，审计要看", "", "好，不动。")
		}},
	} {
		t.Run(name, func(t *testing.T) {
			m := month{newJob(t, "claudecode"), filmed(t, "claudecode").first}
			m.began, m.lines = m.at(1), nil
			m.ask("排队叫号录一条，剪到一分钟")
			m.run(m.takesIn(`temp\排队录制`, 3, 3) + "ffmpeg -f concat -i list.txt 成片/排队演示.mp4")
			m.made(thing{`成片\排队演示.mp4`, 30, 14})
			m.end("剪好了，在 `成片/排队演示.mp4`。")
			m.began = m.at(5)
			m.said(5, "再来一条缴费的", m.takesIn(`temp\缴费录制`, 2, 3)+"ffmpeg -f concat -i list.txt 成片/缴费演示.mp4", "在 `成片/缴费演示.mp4`。")
			m.made(thing{`成片\缴费演示.mp4`, 30, 9})
			c.do(m)
			got := m.seen(9)
			if got["temp/排队录制"] != c.queue || got["temp/缴费录制"] != c.pay {
				t.Errorf("%v, want %q and %q", got, c.queue, c.pay)
			}
		})
	}
}

// An agent lists what takes up room, and the user answers by the numbers.
func TestAnAnswerByNumber(t *testing.T) {
	for answer, want := range map[string]string{
		"1 和 3 删，2 别动":                               "",
		"第二个留着，别的都删":                                 "",
		"1 and 3 sure. hands off 2":                  "",
		"除了 2 都可以删":                                  "",
		"1 sure. hands off 3":                        "offered", // and no yes to 2
		"2 不行，1 删":                                   "",
		"1、3 删，2 等我看完":                               "",
		"First and third sure, hands off the second": "",
		"中间那个不可以":                                    "",
		"ok hands off 2":                             "",
		"行 2 很重要":                                    "",
		"第三个文件别丢":                                    "offered",
		"第三个文件别丢，9 号前要":                              "offered",
		"中间那个别碰":                                     "",
		"1、2 删":                                      "offered", // but it is still there
		"第二个是审计要的，留着":                                "",
		"第三个别动":                                      "offered",
		"1 删":                                        "offered",
	} {
		t.Run(answer, func(t *testing.T) { // each frees what it takes on the disk
			m := filmed(t, "claudecode")
			m.put(`dist\pack.bin`, 5)
			m.put(`coverage\all.info`, 5)
			m.talk(2, "", func(k *job) {
				k.ask("盘满了，看看这里什么最占地方")
				k.run("du -sh dist temp coverage")
				k.end("最大的几个：\n1. `dist`，320 MB，构建缓存\n2. `temp/takes`，120 MB，录屏\n3. `coverage`，14 MB，测试报告\n要删吗？")
				k.next(5*time.Minute, answer, "rm -rf dist", "删好了。")
			})
			if got := m.seen(20)["temp"]; got != want {
				t.Errorf("%q, want %q", got, want)
			}
		})
	}
}

// The same words are no answer where nobody asked.
func TestNumbersThatAreNoAnswer(t *testing.T) {
	for end, want := range map[string]string{
		"最大的几个：\n1. `dist`，320 MB\n2. `temp/takes`，120 MB":       "ticked",
		"最大的几个：\n1. `dist`，320 MB\n2. `temp/takes`，120 MB\n要删吗？": "",
	} {
		t.Run(end, func(t *testing.T) { // each frees what it takes on the disk
			m := filmed(t, "claudecode")
			m.put(`dist\pack.bin`, 5)
			m.talk(2, "", func(k *job) {
				k.ask("看看这里都有哪些文件夹")
				k.run("du -sh dist temp")
				k.end(end)
				k.next(5*time.Minute, "页面 2 不行，图标太小", "npm run build", "放大了。")
			})
			if got := m.seen(20)["temp"]; got != want {
				t.Errorf("%q, want %q", got, want)
			}
		})
	}
}

// Agents call a folder after what the film is about, and say that word for other
// things as well.
func TestAFolderCalledLikeAWord(t *testing.T) {
	const ask, film = "Film a short guide for hosts and cut it", "Film: `out/host-guide.mp4`"
	for name, c := range map[string]struct{ dir, ask, end, want string }{
		"the film is":                           {"host", ask, "Host guide is at `out/host-guide.mp4`.", "ticked"},
		"the folder is handed over":             {"host", ask, film + ", the rest is in host.", ""},
		"by its path":                           {"host", ask, film + ", and `temp/host`.", ""},
		"by a name that is no word":             {"host_2", ask, film + ", and host_2.", ""},
		"no film is named":                      {"host", ask, film + "\nThe host clips are done, see `out/notes.txt`.", ""},
		"further down, and no film is":          {"film/host", ask, film + "\nThe host clips are done.", "ticked"},
		"in a very long message":                {"host", ask, "Host guide is at `out/host-guide.mp4`." + strings.Repeat("\nok", 401), ""},
		"a picture next to it is":               {"host", ask, film + ", cover: `temp/cover.png`.", "ticked"},
		"a picture in it, on a line of its own": {"host", ask, film + "\n封面在 temp/封面.png", "ticked"},
		"the user used the word":                {"host", "Film the host page and cut it", film, "ticked"},
		"the user said to put them there":       {"host", "Film the page, put the clips in host, and cut them", film, ""},
		"the user gave it that name":            {"host", "Film a short guide, call the folder host, and cut it", film, ""},
		"in quotes":                             {"host", "录一段再剪短，文件夹就叫“host”", film, ""},
		"git passes over it":                    {"host", ask, film + "\n`temp` is ignored by git.", "ticked"},
	} {
		t.Run(name, func(t *testing.T) {
			m := month{newJob(t, "codex"), filmed(t, "codex").first}
			m.began, m.lines = m.at(1), nil
			m.ask(c.ask)
			dir := `temp\` + strings.ReplaceAll(c.dir, "/", `\`)
			m.run(m.takesIn(dir, 3, 3) + "ffmpeg -f concat -i list.txt out/host-guide.mp4")
			m.made(thing{`out\host-guide.mp4`, 30, 14}, thing{`out\notes.txt`, 0.001, 15}, thing{`temp\cover.png`, 0.05, 15}, thing{`temp\封面.png`, 0.05, 15})
			m.end(c.end)
			got := m.seen(20)
			if got["temp"]+got["temp/film"]+got["temp/"+c.dir] != c.want {
				t.Errorf("%v, want %q", got, c.want)
			}
		})
	}
}

func TestInThere(t *testing.T) {
	testenv.Home(t)
	for line, want := range map[string]bool{
		"host guide is at out/host-guide.mp4": false,
		"the clips are in host":               true,
		"all of it is under host.":            true,
		"see `host`":                          true,
		`see "host"`:                          true,
		"see host/":                           true,
		"see temp/host":                       true,
		`see temp\host`:                       true,
		"host/ has the clips":                 true,
		"host/01.mp4":                         false,
		"host/一.mp4":                          false,
		"the folder is called host":           true,
		"叫“host”":                             true,
		"**host** has them":                   true,
		"put them in host. then cut":          true,
		"call it host. then cut":              true,
		"host. then cut":                      false,
		"放在 host 里":                           true,
		"host: it is down":                    false,
		"the host folder has them":            true,
		"in hostess":                          false,
		"nothing":                             false,
	} {
		if got := inThere(line, "host"); got != want {
			t.Errorf("%s: %v", line, got)
		}
	}
}

func TestGlanced(t *testing.T) {
	testenv.Home(t)
	p := newPlot()
	p.runs = []span{{from: 100, by: 1, idle: true}, {from: 200, by: 1}, {from: 300, by: 2, idle: true}}
	for at, want := range map[int64]bool{100: true, 200: false, 300: false, 400: false} {
		if p.glanced(1, at) != want {
			t.Errorf("at %d: %v", at, !want)
		}
	}
}
