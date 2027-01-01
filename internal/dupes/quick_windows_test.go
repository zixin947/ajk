package dupes

import (
	"context"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/leftover"
	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/scan"
)

// judge stands in for the model.
type judge struct {
	b      *box
	leaves []string
	more   int // files it saw that are not there
	stays  []string
	shown  []string
}

func (judge) Deaf(string) error { return nil }
func (judge) CheckCopies(context.Context, string, []string) (map[string]leftover.CopyBlock, error) {
	return nil, nil
}
func (judge) Named(string) []string { return []string{"a", "b", "c", "d", "e", "f"} }
func (j judge) Promised(path string) bool {
	return slices.ContainsFunc(j.stays, func(s string) bool { return strings.EqualFold(j.b.path(s), path) })
}
func (j judge) Shown(path string) bool {
	return slices.ContainsFunc(j.shown, func(s string) bool { return strings.EqualFold(j.b.path(s), path) })
}
func (j judge) Find(_ context.Context, root string, skip func(string) bool) (list []leftover.Leaf, _ error) {
	for _, name := range j.leaves {
		l := leftover.Leaf{Path: j.b.path(name), Signs: []string{"temp"}, Files: j.more}
		if root != j.b.root || !exists(l.Path) || skip(l.Path) {
			continue
		}
		must(j.b.t, filepath.WalkDir(l.Path, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				l.Dir = true
				return err
			}
			i, err := d.Info()
			l.Bytes += i.Size()
			l.Files++
			return err
		}))
		list = append(list, l)
	}
	return list, nil
}

// again judges as before.
func again(list ...judge) func(context.Context) (Seen, error) {
	return func(context.Context) (Seen, error) { return judges(list), nil }
}

type judges []judge

func (judges) Deaf(string) error { return nil }
func (judges) CheckCopies(context.Context, string, []string) (map[string]leftover.CopyBlock, error) {
	return nil, nil
}
func (judges) Named(string) []string { return nil }
func (l judges) Promised(path string) bool {
	return slices.ContainsFunc(l, func(j judge) bool { return j.Promised(path) })
}
func (l judges) Shown(path string) bool {
	return slices.ContainsFunc(l, func(j judge) bool { return j.Shown(path) })
}
func (l judges) Find(ctx context.Context, root string, skip func(string) bool) (all []leftover.Leaf, _ error) {
	for _, j := range l {
		list, _ := j.Find(ctx, root, skip)
		all = append(all, list...)
	}
	return all, nil
}

// quick is find without reading, with what the model would say.
func (b *box) quick(leaves ...string) map[string]*Unit {
	b.t.Helper()
	b.settle()
	r, err := Quick(b.t.Context(), b.root, b.o, b.o.known, judge{b: b, leaves: leaves})
	must(b.t, err)
	r.again = again(judge{b: b, leaves: leaves})
	b.r = r
	units := map[string]*Unit{}
	for _, u := range r.Units {
		units[b.rel(u.Path)] = u
	}
	return units
}

func (b *box) quickly(want ...string) {
	b.t.Helper()
	slices.Sort(want)
	if got := slices.Sorted(maps.Keys(b.quick())); !slices.Equal(got, want) {
		b.t.Fatalf("listed %q, want %q%s", got, want, b.show())
	}
}

func TestQuickFindsCopies(t *testing.T) {
	t.Run("folder", func(t *testing.T) {
		b := newBox(t)
		x, y := b.data(11), b.data(3)
		b.put("a/x.mp4", x, 0)
		b.put("a/in/y.bin", y, 0)
		b.now("b/x.mp4", x)
		b.now("b/in/y.bin", y)
		b.dirs["b"] = 10
		b.dirs["b/in"] = 10
		b.quickly("b")
		b.cleanAll()
	})
	t.Run("large file", func(t *testing.T) {
		b := newBox(t)
		x := b.data(3 * kb)
		b.put("film/one.mp4", x, 0)
		b.put("again/one.mp4", x, 5)
		b.put("again/more.mp4", b.data(4*kb), 5)
		b.quickly("again/one.mp4")
		b.cleanAll()
	})
	t.Run("archive", func(t *testing.T) {
		b := newBox(t)
		inTools(b, stored, part{"t/a.bin", b.data(11)}, part{"t/b.bin", b.data(3)}, part{"t/large.bin", b.data(2 * kb)})
		b.quickly("dl/t.zip")
		b.cleanAll()
	})
}

