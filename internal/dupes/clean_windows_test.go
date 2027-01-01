package dupes

import (
	"context"
	"crypto/sha256"
	"errors"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/history"
	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/trash"
)

// form is a unit of one kind. Both sides have a file to work on.
type form struct {
	name           string
	build          func(b *box)
	path, keep     string
	inPath, inKeep string
	alt            bool
}

var forms = []form{
	{"folder and folder", func(b *box) {
		x, y := b.data(11), b.data(3)
		for _, dir := range []string{"p", "q"} {
			b.put(dir+"/in/x.mp4", x, 0)
			b.put(dir+"/y.mp4", y, 0)
			b.put(dir+"/empty.txt", nil, 0)
		}
	}, "p", "q", "p/in/x.mp4", "q/in/x.mp4", true},
	{"folder and archive", func(b *box) {
		// The archive is smaller, or it would be the one to go.
		inTools(b, packed, part{"t/a.bin", append(b.data(11), make([]byte, 5*kb)...)}, part{"t/b.bin", b.data(3)})
	}, "tools", "dl/t.zip", "tools/t/a.bin", "dl/t.zip", true},
	{"file and file", func(b *box) {
		v := b.data(11)
		b.put("one.mp4", v, 0)
		b.put("two.mp4", v, 0)
	}, "one.mp4", "two.mp4", "one.mp4", "two.mp4", true},
	{"archive and folder", func(b *box) {
		inTools(b, stored, part{"t/a.bin", b.data(11)}, part{"t/b.bin", b.data(3)})
		b.put("tools/t/my-notes.txt", []byte("mine"), 5)
	}, "dl/t.zip", "tools/t", "dl/t.zip", "tools/t/a.bin", false},
}

// sides runs a test for each form and each side of it that may go. In there the
// side that goes is always path.
func sides(t *testing.T, name string, do func(b *box, p Pick, f form)) {
	t.Helper()
	sidesOf(t, name, func(form) bool { return true }, do)
}

func sidesOf(t *testing.T, name string, only func(form) bool, do func(b *box, p Pick, f form)) {
	for _, f := range forms {
		for _, side := range []string{"path", "keep"} {
			if side == "keep" {
				if !f.alt {
					continue
				}
				f.path, f.keep, f.inPath, f.inKeep = f.keep, f.path, f.inKeep, f.inPath
			}
			if !only(f) {
				continue
			}
			t.Run(strings.Join([]string{f.name, side, name}, "/"), func(t *testing.T) {
				b := newBox(t)
				f.build(b)
				b.find()
				if len(b.r.Units) != 1 || b.r.Units[0].Alt != f.alt {
					t.Fatal(b.show())
				}
				do(b, Pick{b.r.Units[0].ID, side}, f)
			})
		}
	}
}

// tree is every file below the root and what is in it.
func (b *box) tree() map[string][32]byte {
	b.t.Helper()
	all := map[string][32]byte{}
	must(b.t, filepath.WalkDir(b.root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		c, err := os.ReadFile(p)
		all[p] = sha256.Sum256(c)
		return err
	}))
	return all
}

// refused cleans, and nothing may go. because is a part of the message.
func (b *box) refused(because string, picks ...Pick) {
	b.t.Helper()
	before := b.tree()
	for _, res := range b.clean(picks...) {
		if res.Error == "" || !strings.Contains(res.Error, because) || res.Bytes != 0 {
			b.t.Errorf("not refused because of %q: %+v", because, res)
		}
	}
	if after := b.tree(); !maps.Equal(before, after) {
		b.t.Errorf("had %d files, has %d", len(before), len(after))
	}
}

