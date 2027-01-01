package dupes

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/zixin947/ajk/internal/leftover"
)

// The content of a copy is there twice, its path only once. Where a script, a
// setting or a note leads to the later copy, that one is in use, and a scan
// does not offer it. Nor does it offer the first one instead: what leads to a
// copy does not say which of them was there first. And what has nothing to do
// with that very path holds nothing back.

// spare is something that is there twice, in one of the forms a scan lists.
type spare struct {
	goes  string // the later copy
	build func(b *box)
}

var (
	aFile      = spare{"again/one.mp4", func(b *box) { filmed(b, 1) }}
	aLargeFile = spare{"again/one.mp4", func(b *box) { filmed(b, kb) }}
	aFolder    = copied("film", "again")
	anArchive  = spare{"dl/t.zip", func(b *box) {
		inTools(b, stored, part{"t/a.bin", b.data(11)}, part{"t/b.bin", b.data(3)})
	}}
	// Whole projects, with scripts and notes that lead to parts of their own.
	aProject     = project("clips")
	withMaterial = project("素材")
)

// copied has all of a folder twice.
func copied(first, second string) spare {
	return spare{second, func(b *box) {
		x, y := b.data(11), b.data(3)
		for dir, at := range map[string]int{first: 0, second: 5} {
			b.put(dir+"/one.mp4", x, at)
			b.put(dir+"/in/two.bin", y, at)
		}
	}}
}

func project(films string) spare {
	return spare{"app - 副本", func(b *box) {
		x := b.data(11)
		for dir, at := range map[string]int{"app": 0, "app - 副本": 5} {
			b.put(dir+"/"+films+"/one.mp4", x, at)
			b.put(dir+"/play.py", []byte(`play("`+films+`/one.mp4")`), at)
			b.put(dir+"/README.md", []byte(`[片头](`+films+`/one.mp4)`), at)
		}
	}}
}

// filmed has one film twice. The second folder has more than that, so that it
// does not go as a whole.
func filmed(b *box, times int) {
	x := b.data(11 * times)
	b.put("film/one.mp4", x, 0)
	b.put("again/one.mp4", x, 5)
	b.put("again/own.bin", b.data(30*times), 5)
}

// lead is what somebody wrote after a copy was listed. In the texts <root> is
// the full path of the project, and <json> the same as data has it.
type lead struct {
	name  string
	form  spare
	files map[string]string
}

// writeTo puts them into a project. They may speak of another one.
func writeTo(to *box, root string, files map[string]string) {
	to.t.Helper()
	quoted, err := json.Marshal(root)
	must(to.t, err)
	full := strings.NewReplacer("<root>", root, "<json>", strings.Trim(string(quoted), `"`))
	for name, text := range files {
		text = full.Replace(text)
		if filepath.Ext(name) == ".prproj" {
			var packed bytes.Buffer
			w := gzip.NewWriter(&packed)
			_, err := w.Write([]byte(text))
			must(to.t, err)
			must(to.t, w.Close())
			text = packed.String()
		}
		to.now(name, []byte(text))
	}
}

// offered is what a scan lists here, when it also went to some other projects.
func (b *box) offered(others ...string) []string {
	b.t.Helper()
	b.settle()
	r, err := Behind(b.t.Context(), b.o, append([]string{b.root}, others...), nil)
	must(b.t, err)
	b.r = r
	out := []string{}
	for _, u := range r.Units {
		out = append(out, b.rel(u.Path))
	}
	slices.Sort(out)
	return out
}

func (b *box) offers(want ...string) bool {
	b.t.Helper()
	got := b.offered()
	if !slices.Equal(got, want) {
		b.t.Errorf("listed %q, want %q%s", got, want, b.show())
		return false
	}
	return true
}

// clears cleans the only thing on the list and says whether it went. If not,
// all is as it was, and the reason given is a true one.
func (b *box) clears() bool {
	b.t.Helper()
	files, content := b.tree(), contents(b.t, b.root)
	u := b.r.Units[0]
	res := b.clean(Pick{u.ID, "path"})[0]
	if res.Error == "" {
		gone(b.t, u.Path)
		covers(b.t, content, contents(b.t, b.root))
		return true
	}
	if res.Bytes != 0 || !maps.Equal(files, b.tree()) {
		b.t.Errorf("refused, and not all is as it was: %+v", res)
	}
	// No conversation said so, and nobody touched the copy.
	if res.Error == errSaid.Error() || res.Error == errChanged.Error() {
		b.t.Errorf("refused for what is not so: %s", res.Error)
	}
	return false
}