// Similarity alone must never reach the picker. If a verified copy changes
// after the scan, the independent recheck must still catch it.
func TestQuickIsNotFooled(t *testing.T) {
	for _, archive := range []bool{false, true} {
		t.Run(fmt.Sprintf("keep empty marker/archive=%t", archive), func(t *testing.T) {
			b := newBox(t)
			body := b.data(11)
			want, marker := "later", "first/__init__.py"
			if archive {
				inTools(b, stored, part{"t/__init__.py", nil}, part{"t/x.bin", body})
				want, marker = "dl/t.zip", "tools/t/__init__.py"
			} else {
				for dir, at := range map[string]int{"first": 0, "later": 5} {
					b.put(dir+"/x.bin", body, at)
					b.put(dir+"/__init__.py", nil, at)
				}
			}
			b.quickly(want)
			must(t, os.Remove(b.path(marker)))
			b.refused("", Pick{b.r.Units[0].ID, "path"})
			b.quickly()
		})
	}
	t.Run("small", func(t *testing.T) {
		b := newBox(t)
		b.put("a/x.json", b.data(11), 0)
		b.put("a/y.mp4", b.data(1), 0)
		b.put("b/x.json", b.data(11), 5)
		b.put("b/y.mp4", b.data(1), 5)
		b.dirs["b"] = 5
		b.quickly()
	})
	t.Run("large", func(t *testing.T) {
		b := newBox(t)
		x := b.data(3 * kb)
		y := slices.Clone(x)
		y[700*kb]++ // between two samples
		b.put("film/one.mp4", x, 0)
		b.put("again/one.mp4", x, 5)
		b.put("again/more.mp4", b.data(4*kb), 5)
		b.quickly("again/one.mp4")
		b.put("again/one.mp4", y, 5)
		b.refused("改动", Pick{b.r.Units[0].ID, "path"})
		b.quickly()
		b.quickly()
	})
	t.Run("archive", func(t *testing.T) {
		b := newBox(t)
		old, now := b.data(11), b.data(11)
		inTools(b, stored, part{"t/a.bin", old}, part{"t/b.bin", b.data(3)})
		b.quickly("dl/t.zip")
		b.put("tools/t/a.bin", now, 0)
		b.refused("", Pick{b.r.Units[0].ID, "path"})
		b.quickly()
		b.quickly()
	})
	t.Run("preserved timestamps", func(t *testing.T) {
		b := newBox(t)
		x := b.data(12)
		b.put("first/helper.bin", x, 0)
		p := b.put("second/helper.bin", x, 5)
		stamp(t, p, b.when(5), b.when(0))
		b.dirs["second"] = 5
		b.quickly("second")
		must(t, os.WriteFile(p, b.data(12), 0600))
		stamp(t, p, b.when(5), b.when(0))
		b.quickly()
	})
	t.Run("comment in a zip", func(t *testing.T) {
		b := newBox(t)
		inTools(b, stored, part{"t/a.bin", b.data(11)}, part{"t/b.bin", b.data(3)})
		z, err := os.ReadFile(b.path("dl/t.zip"))
		must(t, err)
		b.put("dl/t.zip", append(z, "more that nobody lists"...), 0)
		b.quickly()
	})
}

