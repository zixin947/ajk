package dupes

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func cachedFinder(b *box) *finder {
	b.t.Helper()
	f, err := survey(b.t.Context(), b.root, b.o)
	must(b.t, err)
	f.cache = openHashes(f.root, b.o.Paths.Cache, false)
	if f.cache == nil {
		b.t.Skip("requires a local NTFS test drive")
	}
	return f
}

func TestIncrementalFiles(t *testing.T) {
	b := newBox(t)
	body := b.data(40)
	a := b.put("input-private-name.bin", body, 0)
	second := b.put("second.bin", body, 0)
	scan := func(want int) (string, string) {
		t.Helper()
		f := cachedFinder(b)
		verify := f.verifier()
		one := verify.hash(f.byLow[strings.ToLower(a)])
		two := verify.hash(f.byLow[strings.ToLower(second)])
		if one == "" || two == "" || f.cache.hits != want {
			t.Fatalf("hits = %d, want %d; hashes %q %q", f.cache.hits, want, one, two)
		}
		f.cache.save()
		return one, two
	}
	first, _ := scan(0)
	scan(2)
	// Same length and restored modification time must not hide an edit.
	updated := slices.Clone(body)
	updated[len(body)/3]++
	must(t, os.WriteFile(second, updated, 0600))
	must(t, os.Chtimes(second, b.when(0), b.when(0)))
	if x, y := scan(1); x != first || y == first {
		t.Fatal("stale content after edit")
	}
	// Same path, same length, both dates restored, but a different file.
	must(t, os.Remove(second))
	b.put("second.bin", body, 0)
	if x, y := scan(1); x != y {
		t.Fatal("replacement was not measured")
	}
	c := cachedFinder(b).cache
	p := filepath.Join(c.dir, c.name)
	raw, err := os.ReadFile(p)
	must(t, err)
	if bytes.Contains(raw, []byte("input-private-name")) || bytes.Contains(raw, []byte(b.root)) {
		t.Fatal("cached a path")
	}
	raw[len(raw)/2] ^= 1
	must(t, os.WriteFile(p, raw, 0600))
	scan(0)
	scan(2)
	must(t, os.Remove(second))
	f := cachedFinder(b)
	f.verifier().hash(f.byLow[strings.ToLower(a)])
	f.cache.save()
	if len(cachedFinder(b).cache.old) != 1 {
		t.Fatal("stale entries not pruned")
	}
}

func TestIncrementalArchive(t *testing.T) {
	b := newBox(t)
	body := b.data(25)
	p := b.put("bundle.zip", stored(t, part{"data.bin", body}), 0)
	scan := func(hit bool) string {
		t.Helper()
		f := cachedFinder(b)
		f.guess()
		verified := f.verifier().contents(f.byLow[strings.ToLower(p)].arc)
		if verified["data.bin"] == "" || (f.cache.hits > 0) != hit {
			t.Fatalf("hits %d, members %v", f.cache.hits, verified)
		}
		f.cache.save()
		return verified["data.bin"]
	}
	first := scan(false)
	if scan(true) != first {
		t.Fatal("warm cache differs")
	}
	body[55]++
	must(t, os.WriteFile(p, stored(t, part{"data.bin", body}), 0600))
	must(t, os.Chtimes(p, b.when(0), b.when(0)))
	if scan(false) == first {
		t.Fatal("stale member hash")
	}
}

func TestIncrementalQuickAndDeep(t *testing.T) {
	b := newBox(t)
	body := b.data(2 * kb)
	b.put("film/one.mp4", body, 0)
	p := b.put("again/one.mp4", body, 5)
	b.put("again/more.mp4", b.data(3*kb), 5)
	b.quickly("again/one.mp4")
	c := openHashes(b.root, b.o.Paths.Cache, true)
	if c == nil {
		t.Skip("requires a local NTFS test drive")
	}
	path := filepath.Join(c.dir, c.name)
	start, err := os.Stat(path)
	must(t, err)
	b.find()
	b.quickly("again/one.mp4")
	current, err := os.Stat(path)
	must(t, err)
	if !os.SameFile(start, current) || !current.ModTime().Equal(start.ModTime()) {
		t.Fatal("unchanged quick index was rewritten")
	}
	if len(cachedFinder(b).cache.old) == 0 {
		t.Fatal("quick scan evicted deep cache")
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	o := b.o
	o.Progress = func(stage string, done, total int64) {
		if stage == "read" && done > 0 {
			cancel()
		}
	}
	if r, err := Find(ctx, b.root, o); r != nil || err != context.Canceled {
		t.Fatalf("warm scan ignored cancellation: %v, %v", r, err)
	}
	// Change only the end, preserving the first round's middle sample.
	body[len(body)-1]++
	must(t, os.WriteFile(p, body, 0600))
	must(t, os.Chtimes(p, b.when(5), b.when(5)))
	f := cachedFinder(b)
	f.cache = openHashes(b.root, b.o.Paths.Cache, true)
	f.guess()
	if f.cache.hits != 2 || f.cache.count != 4 {
		t.Fatalf("expected to reuse just the untouched file's two samples, got %d/%d", f.cache.hits, f.cache.count)
	}
	b.quickly()
	b.find()
	if len(b.r.Units) != 0 {
		t.Fatal("deep scan used outdated full hash")
	}
}

func TestIncrementalCannotAuthorizeCleanup(t *testing.T) {
	b := newBox(t)
	body := b.data(32)
	b.put("file.mp4", body, 0)
	b.put("copy.mp4", body, 5)
	b.find()
	b.find()
	if len(b.r.Units) != 1 {
		t.Fatal(b.show())
	}
	u := b.r.Units[0]
	body[1]++
	st, err := os.Stat(u.Path)
	must(t, err)
	must(t, os.WriteFile(u.Path, body, 0600))
	must(t, os.Chtimes(u.Path, time.Now(), st.ModTime()))
	b.refused("改动", Pick{u.ID, "path"})
	if openHashes(b.root, b.path("cache"), false) != nil {
		t.Fatal("would write inside project")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Find(ctx, b.root, b.o); err == nil {
		t.Fatal("ignored cancellation")
	}
}

func TestIncrementalBehindUsesLiveProtection(t *testing.T) {
	b := newBox(t)
	data := b.data(2 * kb)
	b.put("film/one.mp4", data, 0)
	copyPath := b.put("again/one.mp4", data, 5)
	b.put("again/more.mp4", b.data(3*kb), 5)
	b.settle()
	run := func(roots ...string) *Report {
		t.Helper()
		r, err := Behind(t.Context(), b.o, roots, nil)
		must(t, err)
		return r
	}
	other := long(t.TempDir())
	b.o.Paths.Cache = filepath.Join(short(t, other), "app-cache")
	run(b.root, other)
	if _, err := os.Stat(b.o.Paths.Cache); !os.IsNotExist(err) {
		t.Fatal("index written to another scanned project")
	}
	if got := cacheLocation(b.o.Paths.Cache); got != strings.ToLower(filepath.Join(other, "app-cache", cacheVersion)) {
		t.Fatalf("wrong location for missing cache directory: %q", got)
	}
	r := run(b.root)
	if len(r.Units) != 1 || r.Units[0].Path != copyPath {
		t.Fatalf("missing original candidate: %+v", r)
	}
	b.o.Config.Protect.Paths = []string{copyPath}
	b.put("new.txt", []byte("new file"), 6)
	if got := run(b.root); len(got.Units) != 0 || len(got.Review) != 0 || got.Files != r.Files+1 {
		t.Fatalf("missed new file or reused stale protection: %+v", got)
	}
}
