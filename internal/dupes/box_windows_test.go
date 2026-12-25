package dupes

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"maps"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nwaples/rardecode/v2"
	"golang.org/x/sys/windows"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/history"
	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
)

// The cases were found with files of many MB. Here a thing is worth a decision
// from 10 KB on, and data(11) is just above that.
const kb = 1 << 10

// box is a folder to look for copies in, with a home of its own. Whatever is
// cleaned in it is removed for good and never reaches the recycle bin.
type box struct {
	t     *testing.T
	root  string
	o     Options
	start time.Time
	n     int            // of data made so far
	dirs  map[string]int // folders that arrived at a time of their own
	r     *Report        // of the last find
}

func must(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func newBox(t *testing.T) *box {
	t.Helper()
	home := testenv.Home(t)
	b := bare(t, home, t.TempDir())
	old := recycle
	recycle = remove
	t.Cleanup(func() { recycle = old })
	// Three files that were written where they are tell when work began here.
	for i := range 3 {
		b.put(fmt.Sprintf("n%d.txt", i), fmt.Appendf(nil, "note %d", i), -50)
	}
	return b
}

// bare has no files yet and leaves the recycle bin to the caller.
func bare(t *testing.T, home, root string) *box {
	data := filepath.Join(home, "ajk")
	return &box{t: t, root: long(root), start: time.Now().Add(-1e6 * time.Second), dirs: map[string]int{}, o: Options{
		Home: home, least: 10 * kb, given: true,
		Paths: appdir.Paths{Config: filepath.Join(data, "config"), Cache: filepath.Join(data, "cache"), State: filepath.Join(data, "state")},
	}}
}

func remove(path string) (string, error) { return "recycle-bin", os.RemoveAll(path) }

// noise is the same for the same seed on every computer.
func noise(seed string, n int) []byte {
	out := make([]byte, n)
	rand.NewChaCha8(sha256.Sum256([]byte(seed))).Read(out)
	return out
}

// data makes n KB that nothing else holds.
func (b *box) data(n int) []byte {
	b.n++
	return noise(fmt.Sprint("data ", b.n), n*kb)
}

func (b *box) path(name string) string { return filepath.Join(b.root, filepath.FromSlash(name)) }

// when is a time in steps of 1000 seconds.
func (b *box) when(at int) time.Time { return b.start.Add(time.Duration(at) * 1000 * time.Second) }

// put writes a file that arrived at a time and was not changed since.
func (b *box) put(name string, content []byte, at int) string {
	b.t.Helper()
	p := b.now(name, content)
	stamp(b.t, p, b.when(at), b.when(at))
	return p
}

// now writes a file that arrives this moment.
func (b *box) now(name string, content []byte) string {
	b.t.Helper()
	p := b.path(name)
	must(b.t, os.MkdirAll(filepath.Dir(p), 0700))
	must(b.t, os.WriteFile(p, content, 0600))
	return p
}

// stamp says when a file or folder came to where it is. A zero time stays.
func stamp(t testing.TB, path string, created, written time.Time) {
	t.Helper()
	name, err := windows.UTF16PtrFromString(extended(path))
	must(t, err)
	h, err := windows.CreateFile(name, windows.FILE_WRITE_ATTRIBUTES, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	must(t, err)
	defer windows.CloseHandle(h)
	at := func(when time.Time) *windows.Filetime {
		if when.IsZero() {
			return nil
		}
		f := windows.NsecToFiletime(when.UnixNano())
		return &f
	}
	must(t, windows.SetFileTime(h, at(created), nil, at(written)))
}

// settle makes every folder older than the files, except those in dirs.
func (b *box) settle() {
	b.t.Helper()
	must(b.t, filepath.WalkDir(b.root, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() && p != b.root {
			stamp(b.t, p, b.when(-100), time.Time{})
		}
		return err
	}))
	for name, at := range b.dirs {
		stamp(b.t, b.path(name), b.when(at), time.Time{})
	}
}

// find lists the units by what may go, relative to the root.
func (b *box) find() map[string]*Unit {
	b.t.Helper()
	b.settle()
	r, err := Find(b.t.Context(), b.root, b.o)
	must(b.t, err)
	b.r = r
	units := map[string]*Unit{}
	for _, u := range r.Units {
		units[b.rel(u.Path)] = u
	}
	if len(units) != len(r.Units) {
		b.t.Fatal("listed twice: ", b.show())
	}
	return units
}

func (b *box) rel(path string) string {
	p, err := filepath.Rel(b.root, path)
	must(b.t, err)
	return filepath.ToSlash(p)
}

func (b *box) show() string {
	var s strings.Builder
	for _, u := range b.r.Units {
		fmt.Fprintf(&s, "\n  %s %s, keep %s, %s, choice %v, alt %v, mentions %q", u.Kind, b.rel(u.Path), b.rel(u.Keep), u.Why, u.Choice, u.Alt, u.Mentions)
	}
	return s.String()
}

// lists finds just the wanted, and then lets all of them go: everything there
// was has to be left somewhere.
func (b *box) lists(want ...string) map[string]*Unit {
	b.t.Helper()
	units := b.find()
	slices.Sort(want)
	if got := slices.Sorted(maps.Keys(units)); !slices.Equal(got, want) {
		b.t.Fatalf("listed %q, want %q%s", got, want, b.show())
	}
	b.cleanAll()
	return units
}

// cleanAll lets the first side of every unit go.
func (b *box) cleanAll() {
	b.t.Helper()
	before := contents(b.t, b.root)
	var picks []Pick
	for _, u := range b.r.Units {
		picks = append(picks, Pick{u.ID, "path"})
	}
	if picks == nil {
		return
	}
	for n, res := range b.clean(picks...) {
		u := b.r.Units[n]
		if res.Error != "" || res.Bytes != u.Bytes {
			b.t.Fatalf("%s stays: %+v", b.rel(u.Path), res)
		}
		if gone(b.t, u.Path); !exists(u.Keep) {
			b.t.Fatal("nothing kept of ", u.Path)
		}
	}
	covers(b.t, before, contents(b.t, b.root))
}

// clean returns what became of each pick.
func (b *box) clean(picks ...Pick) []safety.Result {
	b.t.Helper()
	var out []safety.Result
	sum, err := b.r.Clean(b.t.Context(), "run", b.o, picks, func(_ *Unit, _ string, done *safety.Result) {
		if done != nil {
			out = append(out, *done)
		}
	})
	must(b.t, err)
	failed := 0
	for _, r := range out {
		if r.Error != "" {
			failed++
		}
	}
	if len(out) != len(picks) || !sum.Complete || sum.Failed != failed || sum.Success != len(picks)-failed {
		b.t.Fatalf("%+v %+v", sum, out)
	}
	return out
}

// events reads the history as it was written.
func (b *box) events() []history.Event {
	b.t.Helper()
	text, err := os.ReadFile(b.o.Paths.HistoryFile())
	must(b.t, err)
	var all []history.Event
	for line := range strings.Lines(string(text)) {
		var e history.Event
		must(b.t, json.Unmarshal([]byte(line), &e))
		all = append(all, e)
	}
	return all
}

func (b *box) knows(names ...string) {
	for _, n := range names {
		b.o.known = append(b.o.known, scan.Item{Path: b.path(n), Kind: scan.Build})
	}
}

// junction makes name lead to target.
func (b *box) junction(name, target string) {
	b.t.Helper()
	junction(b.t, b.path(name), target)
}

func junction(t testing.TB, path, target string) {
	t.Helper()
	must(t, os.MkdirAll(filepath.Dir(path), 0700))
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", path, target).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
}

// short is the name old programs see, or path where the drive has none.
func short(t testing.TB, path string) string {
	t.Helper()
	in, err := windows.UTF16PtrFromString(path)
	must(t, err)
	buf := make([]uint16, windows.MAX_LONG_PATH)
	n, err := windows.GetShortPathName(in, &buf[0], uint32(len(buf)))
	must(t, err)
	return windows.UTF16ToString(buf[:n])
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func gone(t testing.TB, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatal("still there: ", path, err)
	}
}

// part is one entry of a ZIP to be.
type part struct {
	name    string
	content []byte
}

// stored makes a ZIP as most programs do: the sizes come before the content.
func stored(t testing.TB, parts ...part) []byte {
	t.Helper()
	return zipped(t, "", func(w *zip.Writer) {
		for _, p := range parts {
			raw(t, w, &zip.FileHeader{Name: p.name}, p.content, p.content)
		}
	})
}

// packed makes a ZIP as a program does that cannot go back in what it writes.
func packed(t testing.TB, parts ...part) []byte {
	t.Helper()
	return zipped(t, "", func(w *zip.Writer) {
		for _, p := range parts {
			f, err := w.Create(p.name)
			must(t, err)
			_, err = f.Write(p.content)
			must(t, err)
		}
	})
}

func zipped(t testing.TB, comment string, fill func(*zip.Writer)) []byte {
	t.Helper()
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	must(t, w.SetComment(comment))
	fill(w)
	must(t, w.Close())
	return out.Bytes()
}

// raw writes an entry whose packed form is given.
func raw(t testing.TB, w *zip.Writer, h *zip.FileHeader, content, form []byte) {
	t.Helper()
	h.CRC32, h.UncompressedSize64, h.CompressedSize64 = crc32.ChecksumIEEE(content), uint64(len(content)), uint64(len(form))
	f, err := w.CreateRaw(h)
	must(t, err)
	_, err = f.Write(form)
	must(t, err)
}

func deflated(t testing.TB, content []byte) []byte {
	t.Helper()
	var out bytes.Buffer
	w, err := flate.NewWriter(&out, flate.BestSpeed)
	must(t, err)
	_, err = w.Write(content)
	must(t, err)
	must(t, w.Close())
	return out.Bytes()
}

// contents is what a person could still get at below a folder: the files, and
// those in sound archives. It shares no code with the product.
func contents(t testing.TB, root string, ignore ...string) map[[32]byte]string {
	t.Helper()
	all := map[[32]byte]string{}
	must(t, filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && slices.ContainsFunc(ignore, func(i string) bool { return strings.EqualFold(i, p) }) {
			return filepath.SkipDir
		}
		if d.Type().IsRegular() {
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			leaves(p, b, all)
		}
		return nil
	}))
	return all
}