func TestQuickBudgetSkipsOnlyOversizedPairs(t *testing.T) {
	b := newBox(t)
	for i, name := range []string{"large", "small"} {
		x := b.data(50 - 38*i)
		b.put(name+"/x.bin", x, 0)
		b.put(name+"-copy/x.bin", x, 5)
	}
	b.settle()
	f, err := survey(t.Context(), b.root, b.o)
	must(t, err)
	units, _ := f.pick(f.guess())
	if len(units) != 2 {
		t.Fatalf("expected two comparisons, got %d", len(units))
	}
	v := f.verifier()
	v.bytes = 52 * kb
	if v.proven(units[0]) || !v.limited || !v.proven(units[1]) {
		t.Fatalf("oversized pair consumed the rest of the budget: %d", v.bytes)
	}
}

func TestLeftoverGoes(t *testing.T) {
	for _, name := range []string{"temp/probe", "temp/raw.bin"} {
		t.Run(name, func(t *testing.T) {
			b := newBox(t)
			b.put("temp/probe/x.bin", b.data(11), 0)
			b.put("temp/probe/in/empty", nil, 0)
			b.put("temp/raw.bin", b.data(12), 0)
			b.put("temp/keep.py", b.data(1), 0)
			units := b.quick(name)
			u := units[name]
			if len(units) != 1 || u == nil || u.Why != Left || u.Keep != "" || u.Alt || u.Choice || u.Mentioned != 6 || len(u.Mentions) != 5 {
				t.Fatal(b.show())
			}
			before := len(b.tree())
			res := b.clean(Pick{u.ID, "path"})[0]
			if res.Error != "" || res.Bytes != u.Bytes || res.Mode != scan.Trash {
				t.Fatalf("%+v", res)
			}
			gone(t, b.path(name))
			if after := len(b.tree()); after != before-u.Files || !exists(b.path("temp/keep.py")) {
				t.Errorf("had %d files, has %d", before, after)
			}
			if e := b.events()[1]; e.Kind != KindLeft || e.Path != b.path(name) {
				t.Errorf("%+v", e)
			}
			b.refused("", Pick{u.ID, "path"})
			if err := b.r.Check([]Pick{{u.ID, "keep"}}); err == nil {
				t.Error("there is no other side")
			}
		})
	}
}

func TestLeftoverStays(t *testing.T) {
	for _, c := range []struct {
		name, because string
		do            func(b *box)
	}{
		{"written", "改动", func(b *box) { b.put("temp/probe/x.bin", b.data(11), 3) }},
		{"longer", "改动", func(b *box) { b.put("temp/probe/x.bin", b.data(12), 0) }},
		{"a new file", "改动", func(b *box) { b.put("temp/probe/new.txt", []byte("mine"), 0) }},
		{"a file less", "改动", func(b *box) { must(b.t, os.Remove(b.path("temp/probe/y.bin"))) }},
		{"a link", "改动", func(b *box) { b.junction("temp/probe/link", b.path("work")) }},
		{"a link on the way there", "改动", func(b *box) {
			must(b.t, os.Rename(b.path("temp"), b.path("moved")))
			if err := os.Symlink(b.path("moved"), b.path("temp")); err != nil {
				b.t.Skip("no right to make links:", err)
			}
		}},
		{"another kind of link there", "", func(b *box) {
			must(b.t, os.Rename(b.path("temp"), b.path("moved")))
			b.junction("temp", b.path("moved"))
		}},
		{"in use by now", "可能还有用", func(b *box) { b.r.again = again(judge{b: b, leaves: []string{"work"}}) }},
		{"only a part is idle", "可能还有用", func(b *box) { b.r.again = again(judge{b: b, leaves: []string{"temp/probe/x.bin"}}) }},
		{"nobody can tell", "没能重新判断", func(b *box) {
			b.r.again = func(context.Context) (Seen, error) { return nil, os.ErrPermission }
		}},
		{"another rule", "普通清理", func(b *box) { b.knows("temp") }},
		{"another rule inside", "普通清理", func(b *box) { b.knows("temp/probe/build") }},
		{"kept by the user", "白名单", func(b *box) {
			b.o.Config.Protect.Paths = []string{b.path("temp")}
			must(b.t, b.o.Paths.SaveConfig(b.o.Config))
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := newBox(t)
			b.put("work/film.mp4", b.data(1), 0)
			b.put("temp/probe/x.bin", b.data(11), 0)
			b.put("temp/probe/y.bin", b.data(1), 0)
			u := b.quick("temp/probe")["temp/probe"]
			if u == nil {
				t.Fatal(b.show())
			}
			c.do(b)
			b.refused(c.because, Pick{u.ID, "path"})
		})
	}
}

