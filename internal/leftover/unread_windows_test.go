package leftover

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"regexp/syntax"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/zixin947/ajk/internal/testenv"
)

// A pattern is not tried where it cannot match. Every pattern of the package is
// asked for texts it matches, and has to find them all.
func TestPatternsMissNothing(t *testing.T) {
	testenv.Home(t)
	files, err := filepath.Glob("*_windows.go")
	if err != nil {
		t.Fatal(err)
	}
	source := regexp.MustCompile("(?s)\\bcompile\\((`[^`]+`|\"(?:[^\"\\\\\n]|\\\\.)+\")\\)")
	all, quick := 0, 0
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range source.FindAllStringSubmatch(string(b), -1) {
			s, err := strconv.Unquote(m[1])
			if err != nil {
				t.Fatal(name, err)
			}
			p := compile(s)
			tree, err := syntax.Parse(s, syntax.Perl)
			if err != nil {
				t.Fatal(name, err)
			}
			if all++; len(p.words) > 0 {
				quick++
			}
			for range 100 {
				var text strings.Builder
				matching(tree, &text)
				if in := text.String(); p.Regexp.MatchString(in) && !p.MatchString(in) {
					t.Fatalf("%s: %q is not found in %q, words %q", name, s, in, p.words)
				}
			}
		}
	}
	if all < 90 || quick < all/2 {
		t.Errorf("%d patterns, %d of them quick", all, quick)
	}
	for s, want := range map[string]string{
		`curl|wget`: "[curl wget]", `a(bc)+d`: "[bc]", `(?i)curl`: "[]", `x*`: "[]", `ab|c*`: "[]", `\bgo +(build|run)\b`: "[build run]", `(?:abc)?de`: "[de]", `(?:abc){2,3}`: "[abc]", `[0-9]+`: "[]",
	} {
		if got := fmt.Sprint(compile(s).words); got != want {
			t.Errorf("%s needs %s, want %s", s, got, want)
		}
	}
}

// matching writes a text that a pattern matches, as far as it is up to one part.
func matching(re *syntax.Regexp, out *strings.Builder) {
	times := func(from, to int) {
		for range from + rand.IntN(to-from+1) {
			matching(re.Sub[0], out)
		}
	}
	switch re.Op {
	case syntax.OpLiteral:
		for _, r := range re.Rune {
			if re.Flags&syntax.FoldCase != 0 && rand.IntN(2) == 0 {
				out.WriteString(strings.ToUpper(string(r)))
			} else {
				out.WriteRune(r)
			}
		}
	case syntax.OpCharClass:
		i := 2 * rand.IntN(len(re.Rune)/2)
		out.WriteRune(re.Rune[i] + rand.Int32N(min(re.Rune[i+1]-re.Rune[i], 200)+1))
	case syntax.OpAnyChar, syntax.OpAnyCharNotNL:
		out.WriteByte('x')
	case syntax.OpCapture:
		matching(re.Sub[0], out)
	case syntax.OpStar:
		times(0, 3)
	case syntax.OpPlus:
		times(1, 3)
	case syntax.OpQuest:
		times(0, 1)
	case syntax.OpRepeat:
		times(re.Min, max(re.Min, min(re.Max, re.Min+3)))
	case syntax.OpConcat:
		for _, part := range re.Sub {
			matching(part, out)
		}
	case syntax.OpAlternate:
		matching(re.Sub[rand.IntN(len(re.Sub))], out)
	}
}

// download is a job that left an installer in temp, below a folder.
func download(t *testing.T, in string) *job {
	t.Helper()
	j := newJob(t, "claudecode")
	j.from = filepath.Join(j.root, in)
	name := filepath.Join(in, `temp\sdk.zip`)
	j.lines = nil
	j.ask("做一个片头")
	j.run(`curl -L https://example.com/sdk.zip -o temp/sdk.zip`)
	j.put(name, 40)
	j.end("好了。")
	return j
}

func (j *job) judged(more ...Session) (list []string, _ error) {
	j.t.Helper()
	v, err := Look(context.Background(), []string{j.root}, append(j.sessions(), more...))
	if err != nil {
		j.t.Fatal(err)
	}
	v.now = v.now.Add(old)
	leaves, err := v.Find(context.Background(), j.root, nil)
	for _, l := range leaves {
		rel, _ := filepath.Rel(j.root, l.Path)
		list = append(list, rel)
	}
	return list, err
}

