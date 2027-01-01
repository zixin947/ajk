package leftover

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/zixin947/ajk/internal/testenv"
)

// thing is a file that arrived some seconds after a job began.
type thing struct {
	name  string
	mb    float64
	after int
}

// ago starts a job some days back.
func ago(t *testing.T, days int, ask string) *job {
	j := newJob(t, "claudecode")
	j.began, j.lines = time.Now().Add(-time.Duration(days)*24*time.Hour), nil
	j.ask(ask)
	return j
}

func (j *job) made(list ...thing) {
	for _, f := range list {
		testenv.Aged(j.t, filepath.Join(j.root, f.name), int64(f.mb*1e6), j.began.Add(time.Duration(f.after)*time.Second))
	}
}

// Several films are handed over in one message, by the folder or by no name.
func TestAllThatWasHandedOver(t *testing.T) {
	for _, text := range []string{
		"五段视频都渲染好了，在临时文件夹里。",
		"Rendered the five clips to `temp`.",
		"Here are your five clips: `temp`",
		"请查看 `temp` 里的五段视频。",
		"ep1 到 ep5 都渲染完了。",
		"| 文件 | 时长 |\n|---|---|\n| ep1–ep5 | 各 10 秒 |\n\n位置：`temp`",
	} {
		j := ago(t, 5, "把这五段录音各配一段视频")
		run := ""
		for i := range 5 {
			run += fmt.Sprintf("ffmpeg -i a%d.wav temp/ep%d.mp4; ", i, i)
			j.made(thing{fmt.Sprintf(`temp\ep%d.mp4`, i), float64(20 + i), 5 + 2*i})
		}
		j.run(run)
		j.end(text)
		// What comes later in the same talk does not change that.
		j.began = j.began.Add(24 * time.Hour)
		j.ask("再做一个片尾")
		j.run(`ffmpeg -i b.mp4 成片/片尾.mp4`)
		j.made(thing{`成片\片尾.mp4`, 60, 5})
		j.end(`片尾在 成片\片尾.mp4。`)
		if j.expect(j.find(0, nil)); t.Failed() {
			t.Fatal(text)
		}
	}
}

// Nobody names what was asked for, or what was the user's own.
func TestWhatWasAskedFor(t *testing.T) {
	for _, c := range []struct {
		ask, run string
		things   []thing
		end      string
		want     []string
	}{
		{"编译一个能玩的版本", `cmake -B build && cmake --build build --config Release`, []thing{{`build\Release\MyGame.exe`, 60, 5}}, "编译好了，双击就能玩。", nil},
		{"编译看看有没有错", `cmake -B build && cmake --build build`, []thing{{`build\app.obj`, 60, 5}}, "没有错。", []string{"build"}},
		{"帮我装一个能录屏的软件", `curl -L https://example.com/obs.zip -o obs.zip && tar -xf obs.zip -C OBS && rm obs.zip`, []thing{{`OBS\bin\obs64.exe`, 60, 5}}, "装好了，双击就能用。", nil},
		{"把这个数据集下载下来", `curl -L https://example.com/faces.zip -o faces.zip && python count.py`, []thing{{"faces.zip", 60, 5}, {"图.png", 2, 9}}, "下载好了，一共 40 万张，分布也画了。", nil},
		{"导出成表格", `pip install pandas && python export.py -o 订单汇总.csv`, []thing{{"订单汇总.csv", 30, 5}, {"图.png", 2, 9}}, "导出好了，图也画了。", nil},
		{"把手机里的视频导出来", `adb pull /sdcard/DCIM temp/DCIM && python contact.py`, []thing{{`temp\DCIM\VID_1.mp4`, 60, 5}, {"缩略图.png", 2, 9}}, "都导出来了，缩略图也做好了。", nil},
		{"把录像搬过来做字幕", `mv "/d/拍摄/婚礼.mp4" temp/raw.mp4 && ffmpeg -i temp/raw.mp4 成片/a.mp4`, []thing{{`temp\raw.mp4`, 60, 5}, {`成片\a.mp4`, 50, 9}}, "字幕加好了。", nil},
		{"剪一段试试", `ffmpeg -i a.mp4 temp/t1.mp4 && ffmpeg -i temp/t1.mp4 成片/a.mp4`, []thing{{`temp\t1.mp4`, 60, 5}, {`成片\a.mp4`, 50, 9}}, "剪好了：成片/a.mp4。", []string{"temp"}},
	} {
		j := ago(t, 9, c.ask)
		j.run(c.run)
		j.made(c.things...)
		j.end(c.end)
		if j.expect(j.find(0, nil), c.want...); t.Failed() {
			t.Fatal(c.ask)
		}
	}
}