// Nothing is listed where another rule, git, the user or a link has a part.
func TestLeftoverIsNotListed(t *testing.T) {
	for name, do := range map[string]func(b *box){
		"another rule":        func(b *box) { b.knows("temp/probe") },
		"another rule inside": func(b *box) { b.knows("temp/probe/in") },
		"another rule above":  func(b *box) { b.knows("temp") },
		"a link inside":       func(b *box) { b.junction("temp/probe/link", b.path("work")) },
		"a link to it":        func(b *box) { b.junction("work/link", b.path("temp/probe")) },
		"a link into it":      func(b *box) { b.junction("work/link", b.path("temp/probe/in")) },
		"kept by the user":    func(b *box) { b.o.Config.Protect.Paths = []string{b.path("temp/probe")} },
		"git": func(b *box) {
			b.git("init", "-q")
			b.git("add", "temp/probe/in/y.bin")
		},
	} {
		t.Run(name, func(t *testing.T) {
			b := newBox(t)
			b.put("work/film.mp4", b.data(1), 0)
			b.put("temp/probe/x.bin", b.data(11), 0)
			b.put("temp/probe/in/y.bin", b.data(1), 0)
			do(b)
			if units := b.quick("temp/probe"); len(units) != 0 {
				t.Error(b.show())
			}
		})
	}
}

// The model read the folder at another moment than the list was made.
func TestLeftoverSeenOtherwise(t *testing.T) {
	b := newBox(t)
	b.put("temp/probe/x.bin", b.data(11), 0)
	b.settle()
	for more, want := range []int{1, 0} {
		r, err := Quick(t.Context(), b.root, b.o, b.o.known, judge{b: b, leaves: []string{"temp/probe"}, more: more})
		if err != nil || len(r.Units) != want {
			t.Errorf("%d files more: %d units, want %d, %v", more, len(r.Units), want, err)
		}
	}
}

// All of what it is in may be idle by now. That is no reason to keep it.
func TestLeftoverInALargerOne(t *testing.T) {
	b := newBox(t)
	b.put("temp/probe/x.bin", b.data(11), 0)
	b.put("temp/more.bin", b.data(12), 0)
	u := b.quick("temp/probe")["temp/probe"]
	b.r.again = again(judge{b: b, leaves: []string{"temp"}})
	if res := b.clean(Pick{u.ID, "path"})[0]; res.Error != "" {
		t.Errorf("%+v", res)
	}
	gone(t, u.Path)
}

// A copy relies on the other one. Both are never offered at once.
func TestLeftoverAndCopies(t *testing.T) {
	build := func(b *box) {
		x := b.data(11)
		b.put("main/one.mp4", x, 0)
		b.put("again/one.mp4", x, 5)
		b.put("again/more.bin", b.data(20), 5)
	}
	for _, c := range []struct {
		name  string
		leaf  string
		wants []string
	}{
		{"the copy itself", "again/one.mp4", []string{"again/one.mp4"}},
		{"holds the copy", "again", []string{"again"}},
		{"holds the one that stays", "main", []string{"again/one.mp4"}},
		{"is the one that stays", "main/one.mp4", []string{"again/one.mp4"}},
		{"elsewhere", "again/more.bin", []string{"again/more.bin", "again/one.mp4"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := newBox(t)
			build(b)
			if got := slices.Sorted(maps.Keys(b.quick(c.leaf))); !slices.Equal(got, c.wants) {
				t.Errorf("listed %q, want %q%s", got, c.wants, b.show())
			}
			for _, res := range b.clean(func() (p []Pick) {
				for _, u := range b.r.Units {
					p = append(p, Pick{u.ID, "path"})
				}
				return p
			}()...) {
				if res.Error != "" {
					t.Errorf("%+v", res)
				}
			}
		})
	}
}

