package dupes

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
)

// footage is a project with the takes of a film that was made nine days ago.
type footage struct {
	*testing.T
	home, root string
	o          Options
	talks      int
}

func newFootage(t *testing.T) *footage {
	old := recycle
	recycle = remove
	t.Cleanup(func() { recycle = old })
	home := testenv.Home(t)
	root := testenv.Takes(t, home)
	paths, err := appdir.Resolve()
	must(t, err)
	return &footage{T: t, home: home, root: root, o: Options{Home: home, Paths: paths}}
}

// talk is a new conversation some days ago, below where an agent keeps them.
func (f *footage) talk(daysAgo float64, below, ask, run string) {
	f.Helper()
	f.talks++
	at := time.Now().Add(-time.Duration(daysAgo * 24 * float64(time.Hour)))
	var lines []byte
	say := func(after time.Duration, kind string, message any) {
		b, _ := json.Marshal(map[string]any{"type": kind, "cwd": f.root, "sessionId": fmt.Sprint("x", f.talks), "timestamp": at.Add(after).UTC().Format(time.RFC3339Nano), "message": message})
		lines = append(append(lines, b...), '\n')
	}
	say(0, "user", map[string]any{"role": "user", "content": ask})
	if run != "" {
		say(time.Second, "assistant", map[string]any{"role": "assistant", "stop_reason": "tool_use", "content": []any{map[string]any{"type": "tool_use", "id": "c1", "name": "Bash", "input": map[string]any{"command": run}}}})
		say(20*time.Second, "user", map[string]any{"role": "user", "content": []any{map[string]any{"type": "tool_result", "tool_use_id": "c1"}}})
	}
	say(25*time.Second, "assistant", map[string]any{"role": "assistant", "stop_reason": "end_turn", "content": []any{map[string]any{"type": "text", "text": "好的。"}}})
	p := filepath.Join(below, "projects", "film", fmt.Sprintf("00000000-0000-4000-8000-0000000001%02d.jsonl", f.talks))
	must(f, os.MkdirAll(filepath.Dir(p), 0700))
	must(f, os.WriteFile(p, lines, 0600))
}

func (f *footage) worked(daysAgo ...float64) {
	for _, d := range daysAgo {
		f.talk(d, filepath.Join(f.home, ".claude"), "接下来把首页的按钮改成蓝色", "npm run build")
	}
}

func (f *footage) list() *Report {
	f.Helper()
	r, err := Behind(f.Context(), f.o, []string{f.root}, scan.RunWithDiscovery(f.home, f.o.Config, nil, true).Items)
	must(f, err)
	return r
}

// What was ticked goes by when it was used last. A page may be open for days.
func TestTakesUsedSinceTheList(t *testing.T) {
	const used = "现在看来可能还有用"
	for name, c := range map[string]struct {
		do   func(f *footage, claude string)
		want string
	}{
		"nothing":    {func(f *footage, claude string) {}, ""},
		"other work": {func(f *footage, claude string) { f.worked(0.1) }, ""},
		"used": {func(f *footage, claude string) {
			f.talk(1.3, claude, "看看第二段多长", "ffprobe temp/takes/2.mp4")
		}, used},
		"a script did, which is no reason to leave them out": {func(f *footage, claude string) {
			f.talk(1.3, claude, "跑一下检查", "python temp/cut.py")
		}, used},
		"another film came of them": {func(f *footage, claude string) {
			f.talk(1.3, claude, "再出一条短的", "ffmpeg -i temp/takes/1.mp4 成片/短.mp4")
			testenv.Aged(f, filepath.Join(f.root, `成片\短.mp4`), 9e6, time.Now().Add(-31*time.Hour))
		}, used},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFootage(t)
			testenv.Aged(t, filepath.Join(f.root, `temp\cut.py`), 1, time.Now().Add(-6*24*time.Hour+9*time.Second))
			must(t, os.WriteFile(filepath.Join(f.root, `temp\cut.py`), []byte("import os\nos.system('ffprobe temp/takes/2.mp4')\n"), 0600))
			f.worked(5, 4, 3)
			r := f.list()
			if len(r.Units) != 1 || !r.Units[0].Rested || r.Units[0].Days != 3 {
				t.Fatalf("%+v", r.Units)
			}
			c.do(f, filepath.Join(f.home, ".claude"))
			var got safety.Result
			_, err := r.Clean(t.Context(), "run", f.o, []Pick{{r.Units[0].ID, "path"}}, func(_ *Unit, _ string, res *safety.Result) {
				if res != nil {
					got = *res
				}
			})
			must(t, err)
			if got.Error != c.want || exists(r.Units[0].Path) != (c.want != "") {
				t.Errorf("%q, want %q", got.Error, c.want)
			}
		})
	}
}

// An agent may be told to keep its conversations elsewhere.
func TestBehindHearsThemElsewhere(t *testing.T) {
	f := newFootage(t)
	f.worked(5, 4, 3)
	own := filepath.Join(t.TempDir(), "claude")
	t.Setenv("CLAUDE_CONFIG_DIR", own)
	if r := f.list(); len(r.Units) != 1 || !r.Units[0].Rested || len(r.Warnings) > 0 {
		t.Fatalf("a folder that is not there: %+v %q", r.Units, r.Warnings)
	}
	f.talk(0.1, own, "temp/takes 不要删，明天还要剪", "")
	if r := f.list(); len(r.Units) > 0 {
		t.Errorf("listed all the same: %+v", r.Units[0])
	}
	// It may as well be where it always is.
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(f.home, ".claude"))
	if r := f.list(); len(r.Units) != 1 || len(r.Warnings) > 0 {
		t.Errorf("%+v %q", r.Units, r.Warnings)
	}
}

// The backup is older than what is in use most often. Which one is to go, the
// user has to say, and a list that asks nothing leaves both alone.
func TestABackupIsNotTheOneToStay(t *testing.T) {
	for dir, unclear := range map[string]bool{"backup": true, "旧版": true, "first": false} {
		b := newBox(t)
		x, y := b.data(30), b.data(3)
		b.put(dir+"/data/a.bin", x, 0)
		b.put(dir+"/data/b.bin", y, 0)
		b.put("data/a.bin", x, 5)
		b.put("data/b.bin", y, 5)
		b.dirs[dir], b.dirs[dir+"/data"], b.dirs["data"] = 0, 0, 5
		b.settle()
		for _, look := range []func() (*Report, error){
			func() (*Report, error) { return Quick(t.Context(), b.root, b.o, nil, nil) },
			func() (*Report, error) { return Find(t.Context(), b.root, b.o) },
		} {
			r, err := look()
			must(t, err)
			b.r = r
			sure := slices.ContainsFunc(r.Units, func(u *Unit) bool { return !u.Choice })
			if sure == unclear {
				t.Errorf("%s: %s", dir, b.show())
			}
		}
	}
}