func TestCleanEachSide(t *testing.T) {
	sides(t, "goes", func(b *box, p Pick, f form) {
		before := contents(b.t, b.root)
		res := b.clean(p)[0]
		if res.Error != "" || res.Warning != "" || res.Bytes < 11*kb || res.Mode != scan.Trash || res.TrashPath != "recycle-bin" {
			b.t.Errorf("%+v", res)
		}
		gone(b.t, b.path(f.path))
		if !exists(b.path(f.keep)) || !exists(b.path(f.inKeep)) {
			b.t.Error("the other side is gone as well")
		}
		covers(b.t, before, contents(b.t, b.root))
		if e := b.events()[1]; e.Path != b.path(f.path) {
			b.t.Error("history names ", e.Path)
		}
		// What is gone cannot go again.
		b.refused("", p)
	})
}

// rewrite changes what a file has, but not its size and times.
func rewrite(t *testing.T, path string) {
	t.Helper()
	i, err := os.Stat(path)
	must(t, err)
	c, err := os.ReadFile(path)
	must(t, err)
	c[len(c)/2] ^= 1
	must(t, os.WriteFile(path, c, 0600))
	stamp(t, path, time.Time{}, i.ModTime())
}

// change is what someone does to one side after the listing.
type change struct {
	name    string
	do      func(b *box, side, file string)
	because string // for refusing it on the side that goes
}

// Whatever happens on either side after the listing, both of them stay.
func TestChangedSinceTheListing(t *testing.T) {
	changed := errChanged.Error()
	either := []change{
		{"changed", func(b *box, _, file string) { rewrite(b.t, b.path(file)) }, changed},
		{"longer", func(b *box, _, file string) {
			c, err := os.ReadFile(b.path(file))
			must(b.t, err)
			b.put(file, append(c, 0), 0)
		}, changed},
		{"replaced", func(b *box, _, file string) {
			i, err := os.Stat(b.path(file))
			must(b.t, err)
			must(b.t, os.Remove(b.path(file)))
			b.put(file, noise("another", int(i.Size())), 0)
		}, changed},
		{"removed", func(b *box, _, file string) { must(b.t, os.Remove(b.path(file))) }, ""},
		{"linked from elsewhere", func(b *box, _, file string) {
			must(b.t, os.Link(b.path(file), b.path("link")))
		}, changed},
	}
	stream := change{"with a stream", func(b *box, _, file string) {
		must(b.t, os.WriteFile(b.path(file)+":notes", []byte("mine"), 0600))
	}, changed}
	folder := []change{
		{"with a file added", func(b *box, side, _ string) { b.put(side+"/new.txt", []byte("mine"), 9) }, changed},
		{"with an empty file added", func(b *box, side, _ string) { b.put(side+"/new.txt", nil, 9) }, changed},
		{"with a folder added", func(b *box, side, _ string) { must(b.t, os.MkdirAll(b.path(side+"/new"), 0700)) }, changed},
	}
	moved := change{"moved and linked to", func(b *box, side, _ string) {
		must(b.t, os.Rename(b.path(side), b.path("elsewhere")))
		b.junction(side, b.path("elsewhere"))
	}, ""}
	isFolder := func(side string) bool { return filepath.Ext(side) == "" }

	for _, c := range slices.Concat(either, folder, []change{stream, moved}) {
		only := func(f form) bool {
			return isFolder(f.path) || c.name == stream.name || slices.ContainsFunc(either, func(e change) bool { return e.name == c.name })
		}
		sidesOf(t, "what goes is "+c.name, only, func(b *box, p Pick, f form) {
			c.do(b, f.path, f.inPath)
			b.refused(c.because, p)
		})
	}
	for _, c := range append(either, moved) {
		only := func(f form) bool { return isFolder(f.keep) || c.name != moved.name }
		sidesOf(t, "what stays is "+c.name, only, func(b *box, p Pick, f form) {
			c.do(b, f.keep, f.inKeep)
			because := errStays.Error()
			if c.name == "changed" || c.name == "replaced" {
				// The two differ, and either could be the one that is new.
				because = ""
			}
			b.refused(because, p)
		})
	}
	// This takes nothing away from what stays.
	sides(t, "what stays has more", func(b *box, p Pick, f form) {
		stream.do(b, f.keep, f.inKeep)
		if isFolder(f.keep) {
			for i, c := range folder {
				c.do(b, f.keep+"/more"+string(rune('0'+i)), f.inKeep)
			}
		}
		before := contents(b.t, b.root)
		if res := b.clean(p)[0]; res.Error != "" {
			b.t.Error(res.Error)
		}
		gone(b.t, b.path(f.path))
		covers(b.t, before, contents(b.t, b.root))
	})

	// Then what is read as the other copy would be the one that goes.
	for _, side := range []string{"p", "q"} {
		t.Run(side+" replaced by a junction to the other", func(t *testing.T) {
			b := newBox(t)
			forms[0].build(b)
			b.find()
			must(t, os.RemoveAll(b.path(side)))
			b.junction(side, b.path(map[string]string{"p": "q", "q": "p"}[side]))
			b.refused("", Pick{b.r.Units[0].ID, "path"})
			b.refused("", Pick{b.r.Units[0].ID, "keep"})
		})
	}
	t.Run("another case of the name", func(t *testing.T) {
		b := newBox(t)
		forms[0].build(b)
		b.find()
		must(t, os.Rename(b.path("p/y.mp4"), b.path("p/Y.mp4")))
		b.refused(errChanged.Error(), Pick{b.r.Units[0].ID, "path"})
	})
}