// Several folders are cleaned in one go, and each by its own list.
func TestJoinedReports(t *testing.T) {
	b := newBox(t)
	b.put("temp/probe/x.bin", b.data(11), 0)
	u := b.quick("temp/probe")["temp/probe"]
	first := b.r
	other := bare(t, b.o.Home, t.TempDir())
	other.o = b.o
	other.start = time.Now().Add(-1e6 * time.Second)
	other.put("tmp/run/y.bin", other.data(12), 0)
	v := other.quick("tmp/run")["tmp/run"]
	b.r = Join(first, other.r)
	b.r.again = again(judge{b: b, leaves: []string{"temp/probe"}}, judge{b: other, leaves: []string{"tmp/run"}})
	for _, res := range b.clean(Pick{u.ID, "path"}, Pick{v.ID, "path"}) {
		if res.Error != "" {
			t.Errorf("%+v", res)
		}
	}
	gone(t, u.Path)
	gone(t, v.Path)
}

// Once its copy is gone, the one that was to stay is the only one. It is not
// offered as a leftover, not after a restart either.
func TestWhatWasToStayIsNoLeftover(t *testing.T) {
	for _, side := range []string{"path", "keep"} {
		t.Run(side, func(t *testing.T) {
			b := newBox(t)
			x := b.data(11)
			b.put("temp/one/a.mp4", x, 0)
			b.put("temp/two/a.mp4", x, 5)
			b.put("temp/more.bin", b.data(12), 5)
			var u *Unit
			for _, u = range b.find() {
				u.Alt = true // the user may turn it round
			}
			goes, stays := u.Path, u.Keep
			if side == "keep" {
				goes, stays = stays, goes
			}
			if res := b.clean(Pick{u.ID, side})[0]; res.Error != "" {
				t.Fatalf("%+v", res)
			}
			gone(t, goes)
			offers := func(want ...string) {
				t.Helper()
				b.quick(b.rel(stays), "temp", "temp/more.bin")
				got := []string{}
				for _, u := range b.r.Units {
					got = append(got, b.rel(u.Path))
				}
				if slices.Sort(got); !slices.Equal(got, want) {
					t.Errorf("listed %q, want %q %q", got, want, b.r.Warnings)
				}
			}
			offers("temp/more.bin")
			// What cannot be read is not nothing.
			file := promiseFile(b.o.Paths)
			text, err := os.ReadFile(file)
			must(t, err)
			for _, bad := range []string{`{"copies":[`, "null", "{}", "", `{"copies":null}`} {
				must(t, os.WriteFile(file, []byte(bad), 0600))
				if offers(); len(b.r.Warnings) != 1 {
					t.Errorf("%s: %q", bad, b.r.Warnings)
				}
			}
			must(t, os.WriteFile(file, text, 0600))
			// It stays under another name too.
			must(t, os.Rename(b.path("temp"), b.path("temp2")))
			moved := strings.Replace(b.rel(stays), "temp", "temp2", 1)
			units := b.quick(moved, "temp2", "temp2/more.bin")
			if len(units) != 1 || units["temp2/more.bin"] == nil {
				t.Error(b.show())
			}
			must(t, os.Rename(b.path(moved), b.path("temp2/b.mp4")))
			if units := b.quick("temp2/b.mp4"); len(units) != 0 {
				t.Error(b.show())
			}
		})
	}
}

