package dupes

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/zixin947/ajk/internal/leftover"
	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
)

// What is wrong with one project must not silence or stop the others.

// studio is a folder of projects. In each an agent left temp\sdk.zip.
type studio struct {
	t     *testing.T
	home  string
	above string
	roots []string
	in    string // the folder of the next session
	talks int
	o     Options
}

func newStudio(t *testing.T, names ...string) *studio {
	t.Helper()
	b := newBox(t)
	above, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	s := &studio{t: t, home: b.o.Home, above: above, o: Options{Home: b.o.Home, Paths: b.o.Paths}}
	for _, name := range names {
		was := testenv.Left(t, s.home)
		root := filepath.Join(above, name)
		must(t, os.Rename(was, root))
		talk := filepath.Join(s.home, ".claude", "projects", "film", "00000000-0000-4000-8000-000000000001.jsonl")
		lines, err := os.ReadFile(talk)
		must(t, err)
		must(t, os.Remove(talk))
		s.in = name
		quoted := func(path string) string { b, _ := json.Marshal(path); return strings.Trim(string(b), `"`) }
		s.session(strings.ReplaceAll(string(lines), quoted(was), quoted(root)))
		s.roots = append(s.roots, root)
	}
	s.in = "above"
	return s
}

func (s *studio) session(text string) (path string) {
	s.t.Helper()
	s.talks++
	path = filepath.Join(s.home, ".claude", "projects", s.in, fmt.Sprintf("00000000-0000-4000-8000-0000000001%02d.jsonl", s.talks))
	must(s.t, os.MkdirAll(filepath.Dir(path), 0700))
	must(s.t, os.WriteFile(path, []byte(text), 0600))
	return path
}

// opened is a session in a folder in which nothing is done.
func (s *studio) opened(folder string) (path string) {
	b, _ := json.Marshal(map[string]any{"type": "user", "cwd": folder, "timestamp": time.Now().UTC().Format(time.RFC3339Nano), "message": map[string]any{"role": "user", "content": "看看这里有什么"}})
	return s.session(string(b) + "\n")
}

func (s *studio) behind(roots ...string) (*Report, error) {
	return Behind(s.t.Context(), s.o, roots, scan.RunWithDiscovery(s.home, s.o.Config, nil, true).Items)
}

func (s *studio) lists(r *Report, want ...string) {
	s.t.Helper()
	got := []string{}
	for _, u := range r.Units {
		rel, _ := filepath.Rel(s.above, u.Path)
		got = append(got, filepath.ToSlash(rel))
	}
	if slices.Sort(got); !slices.Equal(got, want) {
		s.t.Fatalf("listed %q, want %q; %q", got, want, r.Warnings)
	}
}

func shut(t *testing.T, path string) (open func()) {
	t.Helper()
	name, err := windows.UTF16PtrFromString(path)
	must(t, err)
	h, err := windows.CreateFile(name, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, 0, 0)
	must(t, err)
	return func() { windows.CloseHandle(h) }
}

func TestAFileOfOneProjectSilencesNoOther(t *testing.T) {
	s := newStudio(t, "a", "b")
	s.opened(s.above) // which makes them one
	bad := filepath.Join(s.roots[1], "make.py")
	must(t, os.WriteFile(bad, []byte("print(1)"), 0600))
	open := shut(t, bad)
	r, err := s.behind(append(s.roots, s.above)...)
	must(t, err)
	s.lists(r, "a/temp")
	if len(r.Warnings) != 1 || !strings.HasSuffix(r.Warnings[0], bad) {
		t.Errorf("%q", r.Warnings)
	}
	open()
	r, err = s.behind(append(s.roots, s.above)...)
	must(t, err)
	s.lists(r, "a/temp", "b/temp")
}