// during does something at one of the times a copy is read again.
type during struct {
	context.Context
	n  int
	do func()
}

func (d *during) Err() error {
	if pc, _, _, ok := runtime.Caller(1); ok && strings.Contains(runtime.FuncForPC(pc).Name(), "stoppable") {
		if d.n--; d.n == 0 {
			d.do()
		}
	}
	return d.Context.Err()
}

func TestWrittenWhileReading(t *testing.T) {
	for name, do := range map[string]func(b *box, f form){
		"a file saved while it was reading": func(b *box, f form) {
			if i, err := os.Stat(b.path(f.path)); err == nil && i.IsDir() {
				b.put(f.path+"/new-take.mp4", b.data(1), 6)
			} else {
				must(b.t, os.WriteFile(b.path(f.path)+":notes", []byte("mine"), 0600))
			}
		},
		"a file changed while it was reading": func(b *box, f form) { rewrite(b.t, b.path(f.inPath)) },
	} {
		sides(t, name, func(b *box, p Pick, f form) {
			moments := 0
			// Each file is read in one piece, and then comes its end.
			for n := 2; ; n += 2 {
				if n > 2 {
					must(b.t, os.RemoveAll(b.root))
					must(b.t, os.Mkdir(b.root, 0700))
					b.n = 0
					for i, name := range []string{"n0.txt", "n1.txt", "n2.txt"} {
						b.put(name, []byte{byte(i), 1}, -50)
					}
					f.build(b)
					b.find()
				}
				var had map[string][32]byte
				ctx := &during{b.t.Context(), n, func() { do(b, f); had = b.tree() }}
				var res safety.Result
				_, err := b.r.Clean(ctx, "run", b.o, []Pick{p}, func(_ *Unit, _ string, done *safety.Result) {
					if done != nil {
						res = *done
					}
				})
				must(b.t, err)
				if had == nil {
					// There was no such time any more.
					if res.Error != "" {
						b.t.Error(res.Error)
					}
					break
				}
				moments++
				if res.Error == "" || !maps.Equal(had, b.tree()) {
					b.t.Fatalf("at time %d: %+v", n, res)
				}
			}
			if moments < 2 {
				b.t.Error("only read at ", moments)
			}
		})
	}
}