// A folder is known by all that is in it.
func TestAFolderThatWasToStay(t *testing.T) {
	b := newBox(t)
	x, y := b.data(110), b.data(1)
	b.put("temp/one/a.mp4", x, 0)
	b.put("temp/one/b/c.mp4", y, 0)
	b.put("temp/two/a.mp4", x, 5)
	b.put("temp/two/b/c.mp4", y, 5)
	b.find()
	u := b.r.Units[0]
	if res := b.clean(Pick{u.ID, "path"})[0]; res.Error != "" || u.Files != 2 {
		t.Fatalf("%+v %+v", res, u)
	}
	must(t, os.MkdirAll(b.path("later"), 0700))
	must(t, os.Rename(u.Keep, b.path("later/three")))
	none := func(what string) {
		t.Helper()
		if units := b.quick("later/three", "later"); len(units) != 0 {
			t.Error(what, b.r.Units[0].Path)
		}
	}
	none("another name")
	b.put("later/three/a.srt", []byte("1"), 9)
	none("one more file")
	must(t, os.RemoveAll(b.path("later/three/b")))
	must(t, os.Remove(b.path("later/three/a.srt")))
	none("one less")
	must(t, os.WriteFile(b.path("later/three/a.mp4"), b.data(120), 0600))
	if units := b.quick("later/three"); len(units) != 1 {
		t.Error("something else by now", len(units))
	}
}

// Also by many small files, of which none could tell it from others.
func TestAFolderOfSmallFilesThatWasToStay(t *testing.T) {
	b := newBox(t)
	for i := range 6 {
		x := b.data(2 + i%2)
		b.put(fmt.Sprintf("temp/one/%d.bin", i), x, 0)
		b.put(fmt.Sprintf("temp/two/%d.bin", i), x, 5)
	}
	b.find()
	u := b.r.Units[0]
	if res := b.clean(Pick{u.ID, "path"})[0]; res.Error != "" || u.Files != 6 {
		t.Fatalf("%+v %+v", res, u)
	}
	must(t, os.MkdirAll(b.path("later"), 0700))
	must(t, os.Rename(u.Keep, b.path("later/three")))
	if units := b.quick("later/three"); len(units) != 0 {
		t.Error(b.show())
	}
	must(t, os.WriteFile(b.path("later/three/7.bin"), b.data(3), 0600))
	if units := b.quick("later/three"); len(units) != 1 {
		t.Error("something else by now", len(units))
	}
}

// So is a file, also in a folder with others.
func TestAFileThatWasToStay(t *testing.T) {
	b := newBox(t)
	x := b.data(11)
	b.put("ref/a.mp4", x, 0)
	b.put("a.mp4", x, 5)
	b.find()
	u := b.r.Units[0]
	if res := b.clean(Pick{u.ID, "path"})[0]; res.Error != "" || u.Kind != "file" {
		t.Fatalf("%+v %+v", res, u)
	}
	b.put("later/n.txt", []byte("more"), 9)
	must(t, os.Rename(u.Keep, b.path("later/b.mp4")))
	if units := b.quick("later/b.mp4", "later"); len(units) != 0 {
		t.Error(b.show())
	}
}

// What somebody wants to keep is no copy too many.
func TestACopyThatWasToStay(t *testing.T) {
	b := newBox(t)
	x := b.data(11)
	b.put("one/a.mp4", x, 0)
	b.put("two/a.mp4", x, 5)
	b.settle()
	look := func(stays ...string) *Unit {
		t.Helper()
		seen := judge{b: b, stays: stays}
		r, err := Quick(t.Context(), b.root, b.o, b.o.known, seen)
		must(t, err)
		r.again = again(seen)
		b.r = r
		if len(r.Units) == 0 {
			return nil
		}
		return r.Units[0]
	}
	u := look()
	if u == nil {
		t.Fatal(b.show())
	}
	goes := b.rel(u.Path)
	if look(goes) != nil {
		t.Error("listed all the same")
	}
	if u = look(b.rel(u.Keep)); u == nil {
		t.Error("the one that stays anyway")
	}
	// It may also be said after the look.
	u = look()
	u.Alt = true
	for side, path := range map[string]string{"path": goes, "keep": b.rel(u.Keep)} {
		b.r.again = again(judge{b: b, stays: []string{path}})
		b.refused("要留下", Pick{u.ID, side})
	}
	// Or nobody can tell whether it was.
	b.r.again = func(context.Context) (Seen, error) { return nil, deafTo("a session") }
	b.refused("没能重新判断", Pick{u.ID, "path"})
	must(t, os.Remove(b.o.Paths.HistoryFile())) // each run has a name of its own
	b.r.again = func(context.Context) (Seen, error) { return unheard{judge{b: b}}, nil }
	b.refused("没能重新判断", Pick{u.ID, "path"})
	b.r.again = again(judge{b: b})
	if res := b.clean(Pick{u.ID, "path"})[0]; res.Error != "" {
		t.Errorf("%+v", res)
	}
}

