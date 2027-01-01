package leftover

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// film is a job in which an agent recorded takes in temp\takes, and made a film
// of them.
func filmJob(t *testing.T, days int) *job {
	j := ago(t, days, "录一段演示视频")
	run := "python temp/record.py; "
	for i := range 6 {
		j.made(thing{fmt.Sprintf(`temp\takes\%02d.mp4`, i+1), 20, 3 + i}, thing{fmt.Sprintf(`temp\takes\%02d.json`, i+1), 0.002, 3 + i})
		run += fmt.Sprintf("ffmpeg -f gdigrab -i desktop temp/takes/%02d.mp4; ", i+1)
	}
	j.run(run + "ffmpeg -f concat -i list.txt 成片/演示.mp4")
	j.made(thing{`成片\演示.mp4`, 30, 14}, thing{`temp\record.py`, 0.002, 2})
	j.write(`temp\record.py`, "WORK = Path(__file__).parent / 'takes'\n")
	return j
}

func (j *job) path(name string) string { return filepath.Join(j.root, name) }

func (j *job) gone(name string) {
	if err := os.Remove(j.path(name)); err != nil {
		j.t.Fatal(err)
	}
}

func (j *job) move(from, to string) {
	if err := os.Rename(j.path(from), j.path(to)); err != nil {
		j.t.Fatal(err)
	}
}

// What the user puts into temp while an agent does something else is no take.
func TestPicturesOfTheUser(t *testing.T) {
	for _, name := range []string{`temp\微信照片\%d.jpg`, `temp\家长会\%d.mp4`} {
		for run, want := range map[string]bool{
			"npm test": false,
			"python shoot.py --out temp/微信照片; python record.py --out temp/家长会":  false,
			"ffmpeg -i a.mp4 temp/微信照片/%d.jpg; ffmpeg -i b.mp4 temp/家长会/%d.mp4": true,
		} {
			j := ago(t, 9, "看看测试过不过")
			j.run(run)
			for i := range 12 {
				j.made(thing{fmt.Sprintf(name, i), 3, 5 + i})
			}
			j.end("都过了。")
			if found := j.find(0, nil); len(found) > 0 != want {
				t.Errorf("%s: %+v", run, found)
			}
		}
	}
}

const handedOver = "做好了，成片在 `成片/演示.mp4`。"