// weigh lists a copy, writes what may lead to it, and looks again. One that is
// needed is not offered any more, and still shown as the same as the other. The
// list from before is still on the page, so it is cleaned by that one as well.
func weigh(t *testing.T, needed bool, leads ...lead) {
	t.Helper()
	for _, c := range leads {
		t.Run(c.name, func(t *testing.T) {
			b := newBox(t)
			c.form.build(b)
			if !b.offers(c.form.goes) {
				t.FailNow()
			}
			before := b.r
			writeTo(b, b.root, c.files)
			if !needed {
				b.offers(c.form.goes)
			} else if b.offers() && !slices.ContainsFunc(b.r.Review, func(r leftover.Review) bool { return b.rel(r.Path) == c.form.goes && r.Peer != "" }) {
				t.Errorf("nobody is told that there are two: %+v", b.r.Review)
			}
			b.r = before
			if went := b.clears(); went == needed {
				t.Errorf("by the list from before: went %v, want %v", went, !needed)
			}
		})
	}
}

func TestPathUseByAScriptOrASetting(t *testing.T) {
	weigh(t, true, []lead{
		{"a script", aFile, map[string]string{"play.py": `play("again/one.mp4")`}},
		{"a script in a folder of its own", aFile, map[string]string{"tools/play.ps1": `& mpv "$PSScriptRoot\..\again\one.mp4"`}},
		{"a batch file", aFile, map[string]string{"play.bat": `start "" "%~dp0again\one.mp4"`}},
		{"a script that goes there first", aFile, map[string]string{"play.cmd": "cd again\r\nmpv one.mp4\r\n"}},
		{"a path that is put together", aFile, map[string]string{"make.py": `src = os.path.join(here, "again", "one.mp4")`}},
		{"a full path", aFile, map[string]string{"play.cmd": `mpv "<root>\again\one.mp4"`}},
		// The name alone is a path there, though the first copy has it too.
		{"a page next to it", aFile, map[string]string{"again/index.html": `<video src="one.mp4"></video>`}},
		{"localhost", aFile, map[string]string{"index.html": `<video src="http://localhost/again/one.mp4"></video>`}},
		{"localhost with port", aFile, map[string]string{"index.html": `<video src="http://localhost:8080/again/one.mp4"></video>`}},
		{"loopback", aFile, map[string]string{"index.html": `<video src="http://127.0.0.1/again/one.mp4"></video>`}},
		{"IPv6 loopback", aFile, map[string]string{"index.html": `<video src="http://[::1]/again/one.mp4"></video>`}},
		{"embedded in notes", aFile, map[string]string{"again/guide.md": `<video src="one.mp4"></video>`}},
		{"local playlist", aFile, map[string]string{"again/list.txt": `file 'one.mp4'`}},
		{"local scene", aFile, map[string]string{"again/scenes.json": `{"src":"one.mp4"}`}},
		{"local editing timeline", aFile, map[string]string{"again/film.mlt": `<property name="resource">one.mp4</property>`}},
		{"a setting", aFile, map[string]string{"app.yaml": `intro: again/one.mp4`}},
		{"data with a full path", aFile, map[string]string{"scenes.json": `{"clips": ["<json>\\again\\one.mp4"]}`}},
		{"a setting that takes both", aFile, map[string]string{"config.json": `{"intro": "film/one.mp4", "outro": "again/one.mp4"}`}},
		{"one file of a folder", aFolder, map[string]string{"play.py": `play("again/in/two.bin")`}},
		{"a folder", aFolder, map[string]string{"config.json": `{"clips": "again/"}`}},
		{"an archive", anArchive, map[string]string{"setup.ps1": `Expand-Archive "$PSScriptRoot\dl\t.zip" tools`}},
	}...)
}