func leaves(name string, b []byte, all map[[32]byte]string) {
	if len(b) == 0 {
		return
	}
	var parts []part
	var err error
	switch strings.ToLower(filepath.Ext(name)) {
	case ".zip":
		parts, err = unzip(b)
	case ".rar":
		parts, err = unrar(b)
	}
	if err != nil || len(parts) == 0 {
		all[sha256.Sum256(b)] = name
		return
	}
	for _, p := range parts {
		leaves(name+"/"+p.name, p.content, all)
	}
}

func unzip(b []byte) (parts []part, err error) {
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, err
	}
	for _, f := range z.File {
		if f.FileInfo().IsDir() {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return nil, err
		}
		c, err := io.ReadAll(r)
		if err != nil {
			return nil, err
		}
		parts = append(parts, part{f.Name, c})
	}
	return parts, nil
}

func unrar(b []byte) (parts []part, err error) {
	z, err := rardecode.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	for {
		h, err := z.Next()
		if err == io.EOF {
			return parts, nil
		}
		if err != nil {
			return nil, err
		}
		if h.IsDir {
			continue
		}
		c, err := io.ReadAll(z)
		if err != nil {
			return nil, err
		}
		parts = append(parts, part{h.Name, c})
	}
}

func covers(t testing.TB, before, after map[[32]byte]string) {
	t.Helper()
	for h, name := range before {
		if _, ok := after[h]; !ok {
			t.Errorf("LOST the content of %s", name)
		}
	}
}