func TestKeptCopyIsHeld(t *testing.T) {
	sides(t, "open for writing elsewhere", func(b *box, p Pick, f form) {
		o, err := os.OpenFile(b.path(f.inKeep), os.O_RDWR, 0)
		must(b.t, err)
		defer o.Close()
		b.refused(errBusy.Error(), p)
	})
	sides(t, "nobody can change it meanwhile", func(b *box, p Pick, f form) {
		tried := false
		recycle = func(path string) (string, error) {
			tried = true
			if o, err := os.OpenFile(b.path(f.inKeep), os.O_RDWR, 0); err == nil {
				o.Close()
				b.t.Error("could be written")
			}
			if os.Remove(b.path(f.inKeep)) == nil || os.Rename(b.path(f.keep), b.path("moved")) == nil {
				b.t.Error("could be taken away")
			}
			return remove(path)
		}
		if res := b.clean(p)[0]; res.Error != "" || !tried {
			b.t.Error(res.Error)
		}
		// Later it is free again.
		must(b.t, os.Rename(b.path(f.keep), b.path("moved")))
	})
}

func TestKeptCopyBecameCleanable(t *testing.T) {
	sides(t, "itself", func(b *box, p Pick, f form) {
		b.knows(f.keep)
		b.refused(errKnown.Error(), p)
	})
	sides(t, "one file of it", func(b *box, p Pick, f form) {
		b.knows(f.inKeep)
		b.refused(errKnown.Error(), p)
	})
	t.Run("the folder it is in", func(t *testing.T) {
		b := newBox(t)
		twice(b, "app/out/v/a.mp4", "keep/a.mp4")
		b.find()
		b.knows("app/out")
		b.refused(errKnown.Error(), Pick{b.r.Units[0].ID, "path"})
	})
	t.Run("as a scan says", func(t *testing.T) {
		b := newBox(t)
		b.o.given = false
		twice(b, "app/dist/a.mp4", "keep/a.mp4")
		if units := b.find(); units["keep"] == nil {
			t.Fatal(b.show())
		}
		b.put("app/package.json", []byte("{}"), 0)
		b.refused(errKnown.Error(), Pick{b.r.Units[0].ID, "path"})
	})
}

func TestProtected(t *testing.T) {
	protect := func(names ...string) (c appdir.Config) {
		c.Preferences = appdir.Defaults()
		c.Protect.Paths = names
		return c
	}
	t.Run("the later copy", func(t *testing.T) {
		b := newBox(t)
		twice(b, "keep/a.mp4", "new/a.mp4")
		b.o.Config = protect(b.path("new"))
		b.lists()
	})
	t.Run("a file in it", func(t *testing.T) {
		b := newBox(t)
		twice(b, "keep/a.mp4", "new/a.mp4")
		b.o.Config = protect(strings.ToUpper(b.path("new/a.mp4")))
		b.lists()
	})
	t.Run("one of two: only the other may go", func(t *testing.T) {
		for _, side := range []string{"p", "q"} {
			b := newBox(t)
			forms[0].build(b)
			b.o.Config = protect(b.path(side))
			units := b.find()
			u := units[map[string]string{"p": "q", "q": "p"}[side]]
			if u == nil || len(units) != 1 || u.Alt || b.r.Check([]Pick{{u.ID, "keep"}}) == nil {
				t.Error(b.show())
			}
		}
	})
	t.Run("the project", func(t *testing.T) {
		b := newBox(t)
		forms[0].build(b)
		b.o.Config.Protect.Projects = []string{b.root}
		b.lists()
	})
	t.Run("what AJK itself keeps", func(t *testing.T) {
		b := newBox(t)
		b.o.Paths.Config, b.o.Paths.State = b.path("ajk/config"), b.path("ajk/state")
		twice(b, "keep/a.mp4", "ajk/state/a.mp4")
		twice(b, "keep/b.mp4", "ajk/config/b.mp4")
		if len(b.find()) != 0 {
			t.Error(b.show())
		}
	})
	sides(t, "since the listing", func(b *box, p Pick, f form) {
		must(b.t, b.o.Paths.SaveConfig(protect(b.path(f.path))))
		b.refused("白名单", p)
	})
	sides(t, "a file in it since the listing", func(b *box, p Pick, f form) {
		must(b.t, b.o.Paths.SaveConfig(protect(b.path(f.inPath))))
		b.refused("白名单", p)
	})
}

