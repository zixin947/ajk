package dupes

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"golang.org/x/sys/windows"

	"github.com/zixin947/ajk/internal/scan"
)

// trap is a folder where one thing or another looks like a copy to spare. The
// times are in steps of 1000 seconds. Whatever is listed is then let go, and
// all content has to be left.
type trap struct {
	name  string
	build func(b *box)
	want  []string
	check func(t *testing.T, units map[string]*Unit) // may be nil
}

func run(t *testing.T, traps []trap) {
	for _, c := range traps {
		t.Run(c.name, func(t *testing.T) {
			b := newBox(t)
			c.build(b)
			units := b.lists(c.want...)
			if c.check != nil {
				c.check(t, units)
			}
		})
	}
}

// why checks the only unit there is.
func why(want string, choice bool) func(*testing.T, map[string]*Unit) {
	return func(t *testing.T, units map[string]*Unit) {
		t.Helper()
		for _, u := range units {
			if u.Why != want || u.Choice != choice {
				t.Errorf("%s: %s, choice %v", u.Path, u.Why, u.Choice)
			}
		}
	}
}

func TestWhichCopyGoes(t *testing.T) {
	run(t, []trap{
		{"README names only the working copy: the original stays", func(b *box) {
			game := b.data(11)
			b.put("Original/game/g.dat", game, 0)
			b.put("work/old-copy/g.dat", game, 5)
			b.put("work/README.txt", []byte("see old-copy"), 6)
			b.put("work/own.bin", b.data(12), 6)
		}, []string{"work/old-copy"}, func(t *testing.T, units map[string]*Unit) {
			why(Earlier, false)(t, units)
			if u := units["work/old-copy"]; !slices.Equal(u.Mentions, []string{`work\README.txt:1`}) {
				t.Error(u.Mentions)
			}
		}},
		{"older folder stays, linked newer file warns", func(b *box) {
			v := b.data(11)
			b.put("ref/v.mp4", v, 0)
			b.put("v.mp4", v, 5)
			b.put("notes/how.md", []byte("[v](../v.mp4)"), 6)
		}, []string{"v.mp4"}, func(t *testing.T, units map[string]*Unit) {
			if u := units["v.mp4"]; !slices.Equal(u.Mentions, []string{`notes\how.md:1`}) || u.Mentioned != 1 {
				t.Error(u.Mentions)
			}
		}},
		{"newer folder of loose files goes", func(b *box) {
			v := b.data(11)
			b.put("ref/v.mp4", v, 5)
			b.put("v.mp4", v, 0)
		}, []string{"ref"}, why(Earlier, false)},
		{"three copies: the first stays", func(b *box) {
			v := b.data(11)
			for i := range 3 {
				b.put(fmt.Sprintf("c%d/t.mp4", i), v, i)
			}
		}, []string{"c1", "c2"}, why(Earlier, false)},
		{"three copies: the oldest stays, whatever its name", func(b *box) {
			v := b.data(11)
			b.put("z/t.mp4", v, 0)
			b.put("m/t.mp4", v, 5)
			b.put("a/t.mp4", v, 9)
		}, []string{"a", "m"}, func(t *testing.T, units map[string]*Unit) {
			why(Earlier, false)(t, units)
			for _, u := range units {
				if filepath.Base(u.Keep) != "z" {
					t.Error("keeps ", u.Keep)
				}
			}
		}},
		{"same moment: says choose yourself", func(b *box) {
			v := b.data(11)
			b.put("p/a.mp4", v, 0)
			b.put("q/a.mp4", v, 0)
		}, []string{"p"}, func(t *testing.T, units map[string]*Unit) {
			why(Unclear, true)(t, units)
			if u := units["p"]; !u.Alt || u.AltBytes != u.Bytes {
				t.Errorf("%+v", u)
			}
		}},
		{"another name: choose", func(b *box) {
			v := b.data(11)
			b.put("cut.mp4", v, 0)
			b.put("final.mp4", v, 5)
		}, []string{"final.mp4"}, why(Renamed, true)},
		{"an empty marker holds no content", func(b *box) {
			v := b.data(11)
			b.put("out/big.mp4", v, 0)
			b.put("out/empty.lock", nil, 0)
			b.put("old/big.mp4", v, -5)
		}, []string{"out"}, nil},
		{"a moved project: says choose yourself", func(b *box) { moved(b, true) }, []string{"original"}, why(Unclear, true)},
		{"a moved project with three notes edited since", func(b *box) { moved(b, false) }, []string{"original"}, why(Unclear, true)},
		{"a backup that kept the times of its files", func(b *box) {
			v := b.data(11)
			b.put("Original/a.mp4", v, 0)
			b.put("backup/Original/a.mp4", v, 0)
			b.dirs["backup"], b.dirs["backup/Original"] = 9, 9
		}, []string{"backup"}, why(Unclear, true)},
		{"originals moved to a new folder: choose", func(b *box) {
			v := b.data(11)
			b.put("Tidy/a.mp4", v, 0)
			b.put("dump/a.mp4", v, 5)
			b.dirs["Tidy"] = 9
		}, []string{"Tidy"}, why(Unclear, true)},
		{"the first one is in temp: choose", func(b *box) {
			twice(b, "temp/render.mp4", "final/render.mp4")
		}, []string{"final"}, why(Aside, true)},
		{"the first one is in another such folder", func(b *box) {
			twice(b, "临时/a/render.mp4", "final/render.mp4")
		}, []string{"final"}, why(Aside, true)},
		{"or in one where things are built", func(b *box) {
			twice(b, "build/render.mp4", "final/render.mp4")
		}, []string{"final"}, why(Aside, true)},
		{"an ordinary copy passes the second reading", func(b *box) {
			v := b.data(11)
			p := b.put("keep/a.mp4", v, 0)
			b.put("new/a.mp4", v, 5)
			must(b.t, os.WriteFile(p+":Zone.Identifier", []byte("[ZoneTransfer]"), 0600))
		}, []string{"new"}, why(Earlier, false)},
		{"a downloaded copy may go as well", func(b *box) {
			v := b.data(11)
			b.put("keep/a.mp4", v, 0)
			must(b.t, os.WriteFile(b.put("new/a.mp4", v, 5)+":Zone.Identifier", []byte("[ZoneTransfer]"), 0600))
		}, []string{"new"}, nil},
	})
}