// What a film was made of has served when the film is done.
func TestTakesOfAFinishedFilm(t *testing.T) {
	old := 6
	for name, c := range map[string]struct {
		days int
		end  string
		do   func(j *job)
		want bool
	}{
		"done":                         {old, handedOver, nil, true},
		"and the takes were spoken of": {old, handedOver + "\n\n原始录像也已保留：\n\n[打开原始录像](temp/takes)", nil, true},
		"kept for future analysis":     {old, handedOver + "\n\n原始录像也已保留，方便以后分析：\n\n[打开原始录像](temp/takes)", nil, false},
		"the agent kept them":          {old, handedOver + "\n原始录像保留在 `temp/takes`。", nil, true},
		"it did, and asks to":          {old, handedOver + "\n原始录像保留在 `temp/takes`，建议先保留。", nil, false},
		"it says why":                  {old, handedOver + "\n原始录像保留在 `temp/takes`，删了就无法重新生成。", nil, false},
		"the user wants them kept":     {old, handedOver, func(j *job) { j.end(handedOver); j.ask("原始录像都留着") }, false},
		"in other words":               {old, handedOver, func(j *job) { j.end(handedOver); j.ask("Nice. Please don't delete the raw footage yet.") }, false},
		"how to record is another":     {old, handedOver, func(j *job) { j.end(handedOver); j.ask("录制的时候不要动鼠标，也不要改别的") }, true},
		"or says so by name":           {old, handedOver, func(j *job) { j.end(handedOver); j.ask("temp/takes 保留") }, false},
		"in a note":                    {old, handedOver, func(j *job) { j.write("README.md", "`temp/takes` 不要删\n") }, false},
		"with a picture out of there": {old, handedOver + "\n\n![预览](temp/takes/preview.jpg)", func(j *job) {
			j.run("ffmpeg -i temp/takes/01.mp4 temp/takes/preview.jpg")
			j.made(thing{`temp\takes\preview.jpg`, 0.1, 12})
		}, true},
		"listed as what may go":          {old, handedOver + "\n\n下面这些可以直接删：\n\n| 文件 | 大小 |\n|---|---|\n| `temp/takes/` 里的 6 个视频 | 120 MB |", nil, true},
		"a day ago":                      {1, handedOver, nil, false},
		"this week":                      {3, handedOver, nil, true},
		"no film":                        {old, "录好了，还没有剪。", func(j *job) { j.gone(`成片\演示.mp4`) }, false},
		"nobody was told of it":          {old, "先到这里。", nil, false},
		"only a sample":                  {old, handedOver, func(j *job) { j.gone(`成片\演示.mp4`); j.made(thing{`成片\演示.mp4`, 2, 14}) }, false},
		"the takes were asked for":       {old, "六段视频都在 `temp/takes`，另外合成了一条 `成片/演示.mp4`。", nil, false},
		"one of them was":                {old, handedOver + "\n第三段单独给你：`temp/takes/03.mp4`", nil, false},
		"they are to stay":               {old, handedOver + "\n`temp/takes` 不要删，以后还要重剪。", nil, false},
		"nobody can tell, it is so long": {old, handedOver + "\n原始录像在 `temp/takes`。" + strings.Repeat("\n说明", 500), nil, false},
		"the user knows of them":         {old, handedOver, func(j *job) { j.end(handedOver); j.ask(`temp\takes 里的第三段再给我看看`) }, false},
		"the user put one there":         {old, handedOver, func(j *job) { j.made(thing{`temp\takes\婚礼.mp4`, 25, 4000}) }, false},
		"a contract among them":          {old, handedOver, func(j *job) { j.made(thing{`temp\takes\合同.docx`, 0.2, 8}) }, false},
		"a parcel among them":            {old, handedOver, func(j *job) { j.made(thing{`temp\takes\contract.zip`, 0.2, 8}) }, false},
		"photos next to them":            {3, handedOver, func(j *job) { j.made(thing{`temp\微信照片\1.jpg`, 20, 8}) }, true},
		"a parcel of the agent": {old, handedOver, func(j *job) {
			j.run("Compress-Archive -Path meta -DestinationPath temp/takes/meta.zip")
			j.made(thing{`temp\takes\meta.zip`, 0.2, 8})
		}, true},
		"under another name before": {old, handedOver, func(j *job) {
			j.move(`temp\takes`, `temp\raw`)
			j.lines[1] = strings.ReplaceAll(j.lines[1], "temp/takes", "temp/first")
			j.move(`temp\raw`, `temp\takes`)
		}, false},
		"unrelated data":               {old, handedOver, func(j *job) { j.made(thing{`temp\takes\users.json`, 0.2, 8}) }, false},
		"an unexplained picture":       {old, handedOver, func(j *job) { j.made(thing{`temp\takes\sheet.png`, 0.2, 8}) }, false},
		"one came late, of the series": {old, handedOver, func(j *job) { j.made(thing{`temp\takes\07.mp4`, 0.9, 200}) }, true},
		"a project needs them":         {old, handedOver, func(j *job) { j.write("演示.prproj", `GZIP:<Path>..\temp\takes\01.mp4</Path>`) }, false},
		"one in temp does":             {old, handedOver, func(j *job) { j.write(`temp\演示.prproj`, `GZIP:<Path>.\takes\01.mp4</Path>`) }, false},
		"a script elsewhere does":      {old, handedOver, func(j *job) { j.write("cut.py", `open("temp/takes/01.mp4")`) }, false},
		"a report shows them":          {old, handedOver, func(j *job) { j.write(`docs\报告.md`, `[第一段](../temp/takes/01.mp4)`) }, false},
		"a report in temp shows them":  {old, handedOver, func(j *job) { j.write(`temp\报告.md`, `[第一段](takes/01.mp4)`) }, true},
		"others were recorded later": {old, handedOver, func(j *job) {
			j.end(handedOver)
			j.began = j.began.Add(time.Hour)
			j.ask("再录第二条")
			j.run("ffmpeg -f gdigrab -i desktop temp/takes/07.mp4")
			j.made(thing{`temp\takes\07.mp4`, 20, 5})
		}, false},
		"not in temp": {old, handedOver, func(j *job) { j.move("temp", "录像") }, false},
		"a script of the agent is in there": {old, handedOver, func(j *job) {
			j.run(`cat > temp/takes/cut.py`)
			j.made(thing{`temp\takes\cut.py`, 0.01, 3})
		}, false},
	} {
		t.Run(name, func(t *testing.T) {
			j := filmJob(t, c.days)
			if c.do != nil {
				c.do(j)
			}
			j.end(c.end)
			listed := false
			for _, l := range j.find(0, nil) {
				listed = listed || l.Path == j.path(`temp\takes`)
				if l.Path == j.path(`temp\takes`) && fmt.Sprint(l.Signs) != "[film redo]" {
					t.Errorf("signs %q", l.Signs)
				}
			}
			if listed != c.want {
				t.Errorf("listed %v", listed)
			}
		})
	}
}

