package dupes

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
	"golang.org/x/sys/windows"

	"github.com/zixin947/ajk/internal/agent"
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"github.com/zixin947/ajk/internal/trash"
)

func init() {
	cwd := func(line []byte) (string, error) {
		var r struct{ Cwd string }
		err := json.Unmarshal(line, &r)
		return r.Cwd, err
	}
	for _, id := range []string{"codex", "t3", "strange"} {
		agent.Register(agent.Plugin{ID: id})
	}
	agent.Register(agent.Plugin{ID: "dsh", Private: []string{".dsh"}, Records: []agent.Record{{Dir: ".dsh/sessions", Pattern: `^[^/]+/[^/]+/session(\.v[0-9]+)?\.jsonl(\.zstd)?$`, Cwd: cwd}}})
	agent.Register(agent.Plugin{ID: "claudecode", Private: []string{".claude"}, Records: []agent.Record{{Dir: ".claude/projects", Pattern: `^[^/]+/` + agent.UUID + `\.jsonl$`, Cwd: cwd}}, ProjectRoots: agent.Sessions(".claude/projects", "", 2, cwd)})
}

func TestBehind(t *testing.T) {
	t.Run("home", func(t *testing.T) { testBehind(t, testenv.Home(t)) })
	t.Run("home by another name", func(t *testing.T) {
		link := filepath.Join(t.TempDir(), "h")
		junction(t, link, testenv.Home(t))
		t.Setenv("HOME", link)
		t.Setenv("USERPROFILE", link)
		testBehind(t, link)
	})
}

