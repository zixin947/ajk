package dupes

import (
	"cmp"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/zixin947/ajk/internal/leftover"
)

// The quick index proposes comparisons. Its sample/name marks must never
// be substituted for full hashes, or changed in the picker's file objects.
type verification struct {
	*finder
	hashes  map[*file]string
	packs   map[*archive]map[string]string
	files   int
	bytes   int64
	limited bool
}

func (f *finder) verifier() *verification {
	return &verification{finder: f, hashes: map[*file]string{}, packs: map[*archive]map[string]string{}, files: 24000, bytes: 8 << 30}
}

func unchanged(x *file) (state, bool) {
	st, err := os.Lstat(x.path)
	if err != nil || !st.Mode().IsRegular() || distant(st) || st.Size() != x.size || st.ModTime().UnixNano() != x.mod {
		return state{}, false
	}
	id, err := look(x.path)
	return id, err == nil && id.links == 1 && id.size == x.size
}

func (v *verification) hash(x *file) string {
	if val, ok := v.hashes[x]; ok {
		return val
	}
	v.hashes[x] = ""
	if v.files <= 0 || x.size > v.bytes {
		v.limited = true
		return ""
	}
	if x.bad || v.ctx.Err() != nil {
		return ""
	}
	v.files--
	v.bytes -= x.size
	h, err := measure(v.ctx, v.cache, x, 0, nil)
	if err != nil {
		return ""
	}
	v.hashes[x] = h
	return h
}

func (v *verification) contents(a *archive) map[string]string {
	if m, ok := v.packs[a]; ok {
		return m
	}
	v.packs[a] = nil
	if a.broken || len(a.m) == 0 || a.f.bad {
		return nil
	}
	if len(a.m) > v.files || a.f.size > v.bytes {
		v.limited = true
		return nil
	}
	left := v.bytes
	for _, m := range a.m {
		if m.size > left {
			v.limited = true
			return nil
		}
		if m.size < 0 || !filepath.IsLocal(m.name) || filepath.Clean(m.name) != filepath.FromSlash(m.name) {
			return nil
		}
		left -= m.size
	}
	v.files -= len(a.m)
	v.bytes = left
	before, ok := unchanged(a.f)
	if !ok {
		return nil
	}
	list, strict, err := v.scanMembers(a, func(int64) bool { return true })
	if after, ok := unchanged(a.f); !ok || before != after || err != nil || !strict || len(list) != len(a.m) {
		return nil
	}
	index := make(map[string]string, len(list))
	for i, m := range list {
		if m.name != a.m[i].name || m.size != a.m[i].size || m.size > 0 && m.h == "" {
			return nil
		}
		index[entry(m.name)] = m.h
	}
	v.packs[a] = index
	return index
}