// The user puts an old film into temp while the agent works.
func TestAnOldFilmIsSomebodys(t *testing.T) {
	j := ago(t, 9, "开工")
	j.run(`curl -L https://example.com/sdk.zip -o temp/sdk.zip`)
	j.made(thing{`temp\sdk.zip`, 40, 5}, thing{`temp\婚礼录像.mp4`, 80, 8}, thing{`成片\a.mp4`, 80, 15})
	when := time.Now().Add(-300 * 24 * time.Hour)
	if err := os.Chtimes(filepath.Join(j.root, `temp\婚礼录像.mp4`), when, when); err != nil {
		t.Fatal(err)
	}
	j.end("好了。")
	j.expect(j.find(0, nil), `temp\sdk.zip`)
}

// Something outside of the project is told where the program is.
func TestWhatIsRegisteredElsewhere(t *testing.T) {
	for _, run := range []string{
		`powershell -c "$s=(New-Object -ComObject WScript.Shell).CreateShortcut('x'); $s.TargetPath='$R$\build\tool.obj'; $s.Save()"`,
		`schtasks /create /tn 每日备份 /sc daily /tr "$R$\build\tool.obj"`,
		`reg add HKCU\Software\Microsoft\Windows\CurrentVersion\Run /v tool /d "$R$\build\tool.obj"`,
		`setx TOOL_HOME "$R$\build"`,
		`claude mcp add tool -- "$R$\build\tool.obj"`,
		`echo done`,
	} {
		j := ago(t, 9, "编译这个小工具")
		j.run(`cmake --build build`)
		j.made(thing{`build\tool.obj`, 30, 5})
		j.run(strings.ReplaceAll(run, "$R$", j.root))
		j.end("放好了。")
		if got := j.find(0, nil); (len(got) == 0) == (run == "echo done") {
			t.Errorf("%s: %v", run, got)
		}
	}
}

// neighbours are two projects side by side. An agent built something in the
// first, and the second holds one file.
func neighbours(t *testing.T, name, text string) (v *View, engine, game string, err error) {
	j := newJob(t, "claudecode")
	top := j.root
	engine, game = filepath.Join(top, "engine"), filepath.Join(top, "game")
	j.root, j.from, j.lines = engine, engine, nil
	j.ask("改一下")
	j.run(`cmake --build build`)
	j.put(`build\core.dll`, 40)
	j.end("好了。")
	(&job{t: t, root: game}).write(name, text)
	v, err = Look(context.Background(), []string{engine, game}, j.sessions())
	if err != nil {
		t.Fatal(err)
	}
	v.now = v.now.Add(old)
	return v, engine, game, nil
}

func TestAProjectNextToIt(t *testing.T) {
	for _, c := range []naming{
		{"nothing", "x.log", ""},
		{"csproj", "game.csproj", `<Reference Include="core"><HintPath>..\engine\build\core.dll</HintPath></Reference>`},
		{"cmake", "CMakeLists.txt", `target_link_libraries(game ${CMAKE_SOURCE_DIR}/../engine/build/core.lib)`},
		{"bat", "run.bat", `"%~dp0..\engine\build\core.exe" --play`},
		{"npm", "package.json", `{"dependencies":{"core":"file:../engine/build"}}`},
		{"python", `src\a.py`, `ROOT = Path(__file__).parent.parent.parent / "engine" / "build"`},
	} {
		v, engine, _, _ := neighbours(t, c.file, c.text)
		got, err := v.Find(context.Background(), engine, nil)
		if err != nil || (len(got) == 0) == (c.name == "nothing") {
			t.Errorf("%s: %v %v", c.name, got, err)
		}
	}
}