func (b *box) git(args ...string) {
	b.t.Helper()
	if out, err := exec.Command("git", append([]string{"-C", b.root}, args...)...).CombinedOutput(); err != nil {
		b.t.Fatalf("%v %s", err, out)
	}
}

func TestTrackedByGit(t *testing.T) {
	t.Run("the later copy", func(t *testing.T) {
		b := newBox(t)
		b.git("init", "--template=", "repo")
		twice(b, "keep/a.mp4", "repo/new/a.mp4")
		b.git("-C", "repo", "add", "new")
		b.lists()
	})
	t.Run("one of two: only the other may go", func(t *testing.T) {
		b := newBox(t)
		b.git("init", "--template=", ".")
		forms[0].build(b)
		b.git("add", "q/y.mp4")
		if u := b.find()["p"]; u == nil || u.Alt {
			t.Error(b.show())
		}
		b.cleanAll()
	})
	t.Run("in a repository above", func(t *testing.T) {
		b := newBox(t)
		b.git("init", "--template=", ".")
		twice(b, "app/keep/a.mp4", "app/new/a.mp4")
		b.git("add", "app/new/a.mp4")
		b.root = b.path("app")
		b.lists()
	})
	t.Run("git gives no answer", func(t *testing.T) {
		b := newBox(t)
		twice(b, "repo/keep/a.mp4", "repo/new/a.mp4")
		twice(b, "keep/b.mp4", "new/b.mp4")
		if b.find(); len(b.r.Units) != 2 || len(b.r.Warnings) != 0 {
			t.Error(b.show(), b.r.Warnings)
		}
		must(t, os.Mkdir(b.path("repo/.git"), 0700))
		b.lists("new")
		if w := b.r.Warnings; len(w) != 1 || !strings.Contains(w[0], b.path("repo")) {
			t.Error(w)
		}
	})
	// A folder and a file.
	few := func(f form) bool { return f.name == "folder and archive" }
	sidesOf(t, "since the listing", few, func(b *box, p Pick, f form) {
		b.git("init", "--template=", ".")
		b.git("add", f.inPath)
		b.refused("Git 跟踪文件", p)
	})
	sidesOf(t, "git gives no answer since the listing", few, func(b *box, p Pick, f form) {
		must(b.t, os.Mkdir(b.path(".git"), 0700))
		b.refused("Git 状态未知", p)
	})
}

// Two units can keep the same copy. If the user lets that one go, a copy that
// was to go for it has to stay.
func TestSharedKeptCopy(t *testing.T) {
	for name, file := range map[string]string{"files": "", "folders": "/v.mp4"} {
		for _, first := range []string{"path", "keep"} {
			t.Run(name+"/"+first+" first", func(t *testing.T) {
				b := newBox(t)
				v := b.data(11)
				names := []string{"a.mp4", "b.mp4", "c.mp4"}
				for _, n := range names {
					b.put(n+file, v, 0)
				}
				b.find()
				u := b.r.Units
				if len(u) != 2 || u[0].Keep != u[1].Keep || !u[0].Alt {
					t.Fatal(b.show())
				}
				picks := []Pick{{u[1].ID, "path"}, {u[0].ID, "keep"}}
				left := 1
				if first == "keep" {
					slices.Reverse(picks)
					left = 2
				}
				res := b.clean(picks...)
				if res[0].Error != "" || (res[1].Error == errStays.Error()) != (first == "keep") {
					t.Errorf("%+v", res)
				}
				names = slices.DeleteFunc(names, func(n string) bool { return !exists(b.path(n)) })
				if len(names) != left || !exists(u[0].Path) {
					t.Error("left ", names)
				}
			})
		}
	}
}