// The film is made in the next turn, and then once more under the same name.
func TestAFilmMadeLater(t *testing.T) {
	for _, touched := range []bool{true, false} {
		j := ago(t, 6, "先把素材录好")
		run := ""
		for i := range 6 {
			j.made(thing{fmt.Sprintf(`temp\takes\%02d.mp4`, i+1), 20, 3 + i})
			run += fmt.Sprintf("ffmpeg -f gdigrab -i desktop temp/takes/%02d.mp4; ", i+1)
		}
		j.run(run)
		j.end("六段都录好了，明天剪。")
		j.began = j.began.Add(24 * time.Hour)
		j.ask("剪吧")
		if touched {
			j.run("ffmpeg -i temp/takes/01.mp4 -i temp/takes/02.mp4 成片/演示.mp4")
		} else {
			j.run("ffmpeg -i 别的.mp4 成片/演示.mp4") // another film has nothing to do with them
		}
		j.made(thing{`成片\演示.mp4`, 30, 14})
		j.end(handedOver)
		got := false
		for _, l := range j.find(0, nil) {
			got = got || l.Path == j.path(`temp\takes`)
		}
		if got != touched {
			t.Errorf("listed %v, want %v", got, touched)
		}
	}
}

// Videos lie where the model finds other things. They go by a rule of their own,
// and with a word of warning.
func TestVideosAmongOthers(t *testing.T) {
	for name, c := range map[string]struct {
		days int
		do   func(j *job)
		want []string
	}{
		"takes":     {6, nil, []string{`temp\sdk.zip`, `temp\takes`}},
		"this week": {3, nil, []string{`temp\sdk.zip`, `temp\takes`}},
		"wanted":    {6, func(j *job) { j.end(handedOver); j.ask("录屏还要用") }, []string{`temp\sdk.zip`}},
		"no film":   {6, func(j *job) { j.gone(`成片\演示.mp4`) }, []string{`temp\sdk.zip`}},
	} {
		t.Run(name, func(t *testing.T) {
			j := ago(t, c.days, "录一段演示视频")
			j.made(thing{`temp\takes\1.mp4`, 30, 5}, thing{`temp\takes\2.mp4`, 30, 6}, thing{`成片\演示.mp4`, 30, 14})
			j.run("ffmpeg -f gdigrab -i desktop temp/takes/1.mp4; ffmpeg -f gdigrab -i desktop temp/takes/2.mp4; ffmpeg -f concat -i list.txt 成片/演示.mp4")
			j.began = j.began.Add(time.Minute)
			j.made(thing{`temp\sdk.zip`, 300, 7})
			j.run("curl -L https://example.com/sdk.zip -o temp/sdk.zip")
			if c.do != nil {
				c.do(j)
			}
			j.end(handedOver)
			found := j.find(0, nil)
			j.expect(found, c.want...)
			for _, l := range found {
				if slices.Contains(l.Signs, "redo") != (l.Path == j.path(`temp\takes`)) {
					t.Errorf("%+v", l)
				}
			}
		})
	}
}

// Frames are made again by the script that made them, whatever film they are for.
func TestFramesNeedNoWarning(t *testing.T) {
	j := ago(t, 9, "做一段片头")
	for i := range 60 {
		j.made(thing{fmt.Sprintf(`temp\frames\%d.png`, i), 1, 5})
	}
	j.made(thing{`成片\演示.mp4`, 30, 14})
	j.run("ffmpeg -i source.mp4 temp/frames/%d.png; ffmpeg -i temp/frames/%d.png 成片/演示.mp4")
	j.end(handedOver)
	if found := j.find(0, nil); len(found) != 1 || slices.Contains(found[0].Signs, "redo") {
		t.Errorf("%+v", found)
	}
}

// Which files name a place is told by name, each once, and not those of the work
// that is done.
func TestWhatStillNamesIt(t *testing.T) {
	j := ago(t, 6, "录一段演示视频")
	j.root, j.from = j.path("film"), j.path("film")
	usual(j, handedOver)
	all := "open('temp/takes/01.mp4'); open('temp/takes/02.mp4'); open('temp/takes')"
	j.write(`temp\record.py`, strings.ReplaceAll(all, "temp/", ""))
	j.write(`temp\takes\own.py`, "open('01.mp4')")
	j.write("cut.py", all)
	j.write(`数据\表.csv`, "temp/takes/01.mp4,1\ntemp/takes/01.mp4,2\n")
	near := filepath.Join(filepath.Dir(j.root), "next")
	(&job{t: t, root: near}).write("use.py", "open(r'"+j.path(`temp\takes\01.mp4`)+"')")
	v, err := Look(context.Background(), []string{j.root, near}, j.sessions())
	if err != nil {
		t.Fatal(err)
	}
	want := []string{filepath.Join(near, "use.py"), "cut.py", `数据\表.csv`}
	if got := v.Named(j.path(`temp\takes`)); !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
	if got := v.Named(j.path(`成片`)); len(got) > 0 {
		t.Errorf("%q", got)
	}
}
