package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/agent"
	"github.com/zixin947/ajk/internal/dupes"
	"github.com/zixin947/ajk/internal/leftover"
	"github.com/zixin947/ajk/internal/testenv"
)

func init() {
	cwd := func(line []byte) (string, error) {
		var r struct{ Cwd string }
		err := json.Unmarshal(line, &r)
		return r.Cwd, err
	}
	agent.Register(agent.Plugin{ID: "claudecode", Private: []string{".claude"}, Records: []agent.Record{{Dir: ".claude/projects", Pattern: `^[^/]+/` + agent.UUID + `\.jsonl$`, Cwd: cwd}}, ProjectRoots: agent.Sessions(".claude/projects", "", 2, cwd)})
}

func TestLeftovers(t *testing.T) {
	home := testenv.Home(t)
	root := testenv.Left(t, home)
	zip := filepath.Join(root, `temp\sdk.zip`)
	call := func(want int, in string, terminal bool, args ...string) string {
		t.Helper()
		var out, errs bytes.Buffer
		if got := runLeftovers(args, strings.NewReader(in), terminal, &out, &errs); got != want {
			t.Fatalf("%q: %d, want %d\n%s%s", args, got, want, &out, &errs)
		}
		return out.String()
	}
	call(2, "", false, "--yes")
	call(2, "", false, "--id", "x:keep", "--yes")
	call(2, "", false, "more")
	var report struct {
		Schema int
		Review []leftover.Review
		Units  []struct {
			ID, Path, Keep, Why, Root string
			Signs                     []string
		}
	}
	// Without a folder, every project an agent worked in is looked at.
	for _, args := range [][]string{{"--json"}, {"--json", "--root", root}} {
		if err := json.Unmarshal([]byte(call(0, "", false, args...)), &report); err != nil || report.Schema != 1 || len(report.Units) != 1 {
			t.Fatal(args, report, err)
		}
	}
	u := report.Units[0]
	if u.Why != "left" || u.Keep != "" || !strings.EqualFold(u.Path, filepath.Dir(zip)) || !strings.EqualFold(u.Root, root) || u.ID == "" {
		t.Fatal(u)
	}
	if text := call(0, "", false); !strings.Contains(text, u.Path) || !strings.Contains(text, "下载的安装包") || !strings.Contains(text, "可能看错") {
		t.Fatal(text)
	}
	call(1, "", false, "--id", "0000", "--yes")
	call(2, "", false, "--id", u.ID)
	for _, answer := range []string{"", "\n", "y\n"} {
		if text := call(0, answer, true, "--id", u.ID); !strings.Contains(text, "已取消") || !strings.Contains(text, "没有另一份留下") {
			t.Fatal(text)
		}
	}
	// A path used by a script stays visible in a read-only comparison.
	for i := range 3 {
		testenv.Aged(t, filepath.Join(root, fmt.Sprintf("n%d.txt", i)), int64(i+1), time.Now().Add(-90*time.Hour))
	}
	testenv.Aged(t, filepath.Join(root, `素材\b.mp4`), 120e6, time.Now().Add(-47*time.Hour))
	testenv.Aged(t, filepath.Join(root, `again\b.mp4`), 120e6, time.Now().Add(-40*time.Hour))
	if err := os.WriteFile(filepath.Join(root, "make.py"), []byte("open('temp/sdk.zip'); open('again/b.mp4')"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(call(0, "", false, "--json")), &report); err != nil || len(report.Units) != 0 || len(report.Review) != 1 ||
		report.Review[0].Kind != "content" || !report.Review[0].Referenced || report.Review[0].Protection == "" {
		t.Fatal(report, err)
	}
	if text := call(0, "", true); !strings.Contains(text, "make.py 提到它") || !strings.Contains(text, "没有可清理项") {
		t.Fatal(text)
	}
	if err := os.WriteFile(filepath.Join(root, "make.py"), []byte("open('temp/sdk.zip')"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(call(0, "", false, "--json")), &report); err != nil || len(report.Units) != 1 || !strings.HasSuffix(report.Units[0].Path, `film\again`) {
		t.Fatal(report, err)
	}
	if text := call(0, "", true, "--id", report.Units[0].ID); !strings.Contains(text, "已取消") || strings.Contains(text, "make.py 提到它") {
		t.Fatal(text)
	}
	if _, err := os.Stat(zip); err != nil {
		t.Fatal("it went without a yes:", err)
	}
	var out bytes.Buffer
	if run("dev", []string{"help"}, &out, &out) != 0 || !strings.Contains(out.String(), "leftovers") || run("dev", []string{"leftovers", "--yes"}, &out, &out) != 2 {
		t.Fatal(out.String())
	}
}

// A folder that is not there is a mistake of the user, and not a folder without
// leftovers. What the scan could not read is told as well.
func TestLeftoversSayWhatWentWrong(t *testing.T) {
	home := testenv.Home(t)
	root := testenv.Left(t, home)
	for _, dir := range []string{filepath.Join(root, "gone"), filepath.Join(home, ".claude")} {
		var out, errs bytes.Buffer
		if got := runLeftovers([]string{"--root", root, "--root", dir}, strings.NewReader(""), false, &out, &errs); got != 1 || out.Len() != 0 || !strings.Contains(errs.String(), dir) {
			t.Errorf("%s: %d\n%s%s", dir, got, &out, &errs)
		}
	}
	lost := filepath.Join(home, ".claude", "projects", "lost", "00000000-0000-4000-8000-000000000001.jsonl")
	if err := os.MkdirAll(filepath.Dir(lost), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lost, []byte("{not a session\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{nil, {"--root", root}} {
		var out, errs bytes.Buffer
		if got := runLeftovers(args, strings.NewReader(""), false, &out, &errs); got != 0 || !strings.Contains(out.String(), "警告 ") || !strings.Contains(out.String(), "下载的安装包") {
			t.Errorf("%q: %d\n%s%s", args, got, &out, &errs)
		}
	}
}

// Takes of a film that is done can be had again only by recording them again,
// and whoever lets them go is told so.
func TestLeftoverTakes(t *testing.T) {
	root := testenv.Takes(t, testenv.Home(t))
	call := func(in string, args ...string) string {
		t.Helper()
		var out, errs bytes.Buffer
		if got := runLeftovers(args, strings.NewReader(in), true, &out, &errs); got != 0 {
			t.Fatalf("%q: %d\n%s%s", args, got, &out, &errs)
		}
		return out.String()
	}
	text := call("")
	if !strings.Contains(text, filepath.Join(root, "temp")) || !strings.Contains(text, "成片已做好，删了要重录，0 天没用") {
		t.Fatal(text)
	}
	id, _, _ := strings.Cut(text, " ")
	if text := call("\n", "--id", id); !strings.Contains(text, "已取消") || !strings.Contains(text, "删了要重录") {
		t.Fatal(text)
	}
}

// Every reason there is to look at some takes first is told in words.
func TestLeftoverReasons(t *testing.T) {
	testenv.Home(t)
	for _, sign := range []string{"film", "redo", "undone", "untouched", "spoken", "offered", "unclear", "long", "asked"} {
		var out bytes.Buffer
		printLeftovers(&dupes.Report{Units: []*dupes.Unit{{Why: dupes.Left, Signs: []string{sign}}}}, &out)
		if lines := strings.Split(out.String(), "\n"); len(lines) < 2 || strings.TrimSpace(lines[1]) == "" {
			t.Errorf("%s: %s", sign, &out)
		}
	}
}

func TestReviewTaskEvidence(t *testing.T) {
	var out bytes.Buffer
	printLeftovers(&dupes.Report{Review: []leftover.Review{
		{Kind: "logs", Path: `D:\lab`, Names: []string{"events.log"}, Evidence: "trace", Protection: "ancestor"},
		{Kind: "script", Path: `D:\tmp\probe.py`, Evidence: "authored"},
		{Kind: "images", Path: `D:\tmp`, Names: []string{`export\a.png`, `export\b.png`}, Evidence: "imageCopy"},
	}}, &out)
	for _, phrase := range []string{"受上级目录保护", "来源未确认", "未确认执行脚本", "可能仍按路径使用", "没有可清理项"} {
		if !strings.Contains(out.String(), phrase) || strings.Contains(out.String(), "FFmpeg") {
			t.Fatal(out.String())
		}
	}
}

func TestReviewIsSeparateFromCleanup(t *testing.T) {
	home := testenv.Home(t)
	root := testenv.Left(t, home)
	talk, err := filepath.Glob(filepath.Join(home, ".claude", "projects", "film", "*.jsonl"))
	if err != nil || len(talk) != 1 {
		t.Fatal(talk, err)
	}
	b, err := os.ReadFile(talk[0])
	if err != nil {
		t.Fatal(err)
	}
	b = bytes.ReplaceAll(b, []byte("curl -L https://example.com/sdk.zip -o temp/sdk.zip"), []byte("ffmpeg -i source.mov tmp/slides/p%03d.png"))
	if err := os.WriteFile(talk[0], b, 0600); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 3; i++ {
		testenv.Aged(t, filepath.Join(root, "tmp", "slides", fmt.Sprintf("p%03d.png", i)), int64(1000+i), time.Now().Add(-48*time.Hour+10*time.Second))
	}
	call := func(args ...string) string {
		t.Helper()
		var out, errs bytes.Buffer
		if code := runLeftovers(append([]string{"--root", root}, args...), strings.NewReader(""), false, &out, &errs); code != 0 {
			t.Fatal(code, errs.String())
		}
		return out.String()
	}
	var report dupes.Report
	if err := json.Unmarshal([]byte(call("--json")), &report); err != nil || len(report.Review) != 1 || len(report.Review[0].Names) != 3 || len(report.Units) != 0 {
		t.Fatal(err, report)
	}
	if report.Check([]dupes.Pick{{ID: report.Review[0].Path, Side: "path"}}) == nil {
		t.Fatal("review accepted as cleanup")
	}
	if text := call(); !strings.Contains(text, "仅供核对") || !strings.Contains(text, "p002.png") || !strings.Contains(text, "没有可清理项") {
		t.Fatal(text)
	}
}

// Once the user worked on the project on three more days without them, whoever
// reads the list learns that it was long enough, and since when.
func TestLeftoverTakesAfterThreeDays(t *testing.T) {
	home := testenv.Home(t)
	testenv.Takes(t, home)
	talks, err := filepath.Glob(filepath.Join(home, ".claude", "projects", "film", "*.jsonl"))
	if err != nil || len(talks) != 1 {
		t.Fatal(talks, err)
	}
	talk, err := os.ReadFile(talks[0])
	if err != nil {
		t.Fatal(err)
	}
	var first struct {
		Cwd       string
		Timestamp time.Time
	}
	if err := json.Unmarshal(talk[:bytes.IndexByte(talk, '\n')], &first); err != nil {
		t.Fatal(err)
	}
	for day, want := range []bool{false, false, true} {
		at := first.Timestamp.AddDate(0, 0, day+2)
		for i, line := range []map[string]any{
			{"type": "user", "message": map[string]any{"content": "把首页的按钮改成蓝色"}},
			{"type": "assistant", "message": map[string]any{"stop_reason": "tool_use", "content": []any{map[string]any{"type": "tool_use", "id": "b", "name": "Bash", "input": map[string]any{"command": "npm run build"}}}}},
			{"type": "assistant", "message": map[string]any{"stop_reason": "end_turn", "content": []any{map[string]any{"type": "text", "text": "改好了。"}}}},
		} {
			line["cwd"], line["timestamp"] = first.Cwd, at.Add(time.Duration(i)*time.Second).Format(time.RFC3339Nano)
			b, _ := json.Marshal(line)
			talk = append(append(talk, b...), '\n')
		}
		if err := os.WriteFile(talks[0], talk, 0600); err != nil {
			t.Fatal(err)
		}
		var out, errs bytes.Buffer
		if got := runLeftovers([]string{"--json"}, strings.NewReader(""), false, &out, &errs); got != 0 {
			t.Fatal(got, errs.String())
		}
		var report struct{ Units []map[string]any }
		if err := json.Unmarshal(out.Bytes(), &report); err != nil || len(report.Units) != 1 {
			t.Fatal(err, out.String())
		}
		u := report.Units[0]
		since, err := time.Parse(time.RFC3339, fmt.Sprint(u["since"]))
		if err != nil || since.Sub(first.Timestamp).Abs() > time.Minute || u["days"] != float64(day+1) || u["rested"] != want {
			t.Errorf("day %d: %v", day+1, u)
		}
	}
}