func TestPicksNotOnTheList(t *testing.T) {
	b := newBox(t)
	forms[0].build(b)
	twice(b, "keep/a.mp4", "new/a.mp4")
	units := b.find()
	both, sure := units["p"], units["new"]
	if len(units) != 2 || !both.Alt || sure.Alt {
		t.Fatal(b.show())
	}
	before := b.tree()
	for name, picks := range map[string][]Pick{
		"unknown":              {{both.ID, "path"}, {"0123456789abcdef", "path"}},
		"empty":                {{}},
		"no side":              {{both.ID, ""}},
		"another side":         {{both.ID, "both"}},
		"the copy that stays":  {{both.ID, "path"}, {sure.ID, "keep"}},
		"twice":                {{both.ID, "path"}, {both.ID, "path"}},
		"both sides of a unit": {{both.ID, "path"}, {both.ID, "keep"}},
	} {
		if b.r.Check(picks) == nil {
			t.Error("accepted: ", name)
		}
		sum, err := b.r.Clean(t.Context(), "run", b.o, picks, func(u *Unit, _ string, _ *safety.Result) { t.Error(name, u.Path) })
		if err == nil || sum.Complete || sum.Success != 0 {
			t.Errorf("%s: %+v", name, sum)
		}
	}
	if !maps.Equal(before, b.tree()) || exists(b.o.Paths.HistoryFile()) {
		t.Error("something was done")
	}
	if err := b.r.Check([]Pick{{both.ID, "keep"}, {sure.ID, "path"}}); err != nil {
		t.Error(err)
	}
}

func TestHistory(t *testing.T) {
	b := newBox(t)
	forms[0].build(b)
	twice(b, "keep/a.mp4", "new/a.mp4")
	units := b.find()
	b.put("new/mine.txt", []byte("mine"), 9)
	var steps []string
	picks := []Pick{{units["new"].ID, "path"}, {units["p"].ID, "keep"}}
	sum, err := b.r.Clean(t.Context(), "run-7", b.o, picks, func(u *Unit, side string, done *safety.Result) {
		s := b.rel(u.Path) + " " + side
		if done != nil {
			s += " done"
		}
		steps = append(steps, s)
	})
	must(t, err)
	if !slices.Equal(steps, []string{"new path", "new path done", "p keep", "p keep done"}) {
		t.Error(steps)
	}
	bytes := units["p"].AltBytes
	if !sum.Complete || sum.Success != 1 || sum.Failed != 1 || sum.Bytes != bytes || sum.RunID != "run-7" {
		t.Errorf("%+v", sum)
	}
	var types []string
	for _, e := range b.events() {
		types = append(types, e.Type)
		// The usage of a project never counted its copies.
		if e.RunID != "run-7" || e.ProjectRoot != "" {
			t.Errorf("%+v", e)
		}
	}
	if !slices.Equal(types, []string{"run-start", "item", "item", "run-end"}) {
		t.Fatal(types)
	}
	items, err := history.Detail(b.o.Paths.HistoryFile(), "run-7")
	must(t, err)
	for n, want := range []struct {
		id, path string
		res      safety.Result
	}{
		{units["new"].ID, b.path("new"), safety.Result{Mode: scan.Trash, Error: errChanged.Error()}},
		{units["p"].ID, b.path("q"), safety.Result{Mode: scan.Trash, Bytes: bytes, TrashPath: "recycle-bin"}},
	} {
		if i := items[n]; i.Kind != Kind || i.ID != want.id || i.Path != want.path || *i.Result != want.res {
			t.Errorf("%+v %+v", i, i.Result)
		}
	}
	runs, err := history.Read(b.o.Paths.HistoryFile())
	must(t, err)
	if len(runs) != 1 || !runs[0].Complete || runs[0].Bytes != bytes || runs[0].Trigger != "manual" {
		t.Errorf("%+v", runs)
	}
}

