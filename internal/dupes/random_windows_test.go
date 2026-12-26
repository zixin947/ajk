package dupes

import (
	"bytes"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/testenv"
)

// TestRandomFolders lets copies go in folders made at random, and looks whether
// everything can still be found. AJK_DUPES_SEEDS makes it more than the usual
// 60, or others: "500", or "500-999".
func TestRandomFolders(t *testing.T) {
	testenv.Home(t)
	from, to := 0, 59
	if s := os.Getenv("AJK_DUPES_SEEDS"); s != "" {
		a, z, both := strings.Cut(s, "-")
		first, err := strconv.Atoi(a)
		must(t, err)
		if from, to = first, first; both {
			to, err = strconv.Atoi(z)
			must(t, err)
		} else {
			from, to = 0, first-1
		}
	}
	old := recycle
	recycle = remove
	t.Cleanup(func() { recycle = old })
	for _, quick := range []bool{false, true} {
		var units, choices, went, folders atomic.Int64
		t.Run(map[bool]string{false: "seeds", true: "quick"}[quick], func(t *testing.T) {
			for seed := from; seed <= to; seed++ {
				t.Run(fmt.Sprint(seed), func(t *testing.T) {
					t.Parallel()
					b := bare(t, t.TempDir(), t.TempDir())
					b.o.least, b.o.quick = 1000, quick
					n, c, w := randomFolder(b, rand.New(rand.NewPCG(uint64(seed), 7)))
					units.Add(int64(n))
					choices.Add(int64(c))
					went.Add(int64(w))
					if w > 0 {
						folders.Add(1)
					}
				})
			}
		})
		t.Logf("quick %v: %d folders, in %d of them something went: %d of %d units, %d were a choice", quick, to-from+1, folders.Load(), went.Load(), units.Load(), choices.Load())
		if int(folders.Load())*map[bool]int{false: 4, true: 12}[quick] < to-from {
			t.Error("too few folders have a copy to tell anything")
		}
	}
}