// twice puts one content in two places, the first of them earlier.
func twice(b *box, first, second string) {
	v := b.data(11)
	b.put(first, v, 0)
	b.put(second, v, 5)
}

// moved is a project whose files all arrived in the order they were copied in.
func moved(b *box, notes bool) {
	v := b.data(11)
	for i, name := range []string{"1-copy/t.mp4", "original/t.mp4", "n0.txt", "n1.txt", "n2.txt"} {
		c, written := v, b.start.Add(-9e6*time.Second)
		if i > 1 {
			c = fmt.Appendf(nil, "n%d", i)
			if !notes {
				written = time.Time{}
			}
		}
		stamp(b.t, b.put(name, c, i), time.Time{}, written)
	}
}

// The content is there twice, but nothing is offered, or less than it seems.
func TestNothingToSpare(t *testing.T) {
	run(t, []trap{
		// Models name their textures by content, people by what they are for.
		{"a texture that is there under two names", func(b *box) {
			skirt, trousers := b.data(11), b.data(12)
			b.put("view/_textures/f0f63fa57bbb.png", skirt, 0)
			b.put("view/_textures/883d6986e35c.png", trousers, 0)
			b.put("view/Content/Suit/T_skirt_ORM.png", skirt, 5)
			b.put("view/Content/Bunny/trousers_DIF3.png", trousers, 5)
			b.put("view/Content/Bunny/own.txt", b.data(30), 5)
		}, nil, nil},
		{"two maps of one material that look the same", func(b *box) {
			flat := b.data(11)
			b.put("mat/skirt_Normal.png", flat, 0)
			b.put("mat/skirt_bentNormal.png", flat, 5)
		}, nil, nil},
		{"one model or one set of weights in two projects", func(b *box) {
			for name, size := range map[string]int{"body.glb": 11, "body.fbx": 12, "scene.blend": 13, "model.safetensors": 14} {
				v := b.data(size)
				b.put("a/"+name, v, 0)
				b.put("b/in/"+name, v, 5)
				b.put("b/in/own.txt", b.data(60), 5)
			}
		}, nil, nil},
		{"one library out of a program", func(b *box) {
			lib := b.data(11)
			b.put("toolA/bin/lib.dll", lib, 0)
			b.put("toolA/a.exe", b.data(6), 0)
			b.put("toolB/bin2/lib.dll", lib, 5)
			b.put("toolB/b.exe", b.data(6), 5)
			b.put("toolB/bin2/x.dll", b.data(1), 5)
		}, nil, nil},
		{"a program folder is left alone", func(b *box) {
			run, lib := b.data(11), b.data(2)
			for name, at := range map[string]int{"a": 0, "b": 5} {
				b.put(name+"/t/run.exe", run, at)
				b.put(name+"/t/lib.dll", lib, at)
			}
		}, nil, nil},
		{"one program twice: its data is not taken", func(b *box) {
			run, data := b.data(8), b.data(11)
			for name, at := range map[string]int{"toolA": 0, "toolB": 5} {
				b.put(name+"/run.exe", run, at)
				b.put(name+"/data/d.mp4", data, at)
			}
		}, nil, nil},
		{"a program that is mostly its own", func(b *box) {
			data := b.data(11)
			b.put("v1/bin/x.exe", b.data(1), 0)
			b.put("v1/game.exe", b.data(1), 0)
			b.put("v1/data/d.mp4", data, 0)
			b.put("v2/game.exe", b.data(20), 5)
			b.put("v2/data/d.mp4", data, 5)
		}, nil, nil},
		{"programs in a bin folder", func(b *box) {
			tool := b.data(11)
			for name, at := range map[string]int{"A": 0, "B": 5} {
				b.put("tool"+name+"/bin/ffmpeg.exe", tool, at)
				b.put("tool"+name+"/run-"+name+".py", b.data(20), at)
			}
		}, nil, nil},
		{"two versions sharing their data", func(b *box) {
			data := b.data(11)
			b.put("v1/data/d.mp4", data, 0)
			b.put("v1/game.txt", b.data(1), 0)
			b.put("v2/data/d.mp4", data, 5)
			b.put("v2/game.txt", b.data(1), 5)
		}, nil, nil},
		{"the same part of two builds", func(b *box) {
			v := b.data(11)
			for name, at := range map[string]int{"b1": 0, "b2": 5} {
				b.put(name+"/Game_Data/StreamingAssets/s.mp4", v, at)
				b.put(name+"/Game.exe", b.data(1), at)
			}
		}, nil, nil},
		{"photos named and sorted: never listed for sure", func(b *box) {
			for i, name := range []string{"Wedding/cake.jpg", "Wedding/dance.jpg", "Trip/sea.jpg"} {
				p := b.data(11)
				b.put(fmt.Sprintf("DCIM/IMG_000%d.jpg", i), p, 0)
				b.put("Sorted/"+name, p, 5)
			}
		}, nil, nil},
		{"swapped saves", func(b *box) {
			x, y := b.data(11), b.data(11)
			b.put("slot1/s.pak", x, 0)
			b.put("slot2/s.pak", y, 0)
			b.put("old/slot1/s.pak", y, 5)
			b.put("old/slot2/s.pak", x, 5)
		}, nil, nil},
		{"equal frames of a sequence", func(b *box) {
			frame := b.data(11)
			for i := range 6 {
				f := frame
				if i != 2 && i != 3 {
					f = b.data(1)
				}
				b.put(fmt.Sprintf("render/shot_%04d.tif", i), f, i)
			}
		}, nil, nil},
		{"equal clips of a sequence", func(b *box) {
			clip := b.data(11)
			for i := range 6 {
				c := clip
				if i != 2 && i != 3 {
					c = b.data(40)
				}
				b.put(fmt.Sprintf("render/shot_%04d.mp4", i), c, i)
			}
		}, nil, nil},
		{"nothing but bytecode", func(b *box) {
			b.put("m.py", []byte("x"), 0)
			b.put("__pycache__/m.cpython-311.pyc", b.data(11), 0)
		}, nil, nil},
		{"hard link frees nothing", func(b *box) {
			p := b.put("work/h.mp4", b.data(11), 0)
			must(b.t, os.Mkdir(b.path("x"), 0700))
			must(b.t, os.Link(p, b.path("x/h.mp4")))
		}, nil, nil},
		{"a hidden second stream", func(b *box) {
			v := b.data(11)
			b.put("keep/a.mp4", v, 0)
			must(b.t, os.WriteFile(b.put("new/a.mp4", v, 5)+":notes", []byte("secret note"), 0600))
		}, nil, nil},
		{"a hidden stream on a folder", func(b *box) {
			twice(b, "keep/a.mp4", "new/a.mp4")
			must(b.t, os.WriteFile(b.path("new")+":notes", []byte("on the folder"), 0600))
		}, []string{"new/a.mp4"}, nil},
		{"a backup never makes the original go", func(b *box) {
			b.put("Original/plan.txt", []byte("own"), 0)
			b.put("backup/new.txt", []byte("own2"), 6)
			for i := range 3 {
				clip, name := b.data(11), fmt.Sprintf("%d.mp4", i)
				b.put("Original/"+name, clip, 0)
				b.put("backup/clips/"+name, clip, 5)
			}
		}, nil, nil},
		{"smaller than what is worth a decision", func(b *box) {
			v := b.data(9)
			b.put("keep/a.mp4", v, 0)
			b.put("new/a.mp4", v, 5)
		}, nil, nil},
	})

	t.Run("no second piece out of a backup", func(t *testing.T) {
		b := newBox(t)
		x, y := b.data(12), b.data(11)
		b.put("src/x/x.mp4", x, 0)
		b.put("src/y.txt", b.data(30), 0)
		b.put("src/g/g.mp4", y, 0)
		b.put("backup/x/x.mp4", x, -9)
		b.put("backup/g/g.mp4", y, 5)
		b.put("backup/own.txt", b.data(1), 5)
		for name := range b.find() {
			if strings.HasPrefix(name, "backup") {
				t.Error(b.show())
			}
		}
		b.cleanAll()
	})
	t.Run("one odd stream drops one item only", func(t *testing.T) {
		b := newBox(t)
		v := b.data(11)
		b.put("keep/a.mp4", v, 0)
		must(t, os.WriteFile(b.put("new/a.mp4", v, 5)+":com.dropbox.attrs", []byte("x"), 0600))
		twice(b, "k2/b.mp4", "n2/b.mp4")
		b.lists("n2")
	})
}

