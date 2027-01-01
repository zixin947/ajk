package dupes

import (
	"archive/zip"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/zixin947/ajk/internal/leftover"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/trash"
)

// Name, size and samples narrow down candidates. Only those which might
// actually be offered need full verification. Clean always reads both sides.
const (
	sampled    = 1 << 20
	sample     = 64 << 10
	sampleTime = 20 * time.Second
)

// A folder with more files is left to the deep check.
var crowd = 400_000

var errCrowd = errors.New("文件太多，请用深入检查单独看")

// Seen is what the model says about a folder. leftover.View has it.
type Seen interface {
	// Find may list something and still have an error, about the rest.
	Find(ctx context.Context, root string, skip func(path string) bool) ([]leftover.Leaf, error)
	CheckCopies(ctx context.Context, root string, paths []string) (map[string]leftover.CopyBlock, error)
	// Deaf is an error if something was said about root that nobody heard.
	Deaf(root string) error
	Named(path string) []string
	// Promised says that somebody said so.
	Promised(path string) bool
	// Shown says that the user or an agent told the other of it.
	Shown(path string) bool
}

// Quick lists what agents left behind in root and what looks like a copy.
// known is what the scan just found, and seen what the sessions say.
func Quick(ctx context.Context, root string, o Options, known []scan.Item, seen Seen) (_ *Report, err error) {
	defer leftover.Caught(&err)
	o.quick, o.known = true, known
	f, err := survey(ctx, root, o)
	if err != nil {
		return nil, err
	}
	f.cache = openHashes(f.root, o.Paths.Cache, true)
	class := f.guess()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	all, _ := f.pick(class)
	units := []*Unit{}
	for _, u := range all {
		// What takes a decision waits for the deep check.
		if !u.Choice {
			units = append(units, u)
		}
	}
	back, err := f.returned()
	if err != nil {
		return nil, err
	}
	units = slices.DeleteFunc(units, func(u *Unit) bool {
		return slices.ContainsFunc(back, func(k string) bool { return under(k, u.low) || under(u.low, k) })
	})
	var reviews []leftover.Review
	if seen != nil {
		units = slices.DeleteFunc(units, func(u *Unit) bool {
			return wanted(seen, u.Path, u.Keep)
		})
		if len(units) > 0 {
			paths := make([]string, len(units))
			for i, u := range units {
				paths[i] = u.Path
			}
			blocked, err := seen.CheckCopies(ctx, f.root, paths)
			if err != nil {
				f.warnings = append(f.warnings, err.Error())
			}
			units = slices.DeleteFunc(units, func(u *Unit) bool { return blocked[u.Path] != 0 })
		}
	}
	// Keep this budget independent of optional read-only comparisons. Each
	// archive member and its on-disk counterpart count separately.
	proof := f.verifier()
	proof.files = maxDigests
	units = slices.DeleteFunc(units, func(u *Unit) bool { return !proof.proven(u) })
	if proof.limited {
		f.warnings = append(f.warnings, "部分副本超出内容核对上限，未列为清理候选，请用深入检查："+f.root)
	}
	if seen != nil {
		leaves, reserved, err := f.idle(seen)
		if err != nil {
			f.warnings = append(f.warnings, err.Error())
		}
		units = f.join(units, leaves)
		units = slices.DeleteFunc(units, f.stuck)
		if c, ok := seen.(*careful); ok && err == nil && len(strangers(c.o, root, c.items, c.View)) == 0 {
			reviews = f.review(c.View, units, reserved)
		}
		for _, u := range units {
			names := seen.Named(u.Path)
			u.Mentioned, u.Mentions = len(names), names[:min(len(names), shown)]
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	slices.SortFunc(units, func(a, b *Unit) int { return cmp.Or(cmp.Compare(b.Bytes, a.Bytes), cmp.Compare(a.Path, b.Path)) })
	r := f.report(units, []Place{})
	f.cache.save()
	f.cache = nil
	r.Review = reviews
	for _, u := range units {
		u.Root = f.root
	}
	// Clean asks again what other rules find, and compares real content.
	f.o.known, f.known = nil, nil
	for _, a := range f.archives {
		for i := range a.m {
			a.m[i].h = ""
		}
	}
	return r, nil
}

// stuck says that Clean would refuse a unit every time: the recycle bin cannot
// take it, or it would free nothing, since a file in it has a second name. A
// copy may not hold more than the other one either.
func (f *finder) stuck(u *Unit) bool {
	if trash.Never(u.Path) {
		return true
	}
	var found atomic.Bool
	files := f.at(u.low)
	pool(f.ctx, len(files), readers, func(i int) {
		if found.Load() {
			return
		}
		s, err := look(files[i].path)
		if err == nil && s.links != 1 || u.Why != Left && hidden(files[i].path) {
			found.Store(true)
		}
	})
	return found.Load()
}

// Join puts the reports on several folders into one.
func Join(reports ...*Report) *Report {
	all := &Report{Units: []*Unit{}, Places: []Place{}, Warnings: []string{}}
	for _, r := range reports {
		all.Bytes += r.Bytes
		all.Files += r.Files
		all.Units = append(all.Units, r.Units...)
		all.Review = append(all.Review, r.Review...)
		all.Warnings = append(all.Warnings, r.Warnings...)
	}
	return all
}

// open says that a whole place may go: no other rule, git or link has a part
// in it, and all of it could be listed.
func (f *finder) open(low string) bool {
	if f.real[low] == "" || f.skip(low) || f.protected(low) {
		return false
	}
	for k := range f.known {
		if under(low, k) {
			return false
		}
	}
	for d, bad := range f.badDir {
		if bad && (under(low, d) || under(d, low)) {
			return false
		}
	}
	for t := range f.linked {
		if under(low, t) || under(t, low) {
			return false
		}
	}
	for d, on := range f.concealed {
		if on && under(low, d) {
			return false
		}
	}
	list := f.at(low)
	return len(list) > 0 && !slices.ContainsFunc(list, func(x *file) bool { return x.held || x.bad })
}

// wanted says that somebody wants the copy that would go. Of two, the one that
// was handed over is not the copy.
func wanted(seen Seen, path, keep string) bool {
	return seen.Promised(path) || seen.Shown(path) && !seen.Shown(keep)
}

// idle lists what the model takes for a leftover and nothing here speaks against.
func (f *finder) idle(seen Seen) ([]leftover.Leaf, []string, error) {
	kept, err := f.bound()
	if err != nil {
		return nil, nil, err
	}
	back, err := f.returned()
	if err != nil {
		return nil, nil, err
	}
	kept = append(kept, back...)
	leaves, err := seen.Find(f.ctx, f.root, func(p string) bool {
		low := strings.ToLower(p)
		return !f.open(low) || slices.ContainsFunc(kept, func(k string) bool { return under(k, low) || under(low, k) })
	})
	return leaves, kept, err
}

// Review files individually. A report-only agent-file may supply more
// context here, but must remain protected from the normal picker.
func (f *finder) review(v *leftover.View, units []*Unit, reserved []string) []leftover.Review {
	check := *f
	check.known = map[string]bool{}
	for _, i := range f.o.known {
		if i.Kind != scan.AgentFile {
			check.known[strings.ToLower(long(filepath.Clean(i.Path)))] = true
		}
	}
	for _, u := range units {
		check.known[u.low] = true
		if u.keepLow != "" {
			check.known[u.keepLow] = true
		}
	}
	for _, p := range reserved {
		check.known[p] = true
	}
	protected := f.reviewProtection()
	reviews := v.Reviews(f.ctx, f.root, func(p string) bool {
		low := strings.ToLower(p)
		x := f.byLow[low]
		return x == nil || x.held || x.bad || check.skip(low) || protected(x.path)
	})
	reviews = append(reviews, check.contentReviews(f.ctx, v, reviews, protected)...)
	slices.SortFunc(reviews, func(a, b leftover.Review) int {
		return cmp.Or(cmp.Compare(b.Bytes, a.Bytes), strings.Compare(a.Path, b.Path), slices.Compare(a.Names, b.Names))
	})
	return reviews
}

func (f *finder) reviewProtection() func(string) bool {
	p := f.o.Config.Protect
	if f.o.Paths.State != "" {
		p.Paths = append(slices.Clone(p.Paths), f.o.Paths.Config, f.o.Paths.State)
	}
	return scan.ReviewProtection(p, f.root)
}

// at lists the files of a place, or the file itself.
func (f *finder) at(low string) []*file {
	if x := f.byLow[low]; x != nil {
		return []*file{x}
	}
	return f.inDir(low)
}

// join adds the leftovers to the copies. A thing is listed once, and what one
// of them relies on is not offered by the other.
func (f *finder) join(units []*Unit, leaves []leftover.Leaf) []*Unit {
	for _, l := range leaves {
		low := strings.ToLower(l.Path)
		// The model saw it at another moment. Both have to have seen the same.
		var bytes int64
		list := f.at(low)
		for _, x := range list {
			bytes += x.size
		}
		if len(list) != l.Files || bytes != l.Bytes {
			continue
		}
		if slices.ContainsFunc(units, func(u *Unit) bool {
			return u.Why != Left && (under(u.low, low) || !under(low, u.low) && (under(low, u.keepLow) || under(u.keepLow, low)))
		}) {
			continue
		}
		// It goes as a whole, with the copies inside.
		units = slices.DeleteFunc(units, func(u *Unit) bool { return under(low, u.low) })
		kind := "file"
		if l.Dir {
			kind = "dir"
		} else if f.byLow[low].arc != nil {
			kind = "archive"
		}
		h := sha256.Sum256([]byte(f.real[low] + "\x00" + Left))
		u := &Unit{ID: hex.EncodeToString(h[:8]), Path: f.real[low], low: low, Kind: kind, Why: Left, Bytes: l.Bytes, Files: l.Files, Signs: l.Signs, Days: l.Days, Rested: l.Rested}
		if !l.Since.IsZero() {
			u.Since = &l.Since
		}
		units = append(units, u)
	}
	return units
}

// guess stands in for read: it gives each file a mark that others of the same
// content share, and some others may.
func (f *finder) guess() map[string][]*holder {
	sizes, packed := map[int64]int{}, map[string]bool{}
	for _, x := range f.files {
		sizes[x.size]++
	}
	pool(f.ctx, len(f.archives), readers, func(i int) {
		a := f.archives[i]
		m, err := index(a.f.path)
		a.broken = err != nil || len(m) == 0
		a.m = m
		a.strict = !a.broken // proven looks closer at those that are listed
	})
	for _, a := range f.archives {
		if !a.broken {
			for _, m := range a.m {
				packed[called(m.size, entry(m.name))] = true
			}
		}
	}
	var large []*file
	for _, x := range f.files {
		switch {
		case x.bad || x.size == 0 || sizes[x.size] < 2 && !packed[called(x.size, x.low)]:
		case x.size < sampled:
			x.h = "name " + called(x.size, x.low)
		case sizes[x.size] < 2:
			x.h = "alone " + x.low
		default:
			large = append(large, x)
		}
	}
	f.sample(large)
	// An archive names its members, and a file of that name and size is taken
	// for one. The rest of the path decides between several.
	named := map[string][]*file{}
	for _, x := range f.files {
		if x.h != "" && !x.bad {
			k := called(x.size, x.low)
			named[k] = append(named[k], x)
		}
	}
	class := map[string][]*holder{}
	for _, x := range f.files {
		if x.h != "" && !x.bad && !f.skip(x.low) {
			class[x.h] = append(class[x.h], &holder{f: x})
		}
	}
	for _, a := range f.archives {
		if a.broken || a.f.bad {
			continue
		}
		a.active = true
		seen := map[string]bool{}
		for i := range a.m {
			m := &a.m[i]
			if m.size == 0 {
				continue
			}
			in := entry(m.name)
			best := 0
			m.h = fmt.Sprint("member ", m.size, " ", in)
			for _, x := range named[called(m.size, in)] {
				if n := alike(x.low, in); n > best {
					best, m.h = n, x.h
				}
			}
			if !seen[m.h] && !f.skip(a.f.low) {
				seen[m.h] = true
				class[m.h] = append(class[m.h], &holder{f: a.f, a: a})
			}
		}
	}
	return class
}

// alike counts the names two paths have in common at the end.
func alike(a, b string) int {
	n := 0
	for a != "" && b != "" {
		x, y := filepath.Base(a), filepath.Base(b)
		if x != y || x == "." || x == `\` {
			break
		}
		n++
		a, b = strings.TrimSuffix(strings.TrimSuffix(a, x), `\`), strings.TrimSuffix(strings.TrimSuffix(b, y), `\`)
	}
	return n
}

// called is what a file and an entry of an archive have in common.
func called(size int64, low string) string { return fmt.Sprint(size, " ", filepath.Base(low)) }

// sample marks large files of the same size. Most differ in the middle, and
// only those that do not are read in two more places.
func (f *finder) sample(large []*file) {
	slices.SortFunc(large, func(a, b *file) int { return cmp.Or(cmp.Compare(b.size, a.size), cmp.Compare(a.low, b.low)) })
	end := time.Now().Add(sampleTime)
	var late atomic.Bool
	round := func(list []*file, kind string, at func(size int64) []int64) {
		pool(f.ctx, len(list), readers, func(i int) {
			x := list[i]
			if time.Now().After(end) {
				late.Store(true)
				x.h = ""
				return
			}
			h, err := fingerprint(f.ctx, f.cache, x, kind, nil, func(o *os.File) (string, error) {
				return taste(o, at(x.size))
			})
			if err != nil {
				x.bad = true
				return
			}
			x.h += fmt.Sprint(" taste ", x.size, " ", h)
		})
	}
	round(large, "middle", func(size int64) []int64 { return []int64{size/2 - sample/2} })
	same := map[string]int{}
	for _, x := range large {
		same[x.h]++
	}
	large = slices.DeleteFunc(large, func(x *file) bool { return x.h == "" || x.bad || same[x.h] < 2 })
	round(large, "ends", func(size int64) []int64 { return []int64{0, size - sample} })
	if late.Load() {
		f.warnings = append(f.warnings, "大文件太多，有些没有比较: "+f.root)
	}
}

// taste reads some places of a large file.
func taste(o *os.File, places []int64) (string, error) {
	s := sha256.New()
	block := hashBuffers.Get().(*[]byte)
	defer hashBuffers.Put(block)
	buf := (*block)[:sample]
	for _, at := range places {
		if _, err := o.ReadAt(buf, at); err != nil {
			return "", err
		}
		s.Write(buf)
	}
	return hex.EncodeToString(s.Sum(nil)), nil
}

// index lists an archive without unpacking anything.
func index(p string) (out []member, err error) {
	names := map[string]bool{}
	add := func(name string, size int64) {
		k := entry(name)
		if names[k] {
			err = fmt.Errorf("two entries named %s", name)
		}
		names[k] = true
		out = append(out, member{name: name, size: size})
	}
	if strings.EqualFold(filepath.Ext(p), ".rar") {
		if e := accountedRAR(p, add); e != nil {
			return nil, e
		}
		return out, err
	}
	z, e := zip.OpenReader(p)
	if e != nil {
		return nil, e
	}
	defer z.Close()
	for _, f := range z.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if f.UncompressedSize64 > 1<<50 {
			return nil, errors.New("an entry of unlikely size")
		}
		add(f.Name, int64(f.UncompressedSize64))
	}
	return out, err
}