func testBehind(t *testing.T, home string) {
	root := testenv.Left(t, home)
	paths, err := appdir.Resolve()
	must(t, err)
	talk, err := filepath.Glob(filepath.Join(home, ".claude", "projects", "film", "*.jsonl"))
	if err != nil || len(talk) != 1 {
		t.Fatal(talk, err)
	}
	look := func(roots ...string) *Report {
		t.Helper()
		items := scan.RunWithDiscovery(home, appdir.Config{}, nil, true).Items
		r, err := Behind(t.Context(), Options{Home: home, Paths: paths}, roots, items)
		must(t, err)
		return r
	}
	want := func(r *Report, name ...string) {
		t.Helper()
		if len(r.Units) != len(name) {
			t.Fatalf("%d units, want %q: %+v %q", len(r.Units), name, r.Units, r.Warnings)
		}
		for i, u := range r.Units {
			if u.Path != filepath.Join(root, name[i]) || u.Why != Left || u.Root != root {
				t.Fatalf("%+v", u)
			}
		}
	}
	want(look(root), "temp")
	want(look(filepath.Join(root, "temp"), root, strings.ToUpper(root)), "temp") // a place is looked at once
	want(look(home, filepath.Join(home, "nowhere")))                             // and only a fit one

	// What the user put there meanwhile does not go along.
	for _, name := range []string{"contract.zip", `photos\photo.jpg`} {
		testenv.Aged(t, filepath.Join(root, "temp", name), 1e5, time.Now().Add(-48*time.Hour+10*time.Second))
	}
	want(look(root), `temp\sdk.zip`)
	must(t, os.Remove(filepath.Join(root, `temp\contract.zip`)))
	must(t, os.RemoveAll(filepath.Join(root, `temp\photos`)))
	want(look(root), "temp")

	// A helper did the work, and only its own session tells.
	b, err := os.ReadFile(talk[0])
	must(t, err)
	lines := strings.SplitAfter(string(b), "\n")
	helper := filepath.Join(strings.TrimSuffix(talk[0], ".jsonl"), "subagents", "agent-1.jsonl")
	must(t, os.MkdirAll(filepath.Dir(helper), 0700))
	must(t, os.WriteFile(talk[0], []byte(lines[0]), 0600))
	want(look(root))
	must(t, os.WriteFile(helper, b, 0600))
	want(look(root), "temp")

	// One that cannot be read may say that something is needed.
	other := filepath.Join(home, ".claude", "projects", "film", "00000000-0000-4000-8000-000000000002.jsonl")
	must(t, os.WriteFile(other, []byte(lines[0]), 0600))
	locked, err := os.OpenFile(other, os.O_RDWR, 0)
	must(t, err)
	defer locked.Close()
	must(t, windows.LockFileEx(windows.Handle(locked.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1<<30, 0, &windows.Overlapped{}))
	r, err := Behind(t.Context(), Options{Home: home, Paths: paths}, []string{root}, scan.RunWithDiscovery(home, appdir.Config{}, nil, true).Items)
	if r != nil || err == nil || !strings.HasPrefix(err.Error(), "读不出这个会话") || !strings.HasSuffix(err.Error(), filepath.Base(other)) {
		t.Fatal(r, err)
	}
	must(t, windows.UnlockFileEx(windows.Handle(locked.Fd()), 0, 1<<30, 0, &windows.Overlapped{}))
	want(look(root), "temp")
}

// An agent nobody here can hear may have been told to keep something, so what has
// no other copy is not listed where it worked.
func TestBehindMindsOtherAgents(t *testing.T) {
	home := testenv.Home(t)
	root := testenv.Left(t, home)
	paths, err := appdir.Resolve()
	must(t, err)
	items := scan.RunWithDiscovery(home, appdir.Config{}, nil, true).Items
	known := func(id, folder string, kind scan.Kind, also ...string) scan.Item {
		return scan.Item{Kind: kind, Agent: id, Project: scan.Project{Root: folder, Agents: also}}
	}
	for name, c := range map[string]struct {
		worked map[string][]string
		items  []scan.Item
		want   string
	}{
		"nobody":             {},
		"by the folder":      {worked: map[string][]string{root: {"用户添加", "claudecode", "strange"}}, want: "strange"},
		"in a part of it":    {worked: map[string][]string{filepath.Join(root, "src"): {"strange"}}, want: "strange"},
		"in the one above":   {worked: map[string][]string{strings.ToUpper(filepath.Dir(root)): {"strange"}}, want: "strange"},
		"next to it":         {worked: map[string][]string{root + "2": {"strange"}}},
		"one that is heard":  {worked: map[string][]string{root: {"dsh", "codex"}}},
		"one that runs them": {worked: map[string][]string{root: {"t3"}}},
		"by its session":     {items: []scan.Item{known("strange", root, scan.AgentSession)}, want: "strange"},
		"by what was built":  {items: []scan.Item{known("claudecode", root, scan.Build, "claudecode", "strange")}, want: "strange"},
		"who knows where":    {items: []scan.Item{known("strange", "", scan.AgentSession)}},
	} {
		r, err := Behind(t.Context(), Options{Home: home, Paths: paths, Worked: c.worked}, []string{root}, append(slices.Clone(items), c.items...))
		must(t, err)
		left, notes := 1, []string{}
		if c.want != "" {
			left, notes = 0, []string{"有 AI 的对话没读全，只列了有另一份的: " + root + "；用过 " + c.want}
		}
		if len(r.Units) != left || !slices.Equal(r.Warnings, notes) {
			t.Errorf("%s: %+v %q", name, r.Units, r.Warnings)
		}
	}
}

// The copies are still listed there, and nothing is said where nothing is missing.
func TestBehindListsCopiesAllTheSame(t *testing.T) {
	home := testenv.Home(t)
	root := testenv.Left(t, home)
	paths, err := appdir.Resolve()
	must(t, err)
	first := time.Now().Add(-20 * 24 * time.Hour)
	for i, name := range []string{"one", "two", "three", "one"} {
		in := []string{"film", "again"}[i/3]
		testenv.Aged(t, filepath.Join(root, in, name+".mp4"), 12e6+int64(i%3), first.Add(time.Duration(i)*24*time.Hour))
	}
	items := scan.RunWithDiscovery(home, appdir.Config{}, nil, true).Items
	look := func(names ...string) (why []string, notes int) {
		r, err := Behind(t.Context(), Options{Home: home, Paths: paths, Worked: map[string][]string{root: names}}, []string{root}, items)
		must(t, err)
		for _, u := range r.Units {
			why = append(why, u.Why)
		}
		return why, len(r.Warnings)
	}
	all, notes := look()
	if len(all) != 2 || !slices.Contains(all, Left) || notes != 0 {
		t.Fatal(all, notes)
	}
	some, notes := look("strange")
	if len(some) != 1 || some[0] == Left || notes != 1 {
		t.Fatal(some, notes)
	}
	must(t, os.RemoveAll(filepath.Join(root, "temp")))
	if some, notes = look("strange"); len(some) != 1 || notes != 0 {
		t.Fatal(some, notes)
	}
}

// A session of DeepSeek Harness is found where it lies, packed, and what it says
// counts.
func TestBehindHearsDsh(t *testing.T) {
	home := testenv.Home(t)
	root := testenv.Left(t, home)
	paths, err := appdir.Resolve()
	must(t, err)
	look := func() (int, []string) {
		t.Helper()
		r, err := Behind(t.Context(), Options{Home: home, Paths: paths}, []string{root}, scan.RunWithDiscovery(home, appdir.Config{}, nil, true).Items)
		must(t, err)
		return len(r.Units), r.Warnings
	}
	if n, notes := look(); n != 1 || len(notes) != 0 {
		t.Fatal(n, notes)
	}
	for name, c := range map[string]struct {
		version, short int
		text           string
		left, notes    int
	}{
		"to keep it":         {4, 0, "temp 不要删", 0, 0},
		"something else":     {4, 0, "把成片调亮一点", 1, 0},
		"the end is missing": {4, 8, "把成片调亮一点", 0, 1},
		"another format":     {5, 0, "把成片调亮一点", 0, 1},
	} {
		talked(t, home, root, c.version, c.short, c.text)
		if n, notes := look(); n != c.left || len(notes) != c.notes || c.notes > 0 && !strings.HasSuffix(notes[0], root+"；用过 dsh") {
			t.Errorf("%s: %d %q", name, n, notes)
		}
	}
}

// talked writes a session of DeepSeek Harness, without its last bytes.
func talked(t *testing.T, home, root string, version, short int, text string) {
	t.Helper()
	var b bytes.Buffer
	w, err := zstd.NewWriter(&b)
	must(t, err)
	for _, line := range []map[string]any{
		{"type": "session", "version": version, "cwd": root},
		{"type": "user/message", "time": time.Now().UnixMilli(), "data": map[string]any{"source": map[string]any{"kind": "user"}, "content": []any{map[string]any{"type": "text", "text": text}}}},
	} {
		must(t, json.NewEncoder(w).Encode(line))
		must(t, w.Flush())
	}
	must(t, w.Close())
	path := filepath.Join(home, ".dsh", "sessions", "--film--", "session-1", "session.v4.jsonl.zstd")
	must(t, os.MkdirAll(filepath.Dir(path), 0700))
	must(t, os.WriteFile(path, b.Bytes()[:b.Len()-short], 0600))
}

// Between the list and the clean-up somebody may have spoken of it.
func TestBehindListensAgain(t *testing.T) {
	old := recycle
	recycle = remove
	t.Cleanup(func() { recycle = old })
	for name, c := range map[string]struct {
		say     string
		because string
		dsh     int // the version of its format
	}{
		"nothing new":   {"", "", 0},
		"elsewhere":     {"把成片调亮一点", "", 0},
		"keep it":       {"temp 不要删，我还要用", "可能还有用", 0},
		"spoken of now": {"看看 temp/sdk.zip", "可能还有用", 0},
		"who knows":     {"把成片调亮一点", "可能还有用", 5},
	} {
		t.Run(name, func(t *testing.T) {
			home := testenv.Home(t)
			root := testenv.Left(t, home)
			paths, err := appdir.Resolve()
			must(t, err)
			o := Options{Home: home, Paths: paths}
			r, err := Behind(t.Context(), o, []string{root}, scan.RunWithDiscovery(home, o.Config, nil, true).Items)
			must(t, err)
			if len(r.Units) != 1 {
				t.Fatalf("%+v", r.Units)
			}
			if c.dsh > 0 {
				talked(t, home, root, c.dsh, 0, c.say)
			} else if c.say != "" {
				// In a session that was not there when the list was made.
				b, err := json.Marshal(map[string]any{"type": "user", "cwd": root, "sessionId": "s2", "timestamp": time.Now().UTC().Format(time.RFC3339Nano), "message": map[string]any{"role": "user", "content": c.say}})
				must(t, err)
				must(t, os.WriteFile(filepath.Join(home, ".claude", "projects", "film", "00000000-0000-4000-8000-000000000003.jsonl"), append(b, '\n'), 0600))
			}
			var got safety.Result
			_, err = r.Clean(t.Context(), "run", o, []Pick{{r.Units[0].ID, "path"}}, func(_ *Unit, _ string, res *safety.Result) {
				if res != nil {
					got = *res
				}
			})
			must(t, err)
			if (got.Error == "") != (c.because == "") || !strings.Contains(got.Error, c.because) || exists(filepath.Join(root, "temp")) != (c.because != "") {
				t.Errorf("%+v", got)
			}
		})
	}
}

// What the scan did not list may say that something is needed.
func TestBehindMissesNoSession(t *testing.T) {
	const dir = ".claude/projects"
	line := func(root, text string) []byte {
		b, _ := json.Marshal(map[string]any{"type": "user", "cwd": root, "timestamp": time.Now().UTC().Format(time.RFC3339Nano), "message": map[string]any{"role": "user", "content": text}})
		return append(b, '\n')
	}
	for name, c := range map[string]struct {
		do     func(t *testing.T, home, root string)
		listed bool
		warned bool
	}{
		"as it was": {func(t *testing.T, home, root string) {}, true, false},
		"a session under another name": {func(t *testing.T, home, root string) {
			must(t, os.WriteFile(filepath.Join(home, dir, "film", "old-session.jsonl"), line(root, "temp 不要删"), 0600))
		}, false, false},
		"a file that is no session": {func(t *testing.T, home, root string) {
			must(t, os.WriteFile(filepath.Join(home, dir, "film", "note.txt"), line(root, "temp 不要删"), 0600))
		}, true, false},
		"one folder of sessions is a link": {func(t *testing.T, home, root string) {
			other := t.TempDir()
			must(t, os.WriteFile(filepath.Join(other, "s.jsonl"), line(root, "temp 不要删"), 0600))
			junction(t, filepath.Join(home, dir, "other"), other)
		}, false, true},
		"its folder for notes is a link": {func(t *testing.T, home, root string) {
			junction(t, filepath.Join(home, dir, "film", "memory"), t.TempDir())
		}, true, false},
		"all of them are elsewhere": {func(t *testing.T, home, root string) {
			moved := filepath.Join(t.TempDir(), "claude")
			must(t, os.Rename(filepath.Join(home, ".claude"), moved))
			junction(t, filepath.Join(home, ".claude"), moved)
		}, false, true},
		"on a drive that is away": {func(t *testing.T, home, root string) {
			moved := filepath.Join(t.TempDir(), "claude")
			must(t, os.Rename(filepath.Join(home, ".claude"), moved))
			junction(t, filepath.Join(home, ".claude"), moved)
			must(t, os.Rename(moved, moved+"-away"))
		}, false, true},
		"no sessions at all": {func(t *testing.T, home, root string) {
			must(t, os.RemoveAll(filepath.Join(home, ".claude")))
		}, false, false},
	} {
		t.Run(name, func(t *testing.T) {
			home := testenv.Home(t)
			root := testenv.Left(t, home)
			paths, err := appdir.Resolve()
			must(t, err)
			c.do(t, home, root)
			r, err := Behind(t.Context(), Options{Home: home, Paths: paths}, []string{root}, scan.RunWithDiscovery(home, appdir.Config{}, nil, true).Items)
			if c.warned {
				// It is told by the name on the disk, whatever the home was given by.
				told := func(h string) bool {
					return strings.HasPrefix(err.Error(), "读不出会话，什么也没有列出: "+h)
				}
				if r != nil || err == nil || !slices.ContainsFunc(homes(home), told) {
					t.Error(r, err)
				}
				return
			}
			must(t, err)
			if len(r.Units) == 1 != c.listed || len(r.Warnings) != 0 {
				t.Errorf("%d units, %q", len(r.Units), r.Warnings)
			}
		})
	}
}

// A copy is no copy too many if somebody wants to keep it, before the look or
// after it.
func TestBehindKeepsWhatWasSaidToStay(t *testing.T) {
	was := recycle
	recycle = remove
	t.Cleanup(func() { recycle = was })
	home := testenv.Home(t)
	root := testenv.Left(t, home)
	paths, err := appdir.Resolve()
	must(t, err)
	at := time.Now().Add(-48 * time.Hour)
	testenv.Aged(t, filepath.Join(root, `备份\a.mp4`), 30e6, at.Add(1000*time.Second))
	testenv.Aged(t, filepath.Join(root, `n\1.txt`), 10, at) // a project of more than two folders
	testenv.Aged(t, filepath.Join(root, `n\2.txt`), 11, at)
	o := Options{Home: home, Paths: paths}
	say := filepath.Join(home, ".claude", "projects", "film", "00000000-0000-4000-8000-000000000003.jsonl")
	said := func(text string) {
		b, _ := json.Marshal(map[string]any{"type": "user", "cwd": root, "sessionId": "s2", "timestamp": time.Now().UTC().Format(time.RFC3339Nano), "message": map[string]any{"role": "user", "content": text}})
		must(t, os.WriteFile(say, append(b, '\n'), 0600))
	}
	copies := func() (r *Report, copy *Unit) {
		r, err := Behind(t.Context(), o, []string{root}, scan.RunWithDiscovery(home, o.Config, nil, true).Items)
		must(t, err)
		for _, u := range r.Units {
			if u.Why != Left {
				copy = u
			}
		}
		return r, copy
	}
	r, u := copies()
	if u == nil {
		t.Fatalf("no copy found: %+v", r.Units)
	}
	goes := filepath.Base(u.Path)
	for i, text := range []string{goes + " 不要删，这是给客户的", goes + "\\a.mp4 先留着", "都别动，整个文件夹保持原样，一个文件都不要删"} {
		said(text)
		if _, u := copies(); u != nil {
			t.Errorf("%s: listed %s", text, u.Path)
		}
		_, err := r.Clean(t.Context(), fmt.Sprint("run", i), o, []Pick{{u.ID, "path"}}, func(u *Unit, _ string, res *safety.Result) {
			if res != nil && res.Error != errSaid.Error() || !exists(u.Path) {
				t.Errorf("%s: %+v", text, res)
			}
		})
		must(t, err)
	}
	for _, text := range []string{"两份都留着", goes + "那份是我手动拷的"} {
		said(text)
		if _, u := copies(); u != nil {
			t.Errorf("%s: listed %s", text, u.Path)
		}
	}
	// One session that nobody can read may say the same.
	must(t, os.Remove(say))
	other := filepath.Join(filepath.Dir(say), "00000000-0000-4000-8000-000000000009.jsonl")
	must(t, os.WriteFile(other, []byte("{}\n"), 0600))
	locked, err := os.OpenFile(other, os.O_RDWR, 0)
	must(t, err)
	defer locked.Close()
	must(t, windows.LockFileEx(windows.Handle(locked.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1<<30, 0, &windows.Overlapped{}))
	if r, err := Behind(t.Context(), o, []string{root}, scan.RunWithDiscovery(home, o.Config, nil, true).Items); r != nil || err == nil {
		t.Errorf("%+v %v", r, err)
	}
	_, err = r.Clean(t.Context(), "run", o, []Pick{{u.ID, "path"}}, func(u *Unit, _ string, res *safety.Result) {
		if res != nil && res.Error != errUnsure.Error() || !exists(u.Path) {
			t.Errorf("%+v", res)
		}
	})
	must(t, err)
	must(t, windows.UnlockFileEx(windows.Handle(locked.Fd()), 0, 1<<30, 0, &windows.Overlapped{}))
	if r, u := copies(); u == nil {
		t.Errorf("not listed any more: %+v %q", r.Units, r.Warnings)
	}
}

func lookAt(t *testing.T, home string, roots ...string) *Report {
	t.Helper()
	paths, err := appdir.Resolve()
	must(t, err)
	o := Options{Home: home, Paths: paths}
	r, err := Behind(t.Context(), o, roots, scan.RunWithDiscovery(home, o.Config, nil, true).Items)
	must(t, err)
	return r
}

// A film was rendered somewhere for the time being, and then copied to where it
// was handed over.
func TestBehindKeepsTheOneHandedOver(t *testing.T) {
	for _, dir := range []string{"临时", "temp_render", "staging", "build", "渲染"} {
		home := testenv.Home(t)
		root := testenv.Left(t, home)
		at := time.Now().Add(-48 * time.Hour)
		for i, n := range []string{"1.txt", "2.txt", "3.txt"} {
			testenv.Aged(t, filepath.Join(root, "n", n), int64(10+i), at)
		}
		testenv.Aged(t, filepath.Join(root, dir, "片尾.mp4"), 31e6, at.Add(12*time.Second))
		testenv.Aged(t, filepath.Join(root, "交付", "片尾.mp4"), 31e6, at.Add(18*time.Second))
		b, _ := json.Marshal(map[string]any{"type": "assistant", "cwd": root, "sessionId": "s2", "timestamp": at.Add(26 * time.Second).UTC().Format(time.RFC3339Nano), "message": map[string]any{"stop_reason": "end_turn", "content": []any{map[string]any{"type": "text", "text": `片尾做好了，在 交付\片尾.mp4，可以直接发给客户。`}}}})
		must(t, os.WriteFile(filepath.Join(home, ".claude", "projects", "film", "00000000-0000-4000-8000-000000000003.jsonl"), append(b, '\n'), 0600))
		for _, u := range lookAt(t, home, root).Units {
			if strings.HasPrefix(u.Path, filepath.Join(root, "交付")) {
				t.Errorf("%s: listed %s, keeps %s", dir, u.Path, u.Keep)
			}
		}
	}
}

// Another project uses the folder through a link.
func TestBehindSeesLinksFromElsewhere(t *testing.T) {
	home := testenv.Home(t)
	root := testenv.Left(t, home)
	other := filepath.Join(t.TempDir(), "game")
	must(t, os.MkdirAll(other, 0700))
	if r := lookAt(t, home, root, other); len(r.Units) != 1 {
		t.Fatal(len(r.Units))
	}
	junction(t, filepath.Join(other, "sdk"), filepath.Join(root, "temp"))
	if r := lookAt(t, home, root, other); len(r.Units) != 0 {
		t.Errorf("listed %s", r.Units[0].Path)
	}
}

// The user took it back out of the bin, and will want to keep it. What was
// deleted for good can come back too, from a backup.
func TestBehindLeavesWhatCameBack(t *testing.T) {
	t.Run("from the bin", func(t *testing.T) { cameBack(t, "recycle-bin", nil) })
	t.Run("from a backup", func(t *testing.T) { cameBack(t, "", trash.ErrDestroyed) })
}

func cameBack(t *testing.T, dest string, why error) {
	was := recycle
	t.Cleanup(func() { recycle = was })
	bin := filepath.Join(t.TempDir(), "bin")
	recycle = func(p string) (string, error) { return dest, cmp.Or(os.Rename(p, bin), why) }
	home := testenv.Home(t)
	root := testenv.Left(t, home)
	paths, err := appdir.Resolve()
	must(t, err)
	r := lookAt(t, home, root)
	if len(r.Units) != 1 {
		t.Fatal(len(r.Units))
	}
	temp := r.Units[0].Path
	_, err = r.Clean(t.Context(), "run", Options{Home: home, Paths: paths}, []Pick{{r.Units[0].ID, "path"}}, func(*Unit, string, *safety.Result) {})
	must(t, err)
	gone(t, temp)
	must(t, os.Rename(bin, temp))
	if r = lookAt(t, home, root); len(r.Units) != 0 {
		t.Errorf("listed %s again", r.Units[0].Path)
	}
}
