package dupes

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/leftover"
	"github.com/zixin947/ajk/internal/scan"
)

func set(list string) map[string]bool {
	m := map[string]bool{}
	for _, e := range strings.Fields(list) {
		m[e] = true
	}
	return m
}

// alone are files that make sense by themselves. A picture, texture or model is
// used by its name from some other file, so one of them is never listed.
var alone = set(".mp4 .mov .avi .mkv .webm .wav .mp3 .flac .m4a .zip .rar .7z .iso .pdf")

// parts belong to a program. It works where it is, so its package goes.
var parts = set(".exe .dll .pyd .so .lib .jar .node .dylib .whl")

// brief says that a folder is not a place to keep things.
func (f *finder) brief(p string) bool { return f.named(p, leftover.ForNow) }

// aside says that a folder holds backups, or what is old.
func (f *finder) aside(p string) bool { return f.named(p, leftover.Bygone) }

func (f *finder) named(p string, so func(string) bool) bool {
	r := false
	f.up(p+`\x`, func(d string) bool {
		r = so(filepath.Base(d))
		return !r
	})
	return r
}

type tally struct {
	b, own, libs, dupe int64
	cnt                int
	no, some           bool
	n                  map[string]int
}

// since is when the side that stays arrived.
func (u *Unit) since() int64 {
	t := int64(0)
	for _, p := range u.pairs {
		t = max(t, p.in.created)
	}
	return t
}

// shared says that two folders are the same part of two versions of a thing,
// and belong to both.
func (f *finder) shared(a, b string) bool {
	return filepath.Base(a) == filepath.Base(b) && len(filepath.Dir(a)) > len(f.lroot) && len(filepath.Dir(b)) > len(f.lroot)
}