// A copy that something else may remove is no reason to let the other one go.
func TestOtherCopyMayGoAnyway(t *testing.T) {
	run(t, []trap{
		{"the other copy is in a folder AJK cleans", func(b *box) {
			twice(b, "app/build/o.mp4", "keep/o.mp4")
			b.knows("app/build")
		}, nil, nil},
		{"the other copy is a single file AJK cleans", func(b *box) {
			twice(b, "keep/a.mp4", "new/a.mp4")
			b.knows("keep/a.mp4")
		}, nil, nil},
		{"AJK cleans the other one, path in long form", func(b *box) {
			twice(b, "application/build-two/o.mp4", "keep/o.mp4")
			// One of both spellings is not the one the listing has.
			b.o.known = []scan.Item{{Path: strings.ToUpper(short(b.t, b.path("application/build-two")))}}
		}, nil, nil},
		{"the other copy is inside .git", func(b *box) { twice(b, "app/.git/lfs/o.mp4", "keep/o.mp4") }, nil, nil},
		{"the other copy is in a hidden folder", func(b *box) {
			twice(b, "stuff/v.mp4", "final/v.mp4")
			name, err := windows.UTF16PtrFromString(b.path("stuff"))
			must(b.t, err)
			must(b.t, windows.SetFileAttributes(name, windows.FILE_ATTRIBUTE_HIDDEN|windows.FILE_ATTRIBUTE_SYSTEM))
		}, nil, nil},
	})
	for _, p := range []string{"$RECYCLE.BIN/S-1/$RAB12CD.mp4", ".dropbox.cache/v.mp4", "#recycle/v.mp4", ".Trash-1000/v.mp4", ".stversions/v.mp4", "app/.svn/pristine/v.mp4", "OneDrive/v.mp4"} {
		t.Run("the other copy is in "+filepath.Base(filepath.Dir(p)), func(t *testing.T) {
			b := newBox(t)
			twice(b, p, "final/v.mp4")
			b.lists()
		})
	}
}