// lock keeps a file from being read, as a program that runs does.
func (j *job) lock(name string) (free func()) {
	j.t.Helper()
	p, err := windows.UTF16PtrFromString(filepath.Join(j.root, name))
	if err != nil {
		j.t.Fatal(err)
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		j.t.Fatal(err)
	}
	return func() { windows.CloseHandle(h) }
}

// A file that cannot be read may name what looks unneeded. It is named, and
// silences its own project and no other.
func TestAFileNobodyCanRead(t *testing.T) {
	for name, c := range map[string]struct {
		in     string // where the work was
		file   string
		silent bool
	}{
		"in the project":             {"", `src\make.py`, true},
		"a document cut off":         {"", `docs\plan.docx`, true},
		"a project cut off":          {"", `edit\cut.prproj`, true},
		"what an editor holds":       {"", `.vs\film\v17\Browse.VC.opendb`, false},
		"what a browser holds":       {"", `profile\Default\Network\Cookies`, false},
		"in a folder of projects":    {"one", `make.py`, true},
		"in the project next to it":  {"one", `two\make.py`, false},
		"in the same one of several": {"one", `one\src\make.py`, true},
	} {
		t.Run(name, func(t *testing.T) {
			j := download(t, c.in)
			want := filepath.Join(c.in, "temp")
			var more []Session
			if c.in != "" {
				for _, in := range []string{"", "two"} {
					other := &job{t: t, from: filepath.Join(j.root, in), began: j.began, agent: "claudecode"}
					other.ask("看看这里有什么")
					more = append(more, other.sessions()...)
				}
			}
			switch filepath.Ext(c.file) {
			case ".docx":
				j.write(c.file, "PK\x03\x04 half of it")
			case ".prproj":
				j.write(c.file, "\x1f\x8b\x08\x00half")
			default:
				if strings.Contains(c.file, "profile") {
					j.write(`profile\Local State`, "{}")
					j.write(`profile\Default\Preferences`, "{}")
				}
				j.write(c.file, "print(1)")
				defer j.lock(c.file)()
			}
			list, err := j.judged(more...)
			if c.silent {
				if len(list) != 0 || err == nil || !strings.HasSuffix(err.Error(), filepath.Join(j.root, c.file)) {
					t.Fatalf("%q, %v", list, err)
				}
			} else if len(list) != 1 || list[0] != want || err != nil {
				t.Fatalf("%q, %v", list, err)
			}
		})
	}
}

// Many of them make one short line.
func TestManyFilesNobodyCanRead(t *testing.T) {
	j := download(t, "")
	for i := range 40 {
		name := fmt.Sprintf(`src\part%02d.py`, i)
		j.write(name, "print(1)")
		defer j.lock(name)()
	}
	if _, err := j.judged(); err == nil || !strings.HasSuffix(err.Error(), " (+39)") || strings.Contains(err.Error(), "\n") {
		t.Fatal(err)
	}
}

// What is only listed here is not fetched to look at it.
func TestAFileThatIsElsewhere(t *testing.T) {
	j := download(t, "")
	j.write("make.py", "print(1)")
	p, err := windows.UTF16PtrFromString(filepath.Join(j.root, "make.py"))
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.SetFileAttributes(p, windows.FILE_ATTRIBUTE_OFFLINE); err != nil {
		t.Fatal(err)
	}
	if list, err := j.judged(); len(list) != 0 || err == nil {
		t.Fatalf("%q, %v", list, err)
	}
	s := &scene{tree: &tree{root: j.root}}
	if _, err := s.open(&node{name: "make.py", parent: &node{dir: true}, far: true}); !errors.Is(err, errAway) {
		t.Fatal("it was opened:", err)
	}
}