func randomFolder(b *box, r *rand.Rand) (units, choices, went int) {
	t := b.t
	some := func(low, high int) int { return low + r.IntN(high-low+1) }
	chance := func(p float64) bool { return r.Float64() < p }
	one := func(list []string) string { return list[r.IntN(len(list))] }

	pool := [][]byte{nil}
	for range some(3, 9) {
		pool = append(pool, noise(fmt.Sprint(r.Uint64()), []int{3000, 3000, 5000, 9000}[r.IntN(4)]))
	}
	dirs := []string{"."}
	for range some(2, 6) {
		var d []string
		for range some(1, 3) {
			d = append(d, one([]string{"a", "b", "history", "bin", "参考", "tmp"}))
		}
		dirs = append(dirs, strings.Join(d, "/"))
	}
	arrive := func(p string) { stamp(t, p, b.when(some(0, 5)), time.Time{}) }
	put := func(dir, name string, content []byte) {
		p := b.path(dir + "/" + name)
		// Another file or folder may be in the way.
		if i, err := os.Stat(p); err == nil && i.IsDir() || os.MkdirAll(filepath.Dir(p), 0700) != nil {
			return
		}
		must(t, os.WriteFile(p, content, 0600))
		arrive(p)
	}
	// files visits what is below a folder.
	files := func(dir string, do func(path, rel string, content []byte)) {
		must(t, filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			c, err := os.ReadFile(p)
			if err == nil {
				rel, _ := filepath.Rel(dir, p)
				do(p, rel, c)
			}
			return err
		}))
	}
	isDir := func(p string) bool { i, err := os.Stat(p); return err == nil && i.IsDir() }

	for range some(4, 16) {
		put(one(dirs), fmt.Sprintf("n%d%s", some(0, 6), one([]string{".mp4", ".png", ".dll", ".txt", ".json", ""})), pool[r.IntN(len(pool))])
	}
	for range some(0, 3) {
		src, dst := b.path(one(dirs)), b.path(fmt.Sprintf("copy%d", some(0, 3)))
		if src != b.root && isDir(src) && !exists(dst) {
			must(t, os.CopyFS(dst, os.DirFS(src)))
			files(dst, func(p, _ string, _ []byte) { arrive(p) })
		}
	}
	for i := range some(0, 3) {
		src := b.path(one(dirs))
		if !isDir(src) {
			continue
		}
		var parts []part
		files(src, func(_, rel string, c []byte) {
			if chance(.92) {
				parts = append(parts, part{filepath.ToSlash(rel), c})
			}
		})
		form := stored
		if chance(.3) {
			form = packed
		}
		z := form(t, parts...)
		if chance(.15) && len(z) > 900 {
			z[400] ^= 1
		}
		put(one(dirs), fmt.Sprintf("z%d.zip", i), z)
		if chance(.3) {
			put(one(dirs), fmt.Sprintf("z%d-2.zip", i), z)
		}
	}
	var known []string
	if chance(.4) {
		if d := one(dirs[1:]); isDir(b.path(d)) {
			b.knows(d)
			known = append(known, b.path(d))
		}
	}
	if chance(.6) {
		// Work was done here, so the times of arrival can be told.
		files(b.root, func(p, _ string, _ []byte) {
			s, err := os.Stat(p)
			must(t, err)
			at := s.Sys().(*syscall.Win32FileAttributeData).CreationTime.Nanoseconds()
			stamp(t, p, time.Time{}, time.Unix(0, at))
		})
	}
	if chance(.7) {
		b.settle()
	}

	report, err := Find(t.Context(), b.root, b.o)
	if b.o.quick {
		report, err = Quick(t.Context(), b.root, b.o, b.o.known, nil)
	}
	must(t, err)
	b.r = report
	// What AJK cleans anyway may go too, so what only lies there does not count.
	before := contents(t, b.root, known...)
	var picks []Pick
	for _, u := range report.Units {
		if !b.o.quick { // it only looks the same
			mirrors(b, u)
		}
		p := Pick{u.ID, "path"}
		if u.Choice {
			choices++
			if u.Alt && chance(.5) {
				p.Side = "keep"
			}
		}
		picks = append(picks, p)
	}
	if len(picks) == 0 {
		return
	}
	var let []string // copies that were named to stay and went by choice
	for n, res := range b.clean(picks...) {
		u := report.Units[n]
		path := u.Path
		if picks[n].Side == "keep" {
			path = u.Keep
		}
		if res.Error == "" {
			went++
			gone(t, path)
			if path == u.Keep {
				let = append(let, path)
			}
			continue
		}
		if b.o.quick {
			continue // the content told them apart, so it stayed
		}
		needed := false
		for _, l := range let {
			needed = needed || under(l, u.Keep) || under(u.Keep, l)
		}
		if !needed || res.Error != errStays.Error() {
			t.Errorf("%s stays: %s%s", b.rel(path), res.Error, b.show())
		}
	}
	covers(t, before, contents(t, b.root, known...))
	if t.Failed() {
		t.Log(b.show())
	}
	return len(picks), choices, went
}

// mirrors checks that the copy to keep has every file of a folder in its place.
func mirrors(b *box, u *Unit) {
	b.t.Helper()
	if u.Kind != "dir" {
		return
	}
	var inside []part
	if i, err := os.Stat(u.Keep); err != nil {
		b.t.Fatal(err)
	} else if !i.IsDir() {
		z, err := os.ReadFile(u.Keep)
		must(b.t, err)
		inside, err = unzip(z)
		must(b.t, err)
	}
	must(b.t, filepath.WalkDir(u.Path, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		c, err := os.ReadFile(p)
		if err != nil || len(c) == 0 {
			return err
		}
		rel := strings.TrimPrefix(p, u.Path)
		found := false
		if inside == nil {
			o, err := os.ReadFile(u.Keep + rel)
			found = err == nil && bytes.Equal(o, c)
		}
		for _, m := range inside {
			found = found || strings.HasSuffix(strings.ToLower(`\`+filepath.FromSlash(m.name)), strings.ToLower(rel)) && bytes.Equal(m.content, c)
		}
		if !found {
			b.t.Errorf("%s has no %s", u.Keep, rel)
		}
		return nil
	}))
}