func TestRecycleBin(t *testing.T) {
	one := func(t *testing.T, bin func(string) (string, error)) (*box, safety.Result) {
		t.Helper()
		b := newBox(t)
		twice(b, "keep/a.mp4", "new/a.mp4")
		b.find()
		recycle = bin
		return b, b.clean(Pick{b.r.Units[0].ID, "path"})[0]
	}
	t.Run("deleted for good instead", func(t *testing.T) {
		b, res := one(t, func(p string) (string, error) { must(t, os.RemoveAll(p)); return "", trash.ErrDestroyed })
		want := safety.Result{Bytes: 11 * kb, Mode: scan.Permanent, Error: trash.ErrDestroyed.Error()}
		if res != want || !Destroyed(res) || *b.events()[1].Result != want {
			t.Errorf("%+v", res)
		}
		gone(t, b.path("new"))
		// Nobody can take it back, so it does not pass for a success anywhere.
		runs, err := history.Read(b.o.Paths.HistoryFile())
		must(t, err)
		if len(runs) != 1 || runs[0].Success != 0 || runs[0].Failed != 1 || runs[0].Bytes != 0 {
			t.Errorf("%+v", runs)
		}
	})
	// Nobody knows where it went. That is no success, and it is not there either.
	for name, why := range map[string]error{"gone, and nobody can tell where": trash.ErrUnsure, "gone, though it was refused": errors.New("SHFileOperationW code=5 aborted=0")} {
		t.Run(name, func(t *testing.T) {
			b, res := one(t, func(p string) (string, error) { must(t, os.RemoveAll(p)); return "", why })
			want := safety.Result{Bytes: 11 * kb, Mode: unknown, Error: trash.ErrUnsure.Error()}
			if res != want || !Unsure(res) || !Destroyed(res) || *b.events()[1].Result != want {
				t.Errorf("%+v", res)
			}
			gone(t, b.path("new"))
			runs, err := history.Read(b.o.Paths.HistoryFile())
			must(t, err)
			if len(runs) != 1 || runs[0].Success != 0 || runs[0].Failed != 1 || runs[0].Bytes != 0 {
				t.Errorf("%+v", runs)
			}
		})
	}
	t.Run("refuses, and a new folder of that name comes at once", func(t *testing.T) {
		_, res := one(t, func(p string) (string, error) {
			must(t, os.RemoveAll(p))
			must(t, os.Mkdir(p, 0700))
			return "", errors.New("full")
		})
		if !Unsure(res) || res.Bytes != 11*kb {
			t.Errorf("%+v", res)
		}
	})
	t.Run("refuses", func(t *testing.T) {
		b, res := one(t, func(string) (string, error) { return "", errors.New("full") })
		if !strings.Contains(res.Error, "full") || Destroyed(res) || Unsure(res) || res.Bytes != 0 || res.TrashPath != "" || !exists(b.path("new/a.mp4")) {
			t.Errorf("%+v", res)
		}
	})
	t.Run("does nothing", func(t *testing.T) {
		b, res := one(t, func(string) (string, error) { return "recycle-bin", nil })
		if res.Error == "" || res.Bytes != 0 || res.TrashPath != "" || !exists(b.path("new/a.mp4")) {
			t.Errorf("%+v", res)
		}
	})
	t.Run("a new folder of that name comes at once", func(t *testing.T) {
		b, res := one(t, func(p string) (string, error) {
			must(t, os.RemoveAll(p))
			must(t, os.Mkdir(p, 0700))
			return "recycle-bin", os.WriteFile(filepath.Join(p, "next.mp4"), nil, 0600)
		})
		if res.Error != "" || res.Bytes != 11*kb || res.TrashPath == "" || !exists(b.path("new/next.mp4")) {
			t.Errorf("%+v", res)
		}
	})
	t.Run("leaves something behind", func(t *testing.T) {
		_, res := one(t, func(p string) (string, error) { return "recycle-bin", os.Remove(filepath.Join(p, "a.mp4")) })
		if res.Error == "" || res.Bytes != 0 || res.TrashPath != "" {
			t.Errorf("%+v", res)
		}
	})
}