func TestASessionOfOneProjectSilencesNoOther(t *testing.T) {
	s := newStudio(t, "a", "b")
	s.in = "b"
	defer shut(t, s.opened(s.roots[1]))()
	r, err := s.behind(s.roots...)
	must(t, err)
	s.lists(r, "a/temp")
	if len(r.Warnings) != 1 || !strings.HasPrefix(r.Warnings[0], "读不出这个会话") {
		t.Errorf("%q", r.Warnings)
	}
	// Two projects may share a folder of sessions. Then it can be of either.
	s.opened(s.roots[0])
	if r, err := s.behind(s.roots...); r != nil || err == nil {
		t.Error(r, err)
	}
}

func TestAFolderOfTooManyFilesIsSplit(t *testing.T) {
	s := newStudio(t, "a", "b")
	s.opened(s.above)
	was := crowd
	t.Cleanup(func() { crowd = was })
	crowd = 3 // each project has two
	r, err := s.behind(append(s.roots, s.above)...)
	must(t, err)
	s.lists(r, "a/temp", "b/temp")
	if len(r.Warnings) != 0 {
		t.Errorf("%q", r.Warnings)
	}
	// One that is too large by itself is named.
	for i := range 5 {
		must(t, os.WriteFile(filepath.Join(s.roots[1], fmt.Sprint(i, ".txt")), []byte("x"), 0600))
	}
	r, err = s.behind(append(s.roots, s.above)...)
	must(t, err)
	s.lists(r, "a/temp")
	if len(r.Warnings) != 1 || r.Warnings[0] != errCrowd.Error()+": "+s.roots[1] {
		t.Errorf("%q", r.Warnings)
	}
}

// One project went away between the list and the clean-up.
func TestTroubleInOneProjectStopsNoOther(t *testing.T) {
	s := newStudio(t, "a", "b")
	r, err := s.behind(s.roots...)
	must(t, err)
	s.lists(r, "a/temp", "b/temp")
	var picks []Pick
	for _, u := range r.Units {
		picks = append(picks, Pick{u.ID, "path"})
	}
	must(t, os.Rename(s.roots[1], s.roots[1]+" moved"))
	went, stayed := []string{}, map[string]string{}
	_, err = r.Clean(t.Context(), "run", s.o, picks, func(u *Unit, _ string, res *safety.Result) {
		switch {
		case res == nil:
		case res.Error == "":
			went = append(went, u.Path)
		default:
			stayed[u.Path] = res.Error
		}
	})
	must(t, err)
	if len(went) != 1 || filepath.Dir(went[0]) != s.roots[0] || !strings.HasPrefix(stayed[filepath.Join(s.roots[1], "temp")], "读不出这个文件夹") {
		t.Errorf("went %q, stayed %q", went, stayed)
	}
}

// brokenJudge has a mistake in it.
type brokenJudge struct{ judge }

func (brokenJudge) Find(context.Context, string, func(string) bool) ([]leftover.Leaf, error) {
	panic("a mistake")
}

func TestAMistakeEndsNothing(t *testing.T) {
	b := newBox(t)
	b.put("temp/more.bin", b.data(12), 5)
	u := b.quick("temp/more.bin")["temp/more.bin"]
	if r, err := Quick(t.Context(), b.root, b.o, b.o.known, brokenJudge{judge{b: b}}); r != nil || err == nil || !strings.Contains(err.Error(), "a mistake") {
		t.Error(r, err)
	}
	b.r.again = func(context.Context) (Seen, error) { return brokenJudge{judge{b: b}}, nil }
	b.refused("a mistake", Pick{u.ID, "path"})
	err := func() (err error) {
		defer leftover.Caught(&err)
		pool(t.Context(), 100, 4, func(i int) {
			if i == 7 {
				panic("seven")
			}
		})
		return nil
	}()
	if err == nil || !strings.Contains(err.Error(), "seven") {
		t.Error(err)
	}
}