// A session that was cut off may say that something must stay, in the project it
// belongs to and in those it names.
func TestASessionNobodyCanRead(t *testing.T) {
	j := download(t, "")
	elsewhere := t.TempDir()
	bad := filepath.Join(t.TempDir(), "bad.jsonl.zst")
	if err := os.WriteFile(bad, []byte("\x28\xb5\x2f\xfdno"), 0600); err != nil {
		t.Fatal(err)
	}
	for folder, silent := range map[string]bool{j.root: true, filepath.Join(j.root, "src"): true, filepath.Dir(j.root): true, "": true, elsewhere: false, j.root + "2": false} {
		list, err := j.judged(Session{Path: bad, Agent: "codex", Folder: folder})
		if silent && (len(list) != 0 || err == nil || !strings.HasSuffix(err.Error(), bad)) || !silent && (len(list) != 1 || err != nil) {
			t.Errorf("opened in %q: %q, %v", folder, list, err)
		}
	}
	w := &woods{trees: []*tree{{top: &node{dir: true}}, {top: &node{dir: true}}}}
	heard := talk{names: []named{{n: w.trees[1].top}, {n: w.trees[1].top}, {n: &node{}}}}
	if got := heard.trees(w); len(got) != 1 || got[0] != w.trees[1] {
		t.Errorf("%v", got)
	}
}

// After the power went off a line is full of zeros, or of half of another one.
// It is heard, but does not hold up everything else.
func TestADamagedLine(t *testing.T) {
	filler := strings.Repeat("把第二段的字幕往后移一点，然后看看 src/make.py 里的参数。", 6000)
	for name, c := range map[string]struct {
		line string
		want []string
	}{
		"zeros":              {strings.Repeat("\x00", 8<<20), []string{"temp"}},
		"half a line":        {`{"type":"user","message":{"content":"` + filler, []string{"temp"}},
		"with a word in it":  {`{"type":"user","message":{"content":"` + filler + `\ntemp 不要删\n` + filler, nil},
		"after zeros":        {strings.Repeat("\x00", 1<<20) + `{"type":"user","message":{"content":"temp 不要删"`, nil},
		"between two halves": {strings.Repeat("x", pieceSize*2) + " temp 不要删 " + strings.Repeat("x", pieceSize*2), nil},
	} {
		t.Run(name, func(t *testing.T) {
			j := download(t, "")
			j.lines = append(j.lines, c.line)
			began := time.Now()
			list, err := j.judged()
			if err != nil || fmt.Sprint(list) != fmt.Sprint(c.want) {
				t.Errorf("%q, %v; want %q", list, err, c.want)
			}
			t.Logf("%.1f MB in %v", float64(len(c.line))/1e6, time.Since(began))
			ctx, stop := context.WithTimeout(context.Background(), 50*time.Millisecond)
			defer stop()
			began = time.Now()
			Look(ctx, []string{j.root}, j.sessions())
			if took := time.Since(began); took > 5*time.Second {
				t.Errorf("stopped after %v", took)
			}
		})
	}
}

// A mistake that one file brings out does not end the program.
func TestAPanicIsAnError(t *testing.T) {
	testenv.Home(t)
	broken := func(i int) (err error) {
		defer Caught(&err)
		if i == 3 {
			panic("no such thing")
		}
		return nil
	}
	if err := broken(3); err == nil || !strings.Contains(err.Error(), "no such thing") || broken(1) != nil {
		t.Error(err)
	}
	all := func() (err error) {
		defer Caught(&err)
		each(100, func(i int) {
			if i == 7 {
				panic("seven")
			}
		})
		return nil
	}
	if err := all(); err == nil || !strings.Contains(err.Error(), "seven") {
		t.Error(err)
	}
	// Trigger a Go panic while scanning one file. A nil node instead causes
	// a hardware access violation, which Windows may not deliver recoverably.
	s := &scene{tree: &tree{root: t.TempDir(), top: &node{dir: true}}}
	const text = "./clip.mp4"
	doc := &node{parent: s.top, name: "project.txt", bytes: int64(len(text))}
	clip := &node{parent: s.top, name: "clip.mp4"}
	if err := os.WriteFile(filepath.Join(s.root, doc.name), []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	names := sought{clip.name: {clip}}
	if err := s.trail(t.Context(), names, doc, nil); err == nil || !strings.Contains(err.Error(), "nil map") {
		t.Errorf("missing per-file panic: %v", err)
	}
	found := map[*node]bool{}
	if err := s.trail(t.Context(), names, doc, found); err != nil || !found[clip] {
		t.Errorf("cannot scan after panic: %v, %v", err, found)
	}
}
