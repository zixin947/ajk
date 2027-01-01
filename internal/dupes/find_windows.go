package dupes

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"

	"golang.org/x/sys/windows"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/safety/check"
	"github.com/zixin947/ajk/internal/scan"
)

// Smaller things are not worth a decision.
const least = 10 << 20

// readers is how many files are read at once. More makes a disk with a moving
// head slower.
const readers = 4

func under(d, p string) bool { return p == d || strings.HasPrefix(p, d+`\`) }

// up visits the folders above p, without the root.
func (f *finder) up(p string, do func(string) bool) {
	for d := filepath.Dir(p); len(d) > len(f.lroot); d = filepath.Dir(d) {
		if !do(d) {
			return
		}
	}
}

func pool(ctx context.Context, n, k int, do func(int)) {
	var wg sync.WaitGroup
	var next atomic.Int64
	var broke atomic.Pointer[any]
	for range min(n, k) {
		wg.Go(func() {
			defer func() {
				if p := recover(); p != nil {
					broke.CompareAndSwap(nil, &p)
				}
			}()
			for ctx.Err() == nil && broke.Load() == nil {
				i := int(next.Add(1)) - 1
				if i >= n {
					return
				}
				do(i)
			}
		})
	}
	wg.Wait()
	// Only here somebody can deal with it.
	if p := broke.Load(); p != nil {
		panic(*p)
	}
}

type stoppable struct {
	ctx  context.Context
	r    io.Reader
	done func(int)
}

func (s stoppable) Read(p []byte) (int, error) {
	if err := s.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := s.r.Read(p)
	if s.done != nil {
		s.done(n)
	}
	return n, err
}

func sum(ctx context.Context, r io.Reader, done func(int)) (string, error) {
	s := sha256.New()
	buf := hashBuffers.Get().(*[]byte)
	defer hashBuffers.Put(buf)
	_, err := io.CopyBuffer(s, stoppable{ctx, r, done}, *buf)
	return hex.EncodeToString(s.Sum(nil)), err
}

var hashBuffers = sync.Pool{New: func() any {
	buf := make([]byte, 128<<10)
	return &buf
}}

// digest reads a file, or its first n bytes. It has to be as large as listed
// and have one name only: another name of the same file is no copy.
func (f *finder) digest(x *file, n int64, done func(int)) (string, error) {
	return measure(f.ctx, nil, x, n, done)
}

// Only the scan callers opt into reuse. In particular cleaning.same and
// cleaning.contents always read both sides again, even with a warm cache.
func measure(ctx context.Context, cache *hashCache, x *file, n int64, done func(int)) (string, error) {
	return fingerprint(ctx, cache, x, fmt.Sprintf("sha256:%d", n), done, func(o *os.File) (string, error) {
		var r io.Reader = o
		if n > 0 {
			r = io.LimitReader(o, n)
		}
		return sum(ctx, r, done)
	})
}

func fingerprint(ctx context.Context, cache *hashCache, x *file, kind string, done func(int), read func(*os.File) (string, error)) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	o, err := os.Open(x.path)
	if err != nil {
		return "", err
	}
	defer o.Close()
	before, err := stateOf(o)
	if err != nil || before.links != 1 || before.size != x.size {
		return "", errors.New("changed")
	}
	st, e := o.Stat()
	if e != nil || !st.Mode().IsRegular() || distant(st) || st.ModTime().UnixNano() != x.mod {
		return "", errors.New("changed")
	}
	key := cache.key(x, before, kind)
	h := cache.get(key, 1)
	if h == "" {
		h, err = read(o)
		if err != nil {
			return "", err
		}
	} else if done != nil {
		done(int(x.size))
	}
	if after, e := stateOf(o); e != nil || before != after {
		return "", errors.New("changed")
	}
	cache.put(key, h)
	return h, nil
}

// private are folders a program keeps for itself: trash, version control, sync
// and other caches. Their content comes and goes without the user.
func private(name string) bool {
	return strings.ContainsAny(name[:1], ".$#@~") || check.Synced(name)
}

// skip is true for what can neither go nor be the reason for it.
func (f *finder) skip(p string) bool {
	r := f.known[p]
	f.up(p, func(d string) bool {
		r = r || f.known[d] || f.concealed[d] || private(filepath.Base(d))
		return !r
	})
	return r
}

// cleaned says that another rule may remove it.
func (f *finder) cleaned(p string) bool {
	r := f.known[p]
	f.up(p, func(d string) bool { r = r || f.known[d]; return !r })
	return r
}

// others lists what the usual rules find in a folder. A copy in there may be
// cleaned as well, so it must never be the reason to let another one go.
func others(home string, cfg appdir.Config, root string) (map[string]bool, []string, error) {
	r := scan.RunWithDiscovery(home, cfg, []string{root}, true)
	if len(r.Roots) == 0 || !r.ReadableRoot {
		return nil, nil, errors.New("AJK 不能扫描这个文件夹")
	}
	return paths(r.Items), r.Warnings, nil
}

func paths(items []scan.Item) map[string]bool {
	known := map[string]bool{}
	for _, i := range items {
		known[strings.ToLower(long(filepath.Clean(i.Path)))] = true
	}
	return known
}

// distant says that a file is only listed here and kept somewhere else.
func distant(i fs.FileInfo) bool {
	at, ok := i.Sys().(*syscall.Win32FileAttributeData)
	return !ok || at.FileAttributes&(windows.FILE_ATTRIBUTE_OFFLINE|windows.FILE_ATTRIBUTE_RECALL_ON_OPEN|windows.FILE_ATTRIBUTE_RECALL_ON_DATA_ACCESS) != 0
}

// Find compares everything in root by content. It only reads.
func Find(ctx context.Context, root string, o Options) (*Report, error) {
	f, err := survey(ctx, root, o)
	if err != nil {
		return nil, err
	}
	f.cache = openHashes(f.root, o.Paths.Cache, false)
	class := f.read()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f.o.Progress("compare", 0, 0)
	units, gone := f.pick(class)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f.o.Progress("mentions", 0, 0)
	f.mentions(units)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f.cache.save()
	f.cache = nil
	return f.report(units, f.places(gone)), nil
}

func (f *finder) report(units []*Unit, places []Place) *Report {
	for _, u := range units {
		u.f = f
	}
	return &Report{Root: f.root, Bytes: f.total, Files: len(f.files), Units: units, Places: places, Warnings: append([]string{}, f.warnings...)}
}

// Whereabouts says where a folder really is, or why it may not be looked at.
func Whereabouts(home, root string) (string, error) {
	real, err := scan.ValidateRoot(home, root)
	if err != nil {
		return "", fmt.Errorf("不能检查这个文件夹: %w", err)
	}
	if agents(home, real) {
		return "", errors.New("Agent 数据目录")
	}
	return long(real), nil
}

// survey lists the files and what may not be touched. Nothing is read yet.
func survey(ctx context.Context, root string, o Options) (*finder, error) {
	real, err := Whereabouts(o.Home, root)
	if err != nil {
		return nil, err
	}
	if o.least == 0 {
		o.least = least
	}
	if o.Progress == nil {
		o.Progress = func(string, int64, int64) {}
	}
	f := &finder{ctx: ctx, o: o, root: real, byLow: map[string]*file{}, real: map[string]string{}, linked: map[string]bool{}, concealed: map[string]bool{}, badDir: map[string]bool{}, born: map[string]int64{}}
	f.lroot = strings.ToLower(f.root)
	o.Progress("walk", 0, 0)
	if o.given || o.quick {
		f.known = paths(o.known)
	} else if f.known, f.warnings, err = others(o.Home, o.Config, f.root); err != nil {
		return nil, err
	}
	if err := f.walk(); err != nil {
		return nil, err
	}
	f.tracked()
	return f, ctx.Err()
}

func (f *finder) walk() error {
	add := func(p string, d fs.DirEntry, err error) error {
		if e := f.ctx.Err(); e != nil {
			return e
		}
		low := strings.ToLower(p)
		if err != nil {
			if p == f.root {
				return fmt.Errorf("读不出这个文件夹: %w", err)
			}
			f.badDir[low] = true
			return nil
		}
		if n := d.Name(); p != f.root && (strings.HasSuffix(n, ".") || strings.HasSuffix(n, " ")) || f.real[low] != "" {
			// Windows opens another file under such a name, or two share a key.
			f.badDir[filepath.Dir(low)] = true
			if o := f.byLow[low]; o != nil {
				o.bad = true
			}
			if d.IsDir() {
				f.badDir[low] = true
				return filepath.SkipDir
			}
			return nil
		}
		f.real[low] = p
		if d.Name() == ".git" {
			f.repos = append(f.repos, filepath.Dir(p))
		}
		i, err := d.Info()
		if err != nil {
			f.badDir[filepath.Dir(low)] = true
			return nil
		}
		at, ok := i.Sys().(*syscall.Win32FileAttributeData)
		created, attributes := int64(0), uint32(0)
		if ok {
			created, attributes = at.CreationTime.Nanoseconds(), at.FileAttributes
		}
		if d.IsDir() {
			f.born[low] = created
			f.concealed[low] = p != f.root && attributes&(windows.FILE_ATTRIBUTE_HIDDEN|windows.FILE_ATTRIBUTE_SYSTEM) != 0
			return nil
		}
		if !d.Type().IsRegular() {
			if t, err := os.Readlink(p); err == nil {
				if !filepath.IsAbs(t) {
					t = filepath.Join(filepath.Dir(p), t)
				}
				f.linked[strings.ToLower(filepath.Clean(long(t)))] = true
			}
			f.badDir[filepath.Dir(low)] = true
			return nil
		}
		x := &file{path: p, low: low, size: i.Size(), mod: i.ModTime().UnixNano(), created: created}
		// Content that is not on this disk must not be fetched to look at it.
		x.bad = distant(i)
		f.files = append(f.files, x)
		if f.o.quick && len(f.files) > crowd {
			return errCrowd
		}
		f.byLow[low] = x
		f.total += x.size
		return nil
	}
	if err := filepath.WalkDir(f.root, add); err != nil {
		return err
	}
	for _, x := range f.files {
		// A copy may keep the times of its files, but its folder is new.
		x.raw = x.created
		f.up(x.low, func(d string) bool { x.created = max(x.created, f.born[d]); return true })
		if strings.HasSuffix(x.low, ".pyc") {
			d := filepath.Dir(x.low)
			stem, _, _ := strings.Cut(filepath.Base(x.low), ".")
			x.pyc = filepath.Base(d) == "__pycache__" && f.byLow[filepath.Dir(d)+`\`+stem+".py"] != nil
		}
		switch filepath.Ext(x.low) {
		case ".zip", ".rar":
			if !x.bad && !f.volume(x.low) && x.size >= min(f.o.least, 1<<20) {
				x.arc = &archive{f: x}
				f.archives = append(f.archives, x.arc)
			}
		}
	}
	return nil
}

// read fingerprints whatever could have a twin, by content.
func (f *finder) read() map[string][]*holder {
	sizes, packed := map[int64]int{}, map[int64]bool{}
	for _, x := range f.files {
		sizes[x.size]++
	}
	pool(f.ctx, len(f.files), readers, func(i int) {
		if x := f.files[i]; x.size == 0 && !x.bad {
			s, err := look(x.path)
			x.bad = err != nil || s.size != 0
		}
	})
	var total, done atomic.Int64
	for _, a := range f.archives {
		total.Add(a.f.size)
	}
	f.o.Progress("archives", 0, total.Load())
	pool(f.ctx, len(f.archives), readers, func(i int) {
		a := f.archives[i]
		m, strict, err := f.scanMembers(a, func(n int64) bool { return sizes[n] > 0 })
		s, e := look(a.f.path)
		a.broken = err != nil || len(m) == 0 || e != nil || s.links != 1 || s.size != a.f.size
		a.m, a.strict = m, strict
		f.o.Progress("archives", done.Add(a.f.size), total.Load())
	})
	for _, a := range f.archives {
		if !a.broken {
			for _, m := range a.m {
				packed[m.size] = true
			}
		}
	}
	// A large file is first compared by its beginning.
	var some, all []*file
	for _, x := range f.files {
		if x.bad || x.size == 0 || sizes[x.size] < 2 && !packed[x.size] {
			continue
		}
		if x.size > 8<<20 && !packed[x.size] {
			some = append(some, x)
		} else {
			all = append(all, x)
		}
	}
	head := make([]string, len(some))
	pool(f.ctx, len(some), readers, func(i int) {
		if h, err := measure(f.ctx, f.cache, some[i], 1<<20, nil); err == nil {
			head[i] = fmt.Sprint(some[i].size, h)
		}
	})
	heads := map[string]int{}
	for _, h := range head {
		heads[h]++
	}
	for i, h := range head {
		if h == "" {
			some[i].bad = true
		} else if heads[h] > 1 {
			all = append(all, some[i])
		}
	}
	total.Store(0)
	done.Store(0)
	for _, x := range all {
		total.Add(x.size)
	}
	f.o.Progress("read", 0, total.Load())
	pool(f.ctx, len(all), readers, func(i int) {
		h, err := measure(f.ctx, f.cache, all[i], 0, func(n int) { f.o.Progress("read", done.Add(int64(n)), total.Load()) })
		all[i].h, all[i].bad = h, err != nil
		if err != nil {
			all[i].h = ""
		}
	})
	// Of identical archives only one speaks for what is inside.
	same := map[string]*archive{}
	for _, a := range f.archives {
		if a.broken || a.f.bad {
			continue
		}
		if a.f.h == "" {
			a.active = true
		} else if o := same[a.f.h]; o == nil || a.f.created < o.f.created {
			if o != nil {
				o.active = false
			}
			same[a.f.h], a.active = a, true
		}
	}
	class := map[string][]*holder{}
	for _, x := range f.files {
		if x.h != "" && !x.bad && !f.skip(x.low) {
			class[x.h] = append(class[x.h], &holder{f: x})
		}
	}
	for _, a := range f.archives {
		if a.active && !f.skip(a.f.low) {
			seen := map[string]bool{}
			for _, m := range a.m {
				if m.h != "" && !seen[m.h] {
					seen[m.h] = true
					class[m.h] = append(class[m.h], &holder{f: a.f, a: a})
				}
			}
		}
	}
	return class
}