// Nobody could tell where it went, but there it is again.
func TestUnsureCameBack(t *testing.T) { cameBack(t, "", trash.ErrUnsure) }

// What is gone is told, even when it cannot be noted.
func TestHistoryFails(t *testing.T) {
	b := newBox(t)
	twice(b, "keep/a.mp4", "new/a.mp4")
	twice(b, "keep2/b.mp4", "new2/b.mp4")
	units := b.find()
	recycle = func(path string) (string, error) {
		// From here on another program holds the history.
		o, err := os.OpenFile(b.o.Paths.HistoryFile(), os.O_RDWR, 0)
		must(t, err)
		t.Cleanup(func() { o.Close() })
		must(t, windows.LockFileEx(windows.Handle(o.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1<<30, 0, &windows.Overlapped{}))
		return remove(path)
	}
	var told []safety.Result
	sum, err := b.r.Clean(t.Context(), "run", b.o, []Pick{{units["new"].ID, "path"}, {units["new2"].ID, "path"}}, func(_ *Unit, _ string, done *safety.Result) {
		if done != nil {
			told = append(told, *done)
		}
	})
	if !errors.Is(err, windows.ERROR_LOCK_VIOLATION) || sum.Complete || sum.Success != 1 {
		t.Errorf("%+v %v", sum, err)
	}
	if len(told) != 1 || told[0].Error != "" || told[0].Bytes != 11*kb {
		t.Errorf("%+v", told)
	}
	gone(t, b.path("new"))
	if !exists(b.path("new2/b.mp4")) {
		t.Error("went on without a history")
	}
}

func TestStopped(t *testing.T) {
	two := func(t *testing.T) (*box, []Pick) {
		b := newBox(t)
		twice(b, "keep/a.mp4", "new/a.mp4")
		twice(b, "keep2/b.mp4", "new2/b.mp4")
		units := b.find()
		return b, []Pick{{units["new"].ID, "path"}, {units["new2"].ID, "path"}}
	}
	stopped := func(t *testing.T, b *box, sum history.Summary, err error, first bool) {
		t.Helper()
		if err == nil || sum.Complete || exists(b.path("new")) != first || !exists(b.path("new2/b.mp4")) {
			t.Errorf("%+v %v", sum, err)
		}
		if e := b.events(); e[len(e)-1].Type == "run-end" {
			t.Error("history says that it came to an end")
		}
	}
	t.Run("by the user", func(t *testing.T) {
		b, picks := two(t)
		ctx, cancel := context.WithCancel(t.Context())
		sum, err := b.r.Clean(ctx, "run", b.o, picks, func(_ *Unit, _ string, done *safety.Result) {
			if done != nil {
				cancel()
			}
		})
		stopped(t, b, sum, err, false)
		if !errors.Is(err, context.Canceled) {
			t.Error(err)
		}
	})
	t.Run("while reading", func(t *testing.T) {
		b, picks := two(t)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		sum, err := b.r.Clean(&during{ctx, 1, cancel}, "run", b.o, picks, func(*Unit, string, *safety.Result) {})
		stopped(t, b, sum, err, true)
	})
	t.Run("since the whitelist cannot be read", func(t *testing.T) {
		b, picks := two(t)
		must(t, os.MkdirAll(b.o.Paths.Config, 0700))
		must(t, os.WriteFile(b.o.Paths.ConfigFile(), []byte("{"), 0600))
		sum, err := b.r.Clean(t.Context(), "run", b.o, picks, func(*Unit, string, *safety.Result) {})
		stopped(t, b, sum, err, true)
	})
	t.Run("the search", func(t *testing.T) {
		b, _ := two(t)
		// two has already scanned the files. Force a cold pass so the
		// cancellation below still happens inside a real content read.
		b.o.Paths.Cache = t.TempDir()
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		if r, err := Find(&during{ctx, 2, cancel}, b.root, b.o); r != nil || !errors.Is(err, context.Canceled) {
			t.Error(r, err)
		}
	})
}