func TestPathUseByANote(t *testing.T) {
	weigh(t, true, []lead{
		{"a link", aFile, map[string]string{"README.md": `[片头](again/one.mp4)`}},
		{"a link from another folder", aFile, map[string]string{"docs/how.md": `![](../again/one.mp4)`}},
		{"a link to what lies next to it", aFile, map[string]string{"again/README.md": `[片头](one.mp4)`}},
		{"a plain text", aFile, map[string]string{"说明.txt": `成片里用的是 again\one.mp4`}},
		{"no spaces", aFile, map[string]string{"说明.txt": `片头用again/one.mp4这个文件`}},
		{"ends a sentence", aFile, map[string]string{"notes.txt": "Open again/one.mp4.\n"}},
		{"in capitals", aFile, map[string]string{"README.md": `[片头](Again/ONE.mp4)`}},
		{"one file of a folder", aFolder, map[string]string{"README.md": `[数据](again/in/two.bin)`}},
		{"an archive", anArchive, map[string]string{"README.md": "安装：把 `dl/t.zip` 解压到 tools"}},
		{"a list of checksums", aFile, map[string]string{"SHA256SUMS": strings.Repeat("a", 64) + "  again/one.mp4\n"}},
	}...)
}

// Everything here is about something else than the path of the later copy.
func TestPathUseElsewhere(t *testing.T) {
	weigh(t, false, []lead{
		{"the first copy, by a script", aFile, map[string]string{"play.py": `play("film/one.mp4")`}},
		{"the first copy, by a page next to it", aFile, map[string]string{"film/index.html": `<video src="one.mp4"></video>`}},
		{"the first copy, by a setting", aFile, map[string]string{"app.yaml": `intro: film/one.mp4`}},
		{"the first copy, by a note", aFile, map[string]string{"README.md": `[片头](film/one.mp4)`}},
		{"HTML label, not the target", aFile, map[string]string{"again/index.html": `<a href="../film/one.mp4">one.mp4</a>`}},
		{"a remote URL", aFile, map[string]string{"README.md": `[video](https://example.org/again/one.mp4)`}},
		{"a remote URL with port", aFile, map[string]string{"index.html": `<video src="https://example.org:8080/again/one.mp4"></video>`}},
		{"a comment", aFolder, map[string]string{"app.yaml": "# run it again\n"}},
		{"a message", aFolder, map[string]string{"run.bat": "echo try again\r\n"}},
		{"what was unpacked", anArchive, map[string]string{"run.py": `open("tools/t/a.bin")`}},
		{"a name that both have, by a script", aFile, map[string]string{"tools/list.py": `print("one.mp4")`}},
		{"a name that both have, by a note", aFile, map[string]string{"README.md": `片头是 one.mp4`}},
		{"a word that is the name of the folder", aFolder, map[string]string{"README.md": `If it fails, run it again.`}},
		{"the same path below another folder", aFile, map[string]string{
			"old/again/one.mp4": "another film", "play.py": `play("old/again/one.mp4")`}},
		{"the same path on another drive", aFile, map[string]string{"play.cmd": `mpv "Z:\other\again\one.mp4"`}},
		{"a longer name", aFile, map[string]string{"again/one.mp4.json": "{}", "play.py": `open("again/one.mp4.json")`}},
		{"what git passes over", aFile, map[string]string{".gitignore": `again/one.mp4`}},
		{"a log", aFile, map[string]string{"run.log": `wrote again/one.mp4`}},
		// That was for work that is done. Named leaves it out as well.
		{"a trial in a temporary folder", aFile, map[string]string{"temp/try.py": `play("again/one.mp4")`}},
		{"a copied project, by its own scripts and notes", aProject, nil},
		// A whole project is not an input just because it contains one.
		{"nothing, in a copied project with materials", withMaterial, nil},
	}...)
}

func TestPathUseDedicatedBackupOrInput(t *testing.T) {
	for _, name := range []string{"backup", "备份", "originals", "inputs", "raw/day1"} {
		t.Run(name, func(t *testing.T) {
			b := newBox(t)
			copied("film", name).build(b)
			if b.offers() && !slices.ContainsFunc(b.r.Review, func(r leftover.Review) bool {
				return r.Kind == "content" && r.Peer != "" && r.Protection == "source"
			}) {
				t.Fatalf("expected read-only comparison with protected input: %+v", b.r.Review)
			}
		})
	}
}

func TestPathUseLinkLabelIsNotItsTarget(t *testing.T) {
	b := newBox(t)
	x := b.data(11)
	b.put("film/one.mp4", x, 0)
	b.put("one.mp4", x, 5)
	writeTo(b, b.root, map[string]string{
		"docs/README.md": "[one.mp4](<../film/one.mp4>) and 《one.mp4》",
		"list.csv":       "name,frame\none.mp4,24",
	})
	b.offers("one.mp4")
	writeTo(b, b.root, map[string]string{"README.md": "[watch](one.mp4)"})
	b.offers()
}