// A script or a project nobody can read may name anything.
func TestAScriptThatIsLocked(t *testing.T) {
	for _, file := range []string{"run.bat", "片头.blend"} {
		j := newJob(t, "claudecode")
		j.run(`curl -L https://example.com/sdk.zip -o temp/sdk.zip`)
		j.put(`temp\sdk.zip`, 40)
		j.write(file, "x")
		j.end("好了。")
		name, err := windows.UTF16PtrFromString(filepath.Join(j.root, file))
		if err != nil {
			t.Fatal(err)
		}
		h, err := windows.CreateFile(name, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		look := func() ([]Leaf, error) {
			v, err := Look(context.Background(), []string{j.root}, j.sessions())
			if err != nil {
				t.Fatal(err)
			}
			v.now = v.now.Add(old)
			return v.Find(context.Background(), j.root, nil)
		}
		if got, err := look(); err == nil {
			t.Errorf("%s: listed %v", file, got)
		}
		if err := windows.CloseHandle(h); err != nil {
			t.Fatal(err)
		}
		if got, err := look(); err != nil || len(got) != 1 {
			t.Errorf("%s: %v %v", file, got, err)
		}
	}
}

// Two parts came hours apart, so each is looked at alone. What leads to the
// folder leads to both.
func TestAWholeFolderIsInUse(t *testing.T) {
	for _, c := range []struct{ file, text string }{
		{"config.json", `{"dir": "./temp"}`},
		{"config.json", `{"dir": "temp"}`},
		{"app.ini", "path=$R$\\temp"},
		{"run.py", `for p in sorted(glob("temp/*.zip")): use(p)`},
		{"run.py", `for p in sorted(glob("$R$\\temp\\*.zip")): use(p)`},
		{"run.bat", "xcopy temp dist"},
		{"run.bat", "xcopy /e .\\temp dist"},
		{"run.ps1", "Compress-Archive -Path temp -DestinationPath a.zip"},
		{"pack.py", `shutil.make_archive("dist", "zip", "temp")`},
	} {
		j := ago(t, 9, "开工")
		for i := range 2 {
			j.run(fmt.Sprintf(`curl -L https://example.com/%d.zip -o temp/%d.zip`, i, i))
			j.made(thing{fmt.Sprintf(`temp\%d.zip`, i), 40, 5})
			j.end("好了。")
			j.began = j.began.Add(5 * time.Hour)
		}
		j.write(c.file, c.text)
		if got := j.find(0, nil); len(got) != 0 {
			t.Errorf("%s %s: %v", c.file, c.text, got)
		}
		j.write(c.file, "x = 1")
		j.expect(j.find(0, nil), "temp")
	}
}

// The name of a folder further up asks for all in it to stay.
func TestAFolderThatAsksToStay(t *testing.T) {
	for dir, want := range map[string][]string{"a": {"temp"}, "勿删": nil, "keep": nil} {
		j := newJob(t, "claudecode")
		sdk := `temp\` + dir + `\in\sdk.zip`
		j.run(`curl -L https://example.com/sdk.zip -o "` + filepath.ToSlash(sdk) + `"`)
		j.put(sdk, 40)
		j.end("好了。")
		if j.expect(j.find(old, nil), want...); t.Failed() {
			t.Fatal(dir)
		}
	}
}

// Two films came in the same second, and nobody can tell which was the last.
func TestTwoThatCameTogether(t *testing.T) {
	for range 8 {
		j := ago(t, 9, "剪一段")
		j.run(`ffmpeg -i a.mp4 temp/a.mp4 && ffmpeg -i a.mp4 试看/b.mp4`)
		j.made(thing{`temp\a.mp4`, 40, 5}, thing{`试看\b.mp4`, 40, 5})
		j.end("好了。")
		j.expect(j.find(0, nil))
	}
}

// What a browser wrote last is not what the work was about.
func TestABrowserIsNoResult(t *testing.T) {
	for _, state := range []string{"Local State", "state"} {
		j := ago(t, 9, "看看网页能不能打开")
		j.run(`chrome --headless --user-data-dir=temp/profile http://localhost:8000`)
		j.made(thing{`temp\profile\` + state, 0.001, 4}, thing{`temp\profile\Default\history.db`, 40, 5})
		j.end("能打开。")
		if got := j.find(0, nil); (len(got) == 1) != (state == "Local State") {
			t.Errorf("%s: %v", state, got)
		}
	}
}

// With more texts than can be read, one of the others may still name it.
func TestATextThatIsLeftForLater(t *testing.T) {
	for _, text := range []string{"x", "用的是 temp/sdk.zip"} {
		j := newJob(t, "claudecode")
		j.run(`curl -L https://example.com/sdk.zip -o temp/sdk.zip`)
		j.put(`temp\sdk.zip`, 40)
		for i := range noteRoom/noteSize + 1 {
			j.put(fmt.Sprintf(`logs\%d.txt`, i), noteSize/1e6)
		}
		j.write(`logs\later\last.txt`, text)
		j.end("好了。")
		if got := j.find(old, nil); (len(got) == 1) != (text == "x") {
			t.Errorf("%s: %v", text, got)
		}
	}
}

// A large project is read piece by piece. A path may lie across two of them.
func TestAPathAcrossTwoPieces(t *testing.T) {
	const path = "temp/sdk.zip"
	line := strings.Repeat("x", 99) + "\n"
	for _, at := range []int{0, 1, 4, 5, 6, 8, len(path)} {
		j := newJob(t, "claudecode")
		j.run(`curl -L https://example.com/sdk.zip -o ` + path)
		j.put(path, 40)
		text := strings.Repeat(line, chunk/len(line)+1)[:chunk-at-1] + "\n"
		if at == 0 {
			text += "\n"
		} else if at == 6 {
			text += "temp%2Fsdk.zip\n" // the only slash is encoded across the boundary
		} else {
			text += path + "\n"
		}
		j.write("片头.mlt", text+strings.Repeat(line, 2000))
		j.end("好了。")
		if got := j.find(old, nil); (len(got) == 1) != (at == 0) {
			t.Errorf("%d: %v", at, got)
		}
	}
}

// Whoever spoke of it knows of it, whatever was said.
func TestWhatTheUserSpokeOf(t *testing.T) {
	j := newJob(t, "claudecode")
	j.run(`curl -L https://example.com/sdk.zip -o temp/sdk.zip`)
	j.put(`temp\sdk.zip`, 40)
	j.put(`temp\more.zip`, 40)
	j.end("好了。")
	j.ask("temp/sdk.zip 是哪来的")
	v, err := Look(context.Background(), []string{j.root}, j.sessions())
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{`temp\sdk.zip`: true, `temp\more.zip`: false, `gone.zip`: false} {
		if got := v.Stays(filepath.Join(j.root, name)); got != want {
			t.Errorf("%s: %v", name, got)
		}
	}
	if v.Stays(filepath.Join(filepath.Dir(j.root), "elsewhere")) {
		t.Error("a place nobody looked at")
	}
}

// Such a file does not use what it names.
func TestWhatIsOnlyPassedOver(t *testing.T) {
	for _, c := range []naming{
		{"", ".gitignore", "node_modules/\ntemp/\nbuild/\n"},
		{"", ".dockerignore", "temp\n"},
		{"", `.claude\settings.local.json`, `{"permissions":{"allow":["Bash(temp/sdk.zip:*)"]}}`},
	} {
		j := newJob(t, "claudecode")
		j.run(`curl -L https://example.com/sdk.zip -o temp/sdk.zip`)
		j.put(`temp\sdk.zip`, 40)
		j.write(c.file, c.text)
		j.end("好了。")
		if j.expect(j.find(old, nil), "temp"); t.Failed() {
			t.Fatal(c.file)
		}
	}
}

// The agent was started where nobody looks, such as the home folder.
func TestStartedElsewhere(t *testing.T) {
	for _, agent := range []string{"claudecode", "codex"} {
		for _, say := range []string{"", "把字幕调大", "temp 里的安装包别删", "temp/sdk.zip 不要删", "don't delete temp, I still need it", "什么都别删", "安装包先放着", "我把录音放到 temp 里了"} {
			j := newJob(t, agent)
			j.from, j.lines = t.TempDir(), nil
			j.ask("在 " + j.root + " 里做一个片头")
			j.run(`curl -L https://example.com/sdk.zip -o "` + filepath.ToSlash(j.root) + `/temp/sdk.zip"`)
			j.put(`temp\sdk.zip`, 40)
			j.end("好了。")
			if say != "" {
				j.ask(say)
				j.end("好的。")
			}
			if got := j.find(old, nil); (len(got) == 0) == (say == "" || say == "把字幕调大") {
				t.Errorf("%s %q: %v", agent, say, got)
			}
		}
	}
}

// Not every session says when an agent was done. Its last words tell.
func TestTheLastWordsAreTheHandover(t *testing.T) {
	for _, next := range []bool{true, false} {
		j := ago(t, 9, "做一个片头")
		j.run(`ffmpeg -i a.mp4 temp/片头.mp4 && ffmpeg -i a.mp4 缩略图.png`)
		j.made(thing{`temp\片头.mp4`, 60, 5}, thing{"缩略图.png", 2, 9})
		j.line(25*time.Second, map[string]any{"type": "assistant", "cwd": j.from, "message": map[string]any{"stop_reason": nil, "content": []any{map[string]any{"type": "text", "text": `片头做好了，在 temp\片头.mp4。`}}}})
		if next {
			j.began = j.began.Add(24 * time.Hour)
			j.ask("谢谢")
		}
		j.expect(j.find(0, nil))
	}
	// What it says while it works is not.
	j := ago(t, 9, "做一个片头")
	j.line(time.Second, map[string]any{"type": "assistant", "cwd": j.from, "message": map[string]any{"stop_reason": nil, "content": []any{map[string]any{"type": "text", "text": `先下载到 temp\sdk.zip。`}}}})
	j.run(`curl -L https://example.com/sdk.zip -o temp/sdk.zip`)
	j.made(thing{`temp\sdk.zip`, 40, 5})
	j.end("好了。")
	j.expect(j.find(0, nil), "temp")
}