// Nothing goes when it cannot be noted what is to stay.
func TestPromiseCannotBeKept(t *testing.T) {
	b := newBox(t)
	x := b.data(11)
	b.put("one/a.mp4", x, 0)
	b.put("two/a.mp4", x, 5)
	b.find()
	must(t, os.MkdirAll(promiseFile(b.o.Paths), 0700)) // something else has the name
	if _, err := b.r.Clean(t.Context(), "run", b.o, []Pick{{b.r.Units[0].ID, "path"}}, func(*Unit, string, *safety.Result) {}); err == nil {
		t.Error("no error")
	}
	if !exists(b.path("one/a.mp4")) || !exists(b.path("two/a.mp4")) {
		t.Error("it went")
	}
}

// deafJudge looks, and cannot tell all.
type deafJudge struct{ judge }

func (j deafJudge) Find(ctx context.Context, root string, skip func(string) bool) ([]leftover.Leaf, error) {
	list, _ := j.judge.Find(ctx, root, skip)
	return list, os.ErrPermission
}

// unheard did not hear all that was said.
type unheard struct{ judge }

func (unheard) Deaf(string) error { return deafTo("a session") }

// A leftover stays when nobody can judge it again.
func TestLeftoverThatNobodyJudges(t *testing.T) {
	b := newBox(t)
	b.put("temp/more.bin", b.data(12), 5)
	b.quick("temp/more.bin")
	pick := Pick{b.r.Units[0].ID, "path"}
	refused := func(because string) {
		t.Helper()
		b.refused(because, pick)
		must(t, os.Remove(b.o.Paths.HistoryFile())) // each run has a name of its own
	}
	b.r.again = nil
	refused("没能重新判断")
	b.r.again = func(context.Context) (Seen, error) { return deafJudge{judge{b: b}}, nil }
	refused("没能重新判断")
	b.r.again = func(context.Context) (Seen, error) {
		return unheard{judge{b: b, leaves: []string{"temp/more.bin"}}}, nil
	}
	refused("没能重新判断")
	b.r.again = again(judge{b: b})
	refused("可能还有用")
	// What it can tell of goes, whatever the rest is.
	b.r.again = func(context.Context) (Seen, error) {
		return deafJudge{judge{b: b, leaves: []string{"temp/more.bin"}}}, nil
	}
	if res := b.clean(pick)[0]; res.Error != "" {
		t.Errorf("%+v", res)
	}
}

// Leftovers go while the judgement is fresh. Copies are read first.
func TestLeftoversGoFirst(t *testing.T) {
	b := newBox(t)
	x := b.data(11)
	b.put("one/a.mp4", x, 0)
	b.put("two/a.mp4", x, 5)
	b.put("temp/more.bin", b.data(12), 5)
	b.quick("temp/more.bin")
	var picks []Pick
	for _, u := range b.r.Units {
		picks = append(picks, Pick{u.ID, "path"})
	}
	for range 2 {
		var order []string
		_, err := b.r.Clean(t.Context(), "run", b.o, picks, func(u *Unit, _ string, done *safety.Result) {
			if done != nil {
				order = append(order, u.Why)
			}
		})
		must(t, err)
		if len(order) != 2 || order[0] != Left {
			t.Fatal(order)
		}
		slices.Reverse(picks)
	}
}