func TestPathUseDistinctRoots(t *testing.T) {
	for _, c := range []struct{ dir, name, text string }{
		{"public", "index.html", `<video src="/one.mp4">`},
		{"static", "app.tsx", `const intro = staticFile("one.mp4")`},
		{"wwwroot", "app.js", `player.src = "/one.mp4"`},
		{"again", "play.cmd", "cd again\r\nmpv one.mp4\r\n"},
	} {
		t.Run(c.dir, func(t *testing.T) {
			b := newBox(t)
			x := b.data(11)
			b.put("one.mp4", x, 0)
			b.put(c.dir+"/one.mp4", x, 5)
			b.put(c.dir+"/own.bin", b.data(30), 5)
			if !b.offers(c.dir + "/one.mp4") {
				t.FailNow()
			}
			writeTo(b, b.root, map[string]string{c.name: c.text})
			b.offers()
		})
	}
}

func TestPathUseSelfContainedProject(t *testing.T) {
	b := newBox(t)
	x := b.data(11)
	for dir, at := range map[string]int{"app": 0, "copy": 5} {
		b.put(dir+"/one.mp4", x, at)
		b.put(dir+"/main.py", []byte("import util\n"), at)
		b.put(dir+"/util.py", []byte("pass\n"), at)
		b.put(dir+"/SHA256SUMS", []byte(strings.Repeat("a", 64)+"  one.mp4\n"), at)
	}
	b.offers("copy")
	writeTo(b, b.root, map[string]string{"use.py": "import copy.util\n"})
	b.offers()
}

// A script that takes all there is in a folder needs each file of it. One that
// goes through the whole project says nothing of any, and one that puts its own
// files there needs none of the others.
func TestPathUseOfAWholeFolder(t *testing.T) {
	all := func(dir, which string) map[string]string {
		return map[string]string{"gallery.py": "for clip in Path(\"" + dir + "\")." + which + ":\n    add(clip)\n"}
	}
	weigh(t, true,
		lead{"the one it is in", aFile, all("again", `glob("*.mp4")`)},
		lead{"the one the script lies in too", aFile, map[string]string{"again/gallery.py": "for clip in Path(__file__).parent.glob(\"*.mp4\"):\n    add(clip)\n"}},
		lead{"variable", aFile, map[string]string{"gallery.py": "clips = ROOT / 'again'\nfor clip in clips.glob('*.mp4'):\n    add(clip)\n"}},
		lead{"script parent variable", aFile, map[string]string{"again/gallery.py": "here = Path(__file__).parent\nclips = list(here.glob('*.mp4'))\n"}},
	)
	weigh(t, false,
		lead{"the one with the first copy", aFile, all("film", `glob("*.mp4")`)},
		lead{"the whole project", aFile, all(".", `rglob("*")`)},
		lead{"the one it is in, for something else", aFile, map[string]string{"cut.py": "out = Path(\"again\")\nsave(out / (name + \"-cut.mp4\"))\n"}},
	)
}

// Without its films such a project opens empty. They are large here, since the
// search for leftovers in these projects passes over what is below 10 MB.
func TestPathUseByAnEditingProject(t *testing.T) {
	weigh(t, true,
		lead{"After Effects", aLargeFile, map[string]string{"film.aep": "RIFX\x00\x01\x02<root>\\again\\one.mp4\x00\xff\xfe"}},
		lead{"Premiere", aLargeFile, map[string]string{"cut.prproj": `<ActualMediaFilePath><root>\again\one.mp4</ActualMediaFilePath>`}},
	)
}

// The scan may also have gone to the project of whoever needs it. One that has
// such a path itself means its own.
func TestPathUseFromAnotherProject(t *testing.T) {
	for _, c := range []struct {
		name   string
		needed bool
		files  map[string]string
	}{
		{"by the full path", true, map[string]string{"play.cmd": `mpv "<root>\again\one.mp4"`}},
		{"by a path of its own", false, map[string]string{"again/one.mp4": "another film", "play.py": `play("again/one.mp4")`}},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := newBox(t)
			aFile.build(b)
			other := bare(t, b.o.Home, t.TempDir())
			other.now("own.txt", []byte("own"))
			if got := b.offered(other.root); !slices.Equal(got, []string{aFile.goes}) {
				t.Fatalf("listed %q", got)
			}
			before := b.r
			writeTo(other, b.root, c.files)
			if got := b.offered(other.root); (len(got) == 0) != c.needed {
				t.Errorf("listed %q", got)
			}
			b.r = before
			if went := b.clears(); went == c.needed {
				t.Errorf("by the list from before: went %v, want %v", went, !c.needed)
			}
		})
	}
}