// inDir are the files below a folder. files is sorted by name.
func (f *finder) inDir(d string) []*file {
	i := sort.Search(len(f.files), func(i int) bool { return f.files[i].low >= d+`\` })
	j := i
	for j < len(f.files) && strings.HasPrefix(f.files[j].low, d+`\`) {
		j++
	}
	return f.files[i:j]
}

func (x *file) empty() bool { return x.size == 0 || x.pyc }

// protected says that the user or AJK itself keeps a path.
func (f *finder) protected(low string) bool {
	return kept(f.o, f.root, f.real[low])
}

func kept(o Options, root, path string) bool {
	item := scan.Item{Path: path, Project: scan.Project{Root: root}}
	return scan.Protected(o.Config.Protect, item) || o.Paths.State != "" && scan.Protected(appdir.Protection{Paths: []string{o.Paths.Config, o.Paths.State}}, item)
}

// pick decides what is listed, the largest first, and which copy stays.
func (s *finder) pick(class map[string][]*holder) (units []*Unit, gone map[*file]bool) {
	units, gone = []*Unit{}, map[*file]bool{}
	slices.SortFunc(s.files, func(a, b *file) int { return cmp.Compare(a.low, b.low) })
	inDir := s.inDir
	skipped := map[*file]bool{}
	for _, f := range s.files {
		skipped[f] = s.skip(f.low)
	}
	content := func(f *file) bool { return f != nil && !f.bad && f.h != "" && !skipped[f] }

	dirs := map[string]*tally{}
	program := map[string]bool{}
	at := func(d string) *tally {
		t := dirs[d]
		if t == nil {
			t = &tally{n: map[string]int{}}
			dirs[d] = t
		}
		return t
	}
	for _, f := range s.files {
		ext := filepath.Ext(f.low)
		if ext == ".exe" || ext == ".dll" {
			program[filepath.Dir(f.low)] = true
		}
		s.up(f.low, func(d string) bool {
			t := at(d)
			t.b += f.size
			t.cnt++
			if !skipped[f] {
				t.own += f.size
			}
			if parts[ext] {
				t.libs += f.size
			}
			t.some = t.some || !f.empty()
			t.no = t.no || f.bad || !f.empty() && !content(f) || skipped[f] && !f.pyc
			return true
		})
	}
	for d := range s.badDir {
		s.up(d+`\x`, func(d string) bool { at(d).no = true; return true })
	}
	for h, g := range class {
		for _, o := range g {
			s.up(o.f.low, func(d string) bool { at(d).n[h]++; return true })
		}
	}
	for _, f := range s.files {
		if content(f) {
			s.up(f.low, func(d string) bool {
				if len(class[f.h]) > dirs[d].n[f.h] {
					dirs[d].dupe += f.size
				}
				return true
			})
		}
	}
	// part says that a thing belongs to the folder it is in: beside a program,
	// or in a folder that is mostly a copy and still more than that.
	part := func(p string, size int64) bool {
		d := filepath.Dir(p)
		t := dirs[d]
		return len(d) > len(s.lroot) && (program[d] || t.own > size && t.dupe*2 >= t.own)
	}
	// Numbered files are read as a sequence, where every one is needed.
	numbered := regexp.MustCompile(`^(.*?)(\d+)$`)
	series := map[string]int{}
	inSeries := func(f *file) string {
		ext := filepath.Ext(f.low)
		if m := numbered.FindStringSubmatch(strings.TrimSuffix(filepath.Base(f.low), ext)); m != nil {
			return filepath.Dir(f.low) + `\` + m[1] + "#" + ext
		}
		return ""
	}
	for _, f := range s.files {
		if k := inSeries(f); k != "" {
			series[k]++
		}
	}
	// Moving a project gives every file a new time of arrival, in the order of
	// the copying. Only what came after work was done here has a real one.
	var native []int64
	for _, f := range s.files {
		if f.raw <= f.mod+2e9 && f.mod <= f.raw+2e9 {
			native = append(native, f.raw)
		}
	}
	sort.Slice(native, func(i, j int) bool { return native[i] < native[j] })
	told := func(t int64) bool { return len(native) >= 3 && native[2] < t }

	// order: 1 the other was here first, -1 it came later, 0 nobody can tell.
	order := func(ps []pair) int {
		first, later := true, true
		for _, p := range ps {
			// A file may be older than its folder, when it was moved there or
			// copied with its times. Then both have to tell the same.
			first = first && p.in.created < p.out.created-2e9 && p.in.raw < p.out.raw-2e9 && told(p.out.created)
			later = later && p.in.created > p.out.created+2e9 && p.in.raw > p.out.raw+2e9 && told(p.in.created)
		}
		switch {
		case first:
			return 1
		case later:
			return -1
		}
		return 0
	}
	kept := map[*file]bool{}
	closed := map[string]bool{} // folders that stay as they are
	for t := range s.linked {
		closed[t] = true
	}
	fixed := func(p string) bool {
		r := closed[p]
		s.up(p, func(d string) bool { r = r || closed[d]; return !r })
		return r
	}
	free := func(p string, dir bool) bool {
		if fixed(p) {
			return false
		}
		if !dir {
			return !kept[s.byLow[p]] && !gone[s.byLow[p]]
		}
		for c := range closed {
			if under(p, c) {
				return false
			}
		}
		for _, f := range inDir(p) {
			if kept[f] || gone[f] {
				return false
			}
		}
		return true
	}
	// plain says that nothing but the listed content goes with a thing, and
	// that neither git nor the user holds on to it.
	plain := func(p string, dir bool) bool {
		if s.protected(p) {
			return false
		}
		if !dir {
			return !s.byLow[p].held && !hidden(s.byLow[p].path)
		}
		ok := !slices.ContainsFunc(inDir(p), func(f *file) bool { return f.held })
		if !ok {
			return false
		}
		filepath.WalkDir(s.real[p], func(q string, d fs.DirEntry, e error) error {
			if ok = e == nil && !hidden(q); !ok {
				return filepath.SkipAll
			}
			return nil
		})
		return ok
	}
	entries := map[*archive]map[string]member{}
	for _, a := range s.archives {
		if !a.broken && !a.f.bad && !skipped[a.f] {
			entries[a] = map[string]member{}
			for _, m := range a.m {
				entries[a][entry(m.name)] = m
			}
		}
	}
	// mirror pairs a folder with another that has each of its files under the
	// same name and path. rest says that the other holds more.
	mirror := func(d, t string) (ps []pair, rest bool) {
		if d == t || under(d, t) {
			return nil, false
		}
		for _, f := range inDir(d) {
			if f.empty() {
				continue
			}
			o := s.byLow[t+strings.TrimPrefix(f.low, d)]
			if !content(o) || o.h != f.h || gone[o] || under(d, o.low) {
				return nil, false
			}
			ps = append(ps, pair{f, o})
		}
		if t == s.lroot {
			return ps, true
		}
		n := 0
		for _, f := range inDir(t) {
			if !f.empty() || f.bad {
				n++
			}
		}
		return ps, n != len(ps) || dirs[t].no
	}
	// packed says that an archive has every file of a folder below prefix.
	packed := func(d string, a *archive, prefix string) (ok, rest bool) {
		n := 0
		for _, f := range inDir(d) {
			if f.empty() {
				continue
			}
			m, has := entries[a][prefix+strings.TrimPrefix(f.low, d+`\`)]
			if !has || m.h == "" || m.h != f.h {
				return false, false
			}
			n++
		}
		for _, m := range a.m {
			if m.size > 0 {
				n--
			}
		}
		return true, n != 0
	}
	// unpacked finds the folder all files of an archive were unpacked to, the
	// first to arrive if there are several.
	unpacked := func(a *archive) (base string, ps []pair) {
		var big *member
		for i := range a.m {
			if m := &a.m[i]; big == nil || m.size > big.size {
				big = m
			}
		}
		if big == nil || big.size == 0 || big.h == "" {
			return "", nil
		}
		for _, o := range class[big.h] {
			b, ok := strings.CutSuffix(o.f.low, `\`+entry(big.name))
			if o.a != nil || !ok || s.skip(b+`\x`) {
				continue
			}
			var here []pair
			good := true
			for _, m := range a.m {
				if m.size == 0 {
					continue
				}
				f := s.byLow[b+`\`+entry(m.name)]
				if good = f != nil && !f.bad && f.h == m.h && m.h != "" && !s.cleaned(f.low) && !gone[f] && f != a.f; !good {
					break
				}
				here = append(here, pair{a.f, f})
			}
			if good && (ps == nil || (&Unit{pairs: here}).since() < (&Unit{pairs: ps}).since()) {
				base, ps = b, here
			}
		}
		return base, ps
	}
	take := func(u *Unit) {
		units = append(units, u)
		if s.byLow[u.low] != nil {
			gone[s.byLow[u.low]] = true
		} else {
			for _, f := range inDir(u.low) {
				gone[f] = true
			}
		}
		if u.pack != nil && !u.packGoes {
			kept[u.pack.f] = true
			return
		}
		for _, p := range u.pairs {
			kept[p.in] = true
		}
		if s.byLow[u.keepLow] == nil && u.keepLow != s.lroot {
			closed[u.keepLow] = true
		}
	}
	type cand struct {
		p string
		b int64
		f *file
	}
	var cs []cand
	for d, t := range dirs {
		if !t.no && t.some && t.b >= s.o.least {
			cs = append(cs, cand{d, t.b, nil})
		}
	}
	for _, f := range s.files {
		if f.size >= s.o.least && !f.bad && !skipped[f] && (content(f) || entries[f.arc] != nil) {
			cs = append(cs, cand{f.low, f.size, f})
		}
	}
	sort.Slice(cs, func(i, j int) bool {
		if cs[i].b != cs[j].b {
			return cs[i].b > cs[j].b
		}
		return cs[i].p < cs[j].p
	})
	for _, c := range cs {
		if s.ctx.Err() != nil {
			return units, gone
		}
		if !free(c.p, c.f == nil) {
			continue
		}
		var best *Unit
		offer := func(u *Unit) {
			// Of several that may stay, the first to arrive does.
			if best == nil || best.Choice && !u.Choice || best.Choice == u.Choice && u.since() < best.since() {
				best = u
			}
		}
		judge := func(u *Unit, sameName bool) {
			o := order(u.pairs)
			if o < 0 {
				return
			}
			if o == 0 && u.Alt {
				// Name the one first that seems to be the copy.
				var here, there float64
				for _, p := range u.pairs {
					here, there = here+float64(p.out.created), there+float64(p.in.created)
				}
				if here < there {
					return
				}
			}
			switch {
			case o == 0:
				u.Choice, u.Why = true, Unclear
			case s.aside(u.keepLow) && !s.aside(u.low): // the backup is older, but the other one is in use
				u.Choice, u.Why = true, Unclear
			case s.brief(u.keepLow) && !s.brief(u.low):
				u.Choice, u.Why = true, Aside
			case !sameName:
				u.Choice, u.Why = true, Renamed
			default:
				u.Why = Earlier
			}
			offer(u)
		}
		if c.f == nil {
			t := dirs[c.p]
			if t.libs*4 >= t.b || part(c.p, t.own) {
				continue
			}
			var big *file
			for _, f := range inDir(c.p) {
				if !f.empty() && (big == nil || f.size > big.size) {
					big = f
				}
			}
			rel := strings.TrimPrefix(big.low, c.p)
			tried := map[string]bool{}
			for _, o := range class[big.h] {
				if o.a == nil {
					d, ok := strings.CutSuffix(o.f.low, rel)
					if !ok || tried[d] || len(d) < len(s.lroot) {
						continue
					}
					tried[d] = true
					if d != s.lroot && s.shared(c.p, d) {
						continue
					}
					ps, rest := mirror(c.p, d)
					if len(ps) == 0 {
						continue
					}
					judge(&Unit{low: c.p, keepLow: d, Kind: "dir", pairs: ps, Alt: !rest, AltBytes: at(d).b}, true)
				}
			}
			for _, a := range s.archives {
				if best != nil || gone[a.f] || under(c.p, a.f.low) {
					continue
				}
				for n, m := range entries[a] {
					if m.h != big.h {
						continue
					}
					prefix, ok := strings.CutSuffix(`\`+n, rel)
					if !ok {
						continue
					}
					prefix = strings.TrimPrefix(prefix+`\`, `\`)
					// Below another folder of the archive it is a part of that.
					if in := strings.TrimSuffix(prefix, `\`); strings.Contains(in, `\`) && filepath.Base(in) == filepath.Base(c.p) && filepath.Base(filepath.Dir(in)) == filepath.Base(filepath.Dir(c.p)) {
						continue
					}
					if ok, rest := packed(c.p, a, prefix); ok {
						why := Equal
						if rest {
							why = Inside
						}
						offer(&Unit{low: c.p, keepLow: a.f.low, Kind: "dir", Choice: true, Why: why, Alt: !rest && a.strict && free(a.f.low, false), AltBytes: a.f.size, pack: a, prefix: prefix})
					}
				}
			}
		} else {
			if a := c.f.arc; a != nil && entries[a] != nil && a.strict {
				if b, ps := unpacked(a); len(ps) > 0 {
					// Show the one folder in the archive rather than where it is.
					if top, _, more := strings.Cut(entry(a.m[0].name), `\`); more {
						one := true
						for _, m := range a.m {
							one = one && strings.HasPrefix(entry(m.name), top+`\`)
						}
						if one {
							b += `\` + top
						}
					}
					why := Unpacked
					// One that was copied here says nothing by its age.
					if a.f.mod >= a.f.raw-2e9 && told(a.f.raw) && slices.ContainsFunc(ps, func(p pair) bool { return p.in.raw < a.f.raw-2e9 }) {
						why = Packed
					}
					offer(&Unit{low: c.p, keepLow: b, Kind: "archive", Choice: why == Packed, Why: why, pairs: ps, pack: a, packGoes: true})
				}
			}
			if best == nil && content(c.f) && alone[filepath.Ext(c.p)] && !s.volume(c.p) && !part(c.p, c.b) && series[inSeries(c.f)] < 3 {
				for _, o := range class[c.f.h] {
					if o.a == nil && o.f != c.f && !gone[o.f] && !(filepath.Base(c.p) == filepath.Base(o.f.low) && s.shared(filepath.Dir(c.p), filepath.Dir(o.f.low))) {
						judge(&Unit{low: c.p, keepLow: o.f.low, Kind: "file", pairs: []pair{{c.f, o.f}}, Alt: true, AltBytes: c.b}, filepath.Base(c.p) == filepath.Base(o.f.low))
					}
				}
			}
		}
		if best == nil || !plain(c.p, c.f == nil) {
			continue
		}
		best.Bytes, best.Files = c.b, 1
		if c.f == nil {
			best.Files = dirs[c.p].cnt
		}
		if !best.Choice {
			best.Alt = false
		}
		if best.Alt {
			best.Alt = free(best.keepLow, s.byLow[best.keepLow] == nil) && plain(best.keepLow, s.byLow[best.keepLow] == nil)
		}
		take(best)
	}
	for _, u := range units {
		u.Path, u.Keep = s.real[u.low], s.real[u.keepLow]
		h := sha256.Sum256([]byte(u.Path + "\x00" + u.Keep))
		u.ID = hex.EncodeToString(h[:8])
		if !u.Alt {
			u.AltBytes = 0
		}
	}
	return units, gone
}

// places says where the room is that nothing is offered for. A folder that is
// large only because of the folders in it is opened, twice at most.
func (f *finder) places(gone map[*file]bool) []Place {
	limit := max(100e6, f.total/100)
	left := map[string]int64{}
	kids := map[string]map[string]bool{}
	types := map[string]map[string]int64{}
	for _, x := range f.files {
		if gone[x] || f.skip(x.low) {
			continue
		}
		p := x.low
		left[p] = x.size
		types[p] = map[string]int64{filepath.Ext(p): x.size}
		for d := filepath.Dir(p); len(d) >= len(f.lroot); d = filepath.Dir(d) {
			left[d] += x.size
			if kids[d] == nil {
				kids[d], types[d] = map[string]bool{}, map[string]int64{}
			}
			kids[d][p] = true
			types[d][filepath.Ext(x.low)] += x.size
			p = d
		}
	}
	places := []Place{}
	var open func(d string, depth int)
	open = func(d string, depth int) {
		var large int64
		for k := range kids[d] {
			if left[k] >= limit {
				large += left[k]
			}
		}
		if depth == 0 || depth < 2 && large*2 >= left[d] {
			for k := range kids[d] {
				if left[k] >= limit {
					open(k, depth+1)
				}
			}
			return
		}
		p := Place{Path: f.real[d], Bytes: left[d]}
		var most int64
		for _, e := range slices.Sorted(maps.Keys(types[d])) {
			if n := types[d][e]; n > most {
				p.Type, most = e, n
			}
		}
		p.Share = float64(most) / float64(max(left[d], 1))
		places = append(places, p)
	}
	open(f.lroot, 0)
	slices.SortFunc(places, func(a, b Place) int {
		return cmp.Or(cmp.Compare(b.Bytes, a.Bytes), cmp.Compare(a.Path, b.Path))
	})
	return places
}