func TestNamesAndLinks(t *testing.T) {
	t.Run("a recording still being written", func(t *testing.T) {
		b := newBox(t)
		twice(b, "keep/a.mp4", "rec/a.mp4")
		live, err := os.Create(b.path("rec/live.mkv"))
		must(t, err)
		defer live.Close()
		_, err = live.Write(noise("live", 5000))
		must(t, err)
		for name := range b.find() {
			if name == "rec" || strings.Contains(name, "live") {
				t.Error(b.show())
			}
		}
		b.cleanAll()
		if !exists(live.Name()) {
			t.Error("the recording is gone")
		}
	})
	t.Run("a folder name ending in a dot", func(t *testing.T) {
		b := newBox(t)
		b.put("take1/v.mp4", b.data(11), 0)
		dot := `\\?\` + b.path("take1") + "."
		must(t, os.Mkdir(dot, 0700))
		t.Cleanup(func() { os.RemoveAll(dot) })
		// Windows would open the first one under this name.
		must(t, os.WriteFile(dot+`\v.mp4`, b.data(11), 0600))
		b.lists()
	})
	t.Run("two names that become one in lower case", func(t *testing.T) {
		b := newBox(t)
		v := b.data(11)
		b.put("keep/a.mp4", v, 0)
		b.put("x/\u0130.mp4", v, 5)
		b.put("x/i.mp4", b.data(11), 5)
		b.lists()
	})
	t.Run("edited, but size and time look the same", func(t *testing.T) {
		b := newBox(t)
		v := b.data(11)
		b.put("keep/a.mp4", v, 0)
		p := b.put("new/a.mp4", v, 5)
		if units := b.find(); units["new"] == nil || len(units) != 1 {
			t.Fatal(b.show())
		}
		v[5*kb] ^= 1
		must(t, os.WriteFile(p, v, 0600))
		stamp(t, p, time.Time{}, b.when(5))
		b.lists()
	})
	t.Run("a copy turned into a hard link", func(t *testing.T) {
		b := newBox(t)
		twice(b, "keep/a.mp4", "new/a.mp4")
		if units := b.find(); units["new"] == nil {
			t.Fatal(b.show())
		}
		must(t, os.Remove(b.path("new/a.mp4")))
		must(t, os.Link(b.path("keep/a.mp4"), b.path("new/a.mp4")))
		b.lists()
	})
	t.Run("a folder a junction leads to", func(t *testing.T) {
		b := newBox(t)
		twice(b, "keep/a.mp4", "new/a.mp4")
		b.junction("use/j", b.path("new"))
		b.lists()
	})
	t.Run("a junction with a short name", func(t *testing.T) {
		b := newBox(t)
		twice(b, "keep/a.mp4", "version-two-of-it/a.mp4")
		s := short(t, b.path("version-two-of-it"))
		if !strings.Contains(filepath.Base(s), "~") {
			t.Skip("no short names on this drive")
		}
		b.junction("use/j", s)
		b.lists()
	})
	t.Run("a root given by its short name", func(t *testing.T) {
		b := newBox(t)
		twice(b, "keep/a.mp4", "new/a.mp4")
		b.settle()
		r, err := Find(t.Context(), short(t, b.root), b.o)
		must(t, err)
		if len(r.Units) != 1 || r.Root != b.root || r.Units[0].Path != b.path("new") {
			t.Fatalf("%+v", r)
		}
	})
}

// Files above 8 MB are first compared by their first MB.
func TestLargeFiles(t *testing.T) {
	b := newBox(t)
	v := b.data(9 << 10)
	b.put("equal/a.mp4", v, 0)
	b.put("equal2/a.mp4", v, 5)
	v[len(v)-1] ^= 1
	b.put("end/a.mp4", v, 6)
	v[0] ^= 1
	b.put("begin/a.mp4", v, 7)
	b.lists("equal2")
}

func TestMentions(t *testing.T) {
	only := func(t *testing.T, b *box, want ...string) {
		t.Helper()
		units := b.lists("new")
		if u := units["new"]; !slices.Equal(u.Mentions, want) || u.Mentioned != len(want) {
			t.Error(b.show())
		}
	}
	text := func(s string) []byte { return []byte(s) }
	wide := func(big bool) func(string) []byte {
		return func(s string) (out []byte) {
			for _, u := range utf16.Encode([]rune(s)) {
				if big {
					out = append(out, byte(u>>8), byte(u))
				} else {
					out = append(out, byte(u), byte(u>>8))
				}
			}
			return out
		}
	}
	for name, encode := range map[string]func(string) []byte{"utf-8": text, "utf-16-le": wide(false), "utf-16-be": wide(true)} {
		t.Run("an AE project uses it, written as "+name, func(t *testing.T) {
			b := newBox(t)
			twice(b, "keep/素材.mp4", "new/素材.mp4")
			b.put("film.aep", slices.Concat([]byte("RIFX\x00\x01\x02"), encode(b.path("new/素材.mp4")), []byte("\x00\xff\xfe")), 6)
			only(t, b, "film.aep")
		})
	}
	t.Run("a Premiere project uses it", func(t *testing.T) {
		b := newBox(t)
		twice(b, "keep/a.mp4", "new/a.mp4")
		var out bytes.Buffer
		w := gzip.NewWriter(&out)
		_, err := fmt.Fprintf(w, "<ActualMediaFilePath>%s</ActualMediaFilePath>", b.path("new/a.mp4"))
		must(t, err)
		must(t, w.Close())
		b.put("cut.prproj", out.Bytes(), 6)
		only(t, b, "cut.prproj")
	})
	t.Run("a script of another project uses it", func(t *testing.T) {
		b := newBox(t)
		twice(b, "keep/a.mp4", "new/a.mp4")
		other := t.TempDir()
		script := filepath.Join(other, "play.ps1")
		must(t, os.WriteFile(script, []byte("cd \\\nplay "+b.path("new/a.mp4")), 0600))
		must(t, os.WriteFile(filepath.Join(other, "else.ps1"), []byte("play new\\a.mp4"), 0600))
		b.o.Others = []string{other, b.root}
		only(t, b, script+":2")
	})
	// It holds far too much that is no project.
	t.Run("the home is not searched", func(t *testing.T) {
		b := newBox(t)
		twice(b, "keep/a.mp4", "new/a.mp4")
		must(t, os.WriteFile(filepath.Join(b.o.Home, "all.txt"), []byte(b.path("new/a.mp4")), 0600))
		b.o.Others = []string{b.o.Home}
		only(t, b)
	})
	t.Run("nor is it by another name", func(t *testing.T) {
		b := newBox(t)
		twice(b, "keep/a.mp4", "new/a.mp4")
		must(t, os.WriteFile(filepath.Join(b.o.Home, "all.txt"), []byte(b.path("new/a.mp4")), 0600))
		link := filepath.Join(t.TempDir(), "h")
		junction(t, link, b.o.Home)
		b.o.Others, b.o.Home = []string{long(b.o.Home)}, link
		only(t, b)
	})
}

// Without a list of what AJK cleans anyway nothing can be offered.
func TestRefusals(t *testing.T) {
	refused := func(t *testing.T, b *box, root, because string) {
		t.Helper()
		if r, err := Find(t.Context(), root, b.o); err == nil || r != nil || !strings.Contains(err.Error(), because) {
			t.Fatalf("%+v %v", r, err)
		}
	}
	t.Run("no list of what AJK cleans: nothing is listed", func(t *testing.T) {
		b := newBox(t)
		b.put("app/package.json", []byte("{}"), 0)
		twice(b, "app/node_modules/x/keep/a.mp4", "app/node_modules/x/new/a.mp4")
		b.o.given = false
		refused(t, b, b.path("app/node_modules/x"), "AJK 不能扫描这个文件夹")
	})
	t.Run("a refusal leaves no old list behind", func(t *testing.T) {
		b := newBox(t)
		twice(b, "keep/a.mp4", "new/a.mp4")
		if len(b.find()) != 1 {
			t.Fatal(b.show())
		}
		must(t, os.Rename(b.root, b.root+".old"))
		refused(t, b, b.root, "不能检查这个文件夹")
	})
	t.Run("the home and what programs keep in it", func(t *testing.T) {
		b := newBox(t)
		dir := filepath.Join(b.o.Home, "AppData", "Local", "x")
		must(t, os.MkdirAll(dir, 0700))
		refused(t, b, b.o.Home, "不能检查这个文件夹")
		refused(t, b, dir, "不能检查这个文件夹")
	})
}

// The list of what AJK cleans is made by a scan unless a test gives it.
func TestScanSaysWhatIsKnown(t *testing.T) {
	b := newBox(t)
	b.o.given = false
	b.put("app/package.json", []byte("{}"), 0)
	twice(b, "app/dist/v.mp4", "keep/v.mp4")
	twice(b, "app/src/w.mp4", "other/w.mp4")
	b.lists("other")
}