// Of three copies one is in use. It alone is held back.
func TestPathUseOfOneOfThree(t *testing.T) {
	build := func(t *testing.T) *box {
		b := newBox(t)
		x := b.data(11)
		for i, dir := range []string{"film", "again", "third"} {
			b.put(dir+"/one.mp4", x, 5*i)
			b.put(dir+"/own.bin", b.data(30+i), 5*i)
		}
		return b
	}
	use := map[string]string{"play.py": `play("again/one.mp4")`}
	t.Run("before the scan", func(t *testing.T) {
		b := build(t)
		writeTo(b, b.root, use)
		if b.offers("third/one.mp4") {
			b.cleanAll()
			b.offers()
		}
	})
	t.Run("after the scan", func(t *testing.T) {
		b := build(t)
		if !b.offers("again/one.mp4", "third/one.mp4") {
			t.FailNow()
		}
		writeTo(b, b.root, use)
		var picks []Pick
		for _, u := range b.r.Units {
			picks = append(picks, Pick{u.ID, "path"})
		}
		for i, res := range b.clean(picks...) {
			name := b.rel(b.r.Units[i].Path)
			if needed := name == "again/one.mp4"; exists(b.path(name)) != needed || (res.Error != "") != needed {
				t.Errorf("%s: there %v, %+v", name, exists(b.path(name)), res)
			}
		}
		if !exists(b.path("film/one.mp4")) {
			t.Error("the first one went")
		}
	})
}

// A script that nobody can read may lead there as well.
func TestPathUseThatNobodyCanRead(t *testing.T) {
	b := newBox(t)
	aFile.build(b)
	if !b.offers(aFile.goes) {
		t.FailNow()
	}
	before := b.r
	open := sync.OnceFunc(shut(t, b.now("play.py", []byte("print(1)"))))
	defer open()
	b.offers()
	if !slices.ContainsFunc(b.r.Warnings, func(w string) bool { return strings.Contains(w, "play.py") }) {
		t.Errorf("nobody is told: %q", b.r.Warnings)
	}
	b.r = before
	if res := b.clean(Pick{b.r.Units[0].ID, "path"})[0]; res.Error == "" {
		t.Fatalf("went by the list from before: %+v", res)
	}
	open()
	b.offers(aFile.goes)
}

// The deep check asks the user. It tells what leads to either copy, and the
// answer counts, whatever that is and whatever was written since.
func TestPathUseInTheDeepCheck(t *testing.T) {
	for _, c := range []struct {
		name   string
		at     int // when the second one came
		choice bool
		side   string
		goes   string
	}{
		{"the later one goes", 5, false, "path", "again/one.mp4"},
		{"nobody knows which was first", 0, true, "path", "again/one.mp4"},
		{"and the user takes the other", 0, true, "keep", "film/one.mp4"},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := newBox(t)
			x := b.data(11)
			b.put("film/one.mp4", x, 0)
			b.put("again/one.mp4", x, c.at)
			b.put("again/own.bin", b.data(30), c.at)
			writeTo(b, b.root, map[string]string{"play.py": `play("again/one.mp4")`, "README.md": `[片头](film/one.mp4)`})
			units := b.find()
			u := units["again/one.mp4"]
			if len(units) != 1 || u == nil || u.Choice != c.choice || u.Alt != c.choice || !slices.Equal(u.Mentions, []string{"play.py:1"}) || c.choice && !slices.Equal(u.AltMentions, []string{"README.md:1"}) {
				t.Fatal(b.show())
			}
			writeTo(b, b.root, map[string]string{"more.py": `play("again/one.mp4")`, "more.md": `[片头](film/one.mp4)`})
			if res := b.clean(Pick{u.ID, c.side})[0]; res.Error != "" {
				t.Fatalf("the user had said that it may go: %+v", res)
			}
			gone(t, b.path(c.goes))
		})
	}
}