// An empty file (e.g. __init__.py) can carry intent by its presence.
// pick uses only non-empty pairs to infer arrival order. Keep the other
// markers separately so Clean can hold them just like the non-empty files.
func (f *finder) markers(u *Unit) bool {
	add := func(low string) bool {
		x := f.byLow[low]
		if x == nil || x.bad || x.size != 0 || f.cleaned(low) || under(u.low, low) {
			return false
		}
		u.markers = append(u.markers, x)
		return true
	}
	if u.pack != nil {
		base := ""
		for _, m := range u.pack.m {
			if m.size > 0 {
				var ok bool
				base, ok = strings.CutSuffix(u.pairs[0].in.low, `\`+entry(m.name))
				if !ok {
					return false
				}
				break
			}
		}
		for _, m := range u.pack.m {
			if m.size == 0 && !add(base+`\`+entry(m.name)) {
				return false
			}
		}
	} else if u.Kind == "dir" {
		for _, x := range f.inDir(u.low) {
			if x.size == 0 && !add(u.keepLow+strings.TrimPrefix(x.low, u.low)) {
				return false
			}
		}
	}
	return true
}

// Check only the actual pairs pick chose. Reserve a whole comparison
// before reading anything: a single oversized pair must not crowd out
// smaller ones. Hash independent files with the usual bounded reader pool.
func (v *verification) proven(u *Unit) bool {
	if len(u.pairs) == 0 || u.pack != nil && !u.packGoes || !v.markers(u) {
		return false
	}
	var todo []*file
	room := v.bytes
	queue := func(x *file) {
		if _, ok := v.hashes[x]; !ok {
			todo = append(todo, x)
			room -= x.size
		}
	}
	for _, p := range u.pairs {
		if u.pack == nil {
			queue(p.out)
		}
		queue(p.in)
	}
	for _, x := range u.markers {
		queue(x)
	}
	if room < 0 || len(todo) > v.files {
		v.limited = true
		return false
	}
	var index map[string]string
	reserved := v.bytes - room
	v.files, v.bytes = v.files-len(todo), room
	if u.pack != nil {
		index = v.contents(u.pack)
		if index == nil {
			v.files, v.bytes = v.files+len(todo), v.bytes+reserved
			return false
		}
	}
	result := make([]string, len(todo))
	pool(v.ctx, len(todo), readers, func(i int) {
		if h, err := measure(v.ctx, v.cache, todo[i], 0, nil); err == nil {
			result[i] = h
		}
	})
	for i, x := range todo {
		v.hashes[x] = result[i]
	}
	// A prior candidate may already have tried and failed to read a
	// shared marker. Such a marker is not in todo, but is still required.
	for _, x := range u.markers {
		if v.hashes[x] == "" {
			return false
		}
	}
	if u.pack == nil {
		for _, p := range u.pairs {
			if h := v.hashes[p.out]; h == "" || h != v.hashes[p.in] {
				return false
			}
		}
		return true
	}
	i := 0
	for _, m := range u.pack.m {
		if m.size == 0 {
			continue
		}
		if i >= len(u.pairs) || index[entry(m.name)] == "" || index[entry(m.name)] != v.hashes[u.pairs[i].in] {
			return false
		}
		i++
	}
	return i == len(u.pairs)
}

// Check every regular file including zero-length members. An archive may
// be contained in a folder with newer additions; never call them identical.
func (v *verification) archiveMatch(a *archive, disk []*file, keys []string) bool {
	if len(keys) != len(disk) || len(disk) == 0 {
		return false
	}
	index := v.contents(a)
	for i, x := range disk {
		h, ok := index[keys[i]]
		if !ok || v.hash(x) == "" || x.size != 0 && v.hash(x) != h || x.size == 0 && h != "" {
			return false
		}
	}
	return true
}

// Match an entire subtree using paths relative to the two roots. A single
// renamed member can be resolved by content in the corresponding folder.
func (v *verification) treeMatch(dir, peer string, list []*file, allowed func(*file) bool) bool {
	used := map[*file]bool{}
	for _, x := range list {
		path := peer + strings.TrimPrefix(x.low, dir)
		other := v.byLow[path]
		if other == nil {
			for _, y := range v.inDir(filepath.Dir(path)) {
				if filepath.Dir(y.low) != filepath.Dir(path) || x.size != y.size || used[y] || !allowed(y) ||
					x.size >= sampled && x.h != y.h {
					continue
				}
				if h := v.hash(x); h != "" && v.hash(y) == h {
					other = y
					break
				}
			}
		}
		if other == nil || !allowed(other) || used[other] || x.size != other.size || v.hash(x) == "" || v.hash(x) != v.hash(other) {
			return false
		}
		used[other] = true
	}
	return true
}

// A comparison describes two observed locations, without choosing which
// should go. Only this side is counted. Exclude all previous review members,
// proposed deletions and their retained copies from the new rows.
func (f *finder) contentReviews(ctx context.Context, view *leftover.View, prior []leftover.Review, protected func(string) bool) []leftover.Review {
	v := f.verifier()
	seen := map[string]bool{}
	for _, g := range prior {
		if len(g.Names) == 0 {
			seen[strings.ToLower(g.Path)] = true
		}
		for _, name := range g.Names {
			seen[strings.ToLower(filepath.Join(g.Path, name))] = true
		}
	}
	allowed := func(x *file) bool {
		return !x.bad && !x.held && !f.skip(x.low) && !protected(x.path) && !hidden(x.path)
	}
	groups := map[int64][]*file{}
	type batch struct {
		low  string
		size int64
		big  *file
	}
	dirs := map[string]*batch{}
	var choices []batch
	for _, x := range f.files {
		if x.bad || seen[x.low] || f.skip(x.low) {
			continue
		}
		groups[x.size] = append(groups[x.size], x)
		if x.size >= f.o.least && (x.arc != nil || x.h != "" && !parts[filepath.Ext(x.low)]) {
			choices = append(choices, batch{x.low, x.size, x})
		}
		f.up(x.low, func(d string) bool {
			g := dirs[d]
			if g == nil {
				g = &batch{low: d, big: x}
				dirs[d] = g
			}
			g.size += x.size
			if x.size > g.big.size {
				g.big = x
			}
			return true
		})
	}
	for _, d := range dirs {
		if d.size >= f.o.least && d.size <= v.bytes/2 && len(groups[d.big.size]) >= 2 && len(groups[d.big.size]) <= 64 && d.big.h != "" {
			choices = append(choices, *d)
		}
	}
	slices.SortFunc(choices, func(a, b batch) int {
		return cmp.Or(cmp.Compare(b.size, a.size), cmp.Compare(a.low, b.low))
	})
	var out []leftover.Review
	add := func(b batch, peer, evidence string, count int) {
		g := leftover.Review{Kind: "content", Path: f.real[b.low], Peer: f.real[peer], Bytes: b.size, At: time.Unix(0, b.big.mod), Evidence: evidence, Matched: count}
		if view.Stays(g.Path) || view.Shown(g.Path) || view.Stays(g.Peer) || view.Shown(g.Peer) {
			g.Protection = "retained"
		} else {
			g.Protection = cmp.Or(view.CopyProtection(g.Path), view.CopyProtection(g.Peer))
		}
		names := append(view.Named(g.Path), view.Named(g.Peer)...)
		slices.Sort(names)
		names = slices.Compact(names)
		g.Referenced = len(names) > 0
		g.Mentioned, g.Mentions = len(names), names[:min(len(names), shown)]
		out = append(out, g)
		for _, p := range []string{b.low, peer} {
			for _, x := range f.at(p) {
				seen[x.low] = true
			}
		}
	}
	for _, b := range choices {
		if ctx.Err() != nil || v.files <= 0 || len(out) >= 128 {
			break
		}
		if seen[b.low] || seen[b.big.low] || !allowed(b.big) {
			continue
		}
		if a := b.big.arc; b.low == b.big.low && a != nil && !a.broken && len(a.m) > 0 {
			// Infer the containing directory from a large entry, then
			// demand every path and size before decompressing anything.
			m := slices.MaxFunc(a.m, func(x, y member) int { return cmp.Compare(x.size, y.size) })
			if m.size == 0 || len(groups[m.size]) > 64 {
				continue
			}
			for _, x := range groups[m.size] {
				base, ok := strings.CutSuffix(x.low, `\`+entry(m.name))
				if !ok || seen[x.low] || len(base) < len(f.lroot) {
					continue
				}
				var files []*file
				var keys []string
				for _, item := range a.m {
					key := entry(item.name)
					y := f.byLow[base+`\`+key]
					if y == nil || y == a.f || seen[y.low] || y.size != item.size || !allowed(y) {
						break
					}
					files = append(files, y)
					keys = append(keys, key)
				}
				if len(files) == len(a.m) && v.archiveMatch(a, files, keys) {
					peer := filepath.Dir(files[0].low)
					for _, y := range files {
						for !under(peer, y.low) {
							peer = filepath.Dir(peer)
						}
					}
					if peer != f.lroot {
						add(b, peer, "archiveMembers", len(files))
					}
					break
				}
			}
			continue
		}
		peers := groups[b.big.size]
		if len(peers) < 2 || len(peers) > 64 {
			continue
		}
		if b.low == b.big.low {
			for _, x := range peers {
				if x == b.big || seen[x.low] || x.h != b.big.h || !allowed(x) {
					continue
				}
				if h := v.hash(x); h != "" && h == v.hash(b.big) {
					add(b, x.low, "sameFiles", 1)
					break
				}
			}
			continue
		}
		list := f.inDir(b.low)
		if len(list) < 2 || len(list) > v.files || slices.ContainsFunc(list, func(x *file) bool { return seen[x.low] || len(groups[x.size]) < 2 }) ||
			!f.open(b.low) || slices.ContainsFunc(list, func(x *file) bool { return !allowed(x) }) {
			continue
		}
		for _, x := range peers {
			if x == b.big || seen[x.low] || x.h != b.big.h {
				continue
			}
			peer, ok := strings.CutSuffix(x.low, strings.TrimPrefix(b.big.low, b.low))
			if !ok {
				if filepath.Dir(b.big.low) != b.low {
					continue
				}
				peer = filepath.Dir(x.low)
			}
			if len(peer) <= len(f.lroot) || under(peer, b.low) || under(b.low, peer) {
				continue
			}
			if v.treeMatch(b.low, peer, list, func(y *file) bool { return !seen[y.low] && allowed(y) }) {
				add(b, peer, "sameTree", len(list))
				break
			}
		}
	}
	return out
}