// What could never be cleaned is not listed.
func TestWhatCannotGoIsNotListed(t *testing.T) {
	for name, c := range map[string]struct {
		do     func(b *box)
		listed bool
	}{
		"nothing special": {func(b *box) {}, true},
		"a second name elsewhere": {func(b *box) {
			must(b.t, os.Link(b.path("temp/probe/x.bin"), b.path("work/x.bin")))
		}, false},
		"a path too long for the recycle bin": {func(b *box) {
			deep := b.path("temp/probe")
			for len(deep) < 260 {
				deep = filepath.Join(deep, strings.Repeat("d", 60))
			}
			must(b.t, os.MkdirAll(deep, 0700))
			must(b.t, os.WriteFile(filepath.Join(deep, "y.txt"), []byte("y"), 0600))
		}, false},
		// The recycle bin keeps that too.
		"a second stream": {func(b *box) {
			must(b.t, os.WriteFile(b.path("temp/probe/x.bin")+":notes", []byte("mine"), 0600))
		}, true},
	} {
		t.Run(name, func(t *testing.T) {
			b := newBox(t)
			b.put("work/film.mp4", b.data(1), 0)
			b.put("temp/probe/x.bin", b.data(11), 0)
			c.do(b)
			b.put("temp/probe/last.txt", []byte("last"), 0)
			units := b.quick("temp/probe")
			if (units["temp/probe"] != nil) != c.listed {
				t.Fatal(b.show())
			}
			if c.listed {
				if res := b.clean(Pick{units["temp/probe"].ID, "path"})[0]; res.Error != "" {
					t.Error(res.Error)
				}
			}
		})
	}
}

// The home may be given by its short name, as RUNNER~1, or by that of a link. What
// an agent keeps there is still its own.
func TestTheHomeHasMoreThanOneName(t *testing.T) {
	home := testenv.Home(t)
	root := testenv.Left(t, home)
	link := filepath.Join(t.TempDir(), "h")
	junction(t, link, home)
	for _, name := range []string{home, long(home), short(t, home), link} {
		for _, at := range []string{home, long(home), link} {
			for _, dir := range []string{".claude", `.claude\projects\film`} {
				if got, err := Whereabouts(name, filepath.Join(at, dir)); err == nil || err.Error() != "Agent 数据目录" {
					t.Errorf("home %s, %s in %s: %q %v", name, dir, at, got, err)
				}
			}
		}
		if got, err := Whereabouts(name, root); err != nil || got != long(root) {
			t.Error(name, got, err)
		}
	}
}

// Git does not open the repository of another account unless the user said that
// it may.
func TestARepositoryOfAnotherAccount(t *testing.T) {
	b := newBox(t)
	b.git("init", "-q", "--template=")
	b.put("a.txt", []byte("a"), 0)
	b.git("add", "a.txt")
	has := func(want bool) {
		t.Helper()
		names, ok := listed(t.Context(), b.root)
		if ok != want || ok && !slices.Contains(names, "a.txt") {
			t.Errorf("%q %v, want %v", names, ok, want)
		}
	}
	has(true)
	// What git was told for all of this computer must not decide here.
	system := filepath.Join(b.o.Home, "system")
	gitEnv = []string{"GIT_TEST_ASSUME_DIFFERENT_OWNER=1", "GIT_CONFIG_SYSTEM=" + system}
	t.Cleanup(func() { gitEnv = nil })
	has(false)
	must(t, os.WriteFile(system, []byte("[safe]\n\tdirectory = *\n"), 0600))
	has(true)
	must(t, os.Remove(system))
	has(false)
	must(t, os.WriteFile(filepath.Join(b.o.Home, ".gitconfig"), []byte("[safe]\n\tdirectory = J:/other\n"), 0600))
	has(false)
	must(t, os.WriteFile(filepath.Join(b.o.Home, ".gitconfig"), fmt.Appendf(nil, "[safe]\n\tdirectory = J:/other\n\tdirectory = %s\n", filepath.ToSlash(b.root)), 0600))
	has(true)
}
