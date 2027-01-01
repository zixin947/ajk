package leftover

import (
	"archive/zip"
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/klauspost/compress/zstd"
)

// Projects of other programs, such as After Effects, Premiere or Blender, name
// the files they use somewhere inside, and some texts are too large to be taken
// apart. In these only names next to a slash are looked for. It is done when
// there is something to list, and not before.

const (
	heavyRoom  = 256 << 20 // for the large texts of one root, those near the top first
	editedRoom = 2 << 30   // for the projects. With more than that, nobody can tell
	chunk      = 4 << 20
	overlap    = 4 << 10
)

// Edited says that a program keeps a work in a file, and the parts elsewhere.
func Edited(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".aep", ".aepx", ".aet", ".prproj", ".kdenlive", ".mlt", ".fcpxml", ".otio", ".edl", ".veg", ".vegas", ".drp", ".wfp", ".osp",
		".blend", ".blend1", ".c4d", ".max", ".ma", ".mb", ".hip", ".hiplc", ".mtl", ".fbx", ".gltf", ".usda", ".spp", ".sbs",
		".ai", ".indd", ".svg", ".als", ".flp", ".cpr", ".sesx", ".rpp", ".ptx":
		return true
	}
	return false
}

// linked says that a file is a document that may show something which lies
// elsewhere. Where that is, it keeps in small texts of its own.
func linked(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".pptx", ".pptm", ".ppsx", ".docx", ".docm", ".xlsx", ".xlsm":
		return true
	}
	return false
}

// figure says that a file is most often a result, of which there may be many. It
// may name its textures.
func figure(name string) bool { return strings.EqualFold(filepath.Ext(name), ".fbx") }

// sought are things by name, that a path in such a file may lead to.
type sought map[string][]*node

type projectTrail struct {
	found map[*node]bool
	err   error
}

// heavy looks into these files for what would be listed, and for all of some
// size in it. It says whether anything was named, and which files it could not
// read.
func (s *scene) heavy(ctx context.Context, leaves []Leaf) (named bool, blind []*node) {
	targets := map[*node]bool{}
	pictures := false
	in := &woods{trees: []*tree{s.tree}}
	for _, l := range leaves {
		if top := in.at(l.Path); top != nil {
			pictures = pictures || top.kinds[picture] > 0
			top.each(func(n *node) {
				if n.bytes >= least {
					targets[n] = true
				}
			})
		}
	}
	// Both the copy check and the leftover check need the same editing
	// projects. Index large names once per read, then use only the hits
	// relevant to this pass. A cleanup gets a freshly built scene.
	names := sought{}
	var list []*node
	s.top.each(func(n *node) {
		if n.parent != nil && n.bytes >= least {
			name := strings.ToLower(n.name)
			names[name] = append(names[name], n)
		}
		if n.dir || n.bytes == 0 || library(n) || n.pack() != nil {
			return
		}
		text := (n.bytes > noteSize || n.late) && n.bytes <= heavyRoom && n.ages == 0 && (asks(n) || n.late)
		if text || Edited(n.name) && (pictures || !figure(n.name)) || linked(n.name) {
			list = append(list, n)
		}
	})
	slices.SortFunc(list, func(a, b *node) int {
		if c := cmp.Or(a.depth()-b.depth(), strings.Compare(a.name, b.name)); c != 0 {
			return c
		}
		return strings.Compare(a.path(), b.path())
	})
	room, works := int64(heavyRoom), int64(editedRoom)
	list = slices.DeleteFunc(list, func(n *node) bool {
		if linked(n.name) {
			return false
		}
		if Edited(n.name) && !figure(n.name) {
			works -= n.bytes
			return false
		}
		room -= n.bytes
		return room < 0
	})
	if works < 0 {
		return false, list[:1]
	}
	if s.trails == nil {
		s.trails = map[*node]projectTrail{}
	}
	found := make([]map[*node]bool, len(list))
	errs := make([]error, len(list))
	each(len(list), func(i int) {
		if prev, ok := s.trails[list[i]]; ok {
			found[i], errs[i] = prev.found, prev.err
			return
		}
		found[i] = map[*node]bool{}
		errs[i] = s.trail(ctx, names, list[i], found[i])
	})
	if ctx.Err() != nil {
		return false, list
	}
	for i, places := range found {
		s.trails[list[i]] = projectTrail{places, errs[i]}
		for to := range places {
			if !targets[to] {
				continue
			}
			delete(places, to) // its effects on this scene are permanent
			s.ties = append(s.ties, tie{list[i], to})
			tie{list[i], to}.bind()
			for d := to; d != nil && !d.holds(list[i]); d = d.parent {
				d.needs++
				d.away++
				named = true
			}
		}
	}
	return named, unread(list, errs)
}

// trail reads what a file leads to.
func (s *scene) trail(ctx context.Context, names sought, n *node, found map[*node]bool) (err error) {
	defer Caught(&err)
	f, err := s.open(n)
	if err != nil {
		return err
	}
	defer f.Close()
	var r io.Reader = f
	room := int(n.bytes) + overlap + 1
	var first [4]byte
	k, _ := io.ReadFull(f, first[:])
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	switch {
	case k > 2 && first[0] == 0x1f && first[1] == 0x8b:
		z, err := gzip.NewReader(f)
		if err != nil {
			return err
		}
		r = z
	case bytes.Equal(first[:], []byte{0x28, 0xb5, 0x2f, 0xfd}):
		z, err := zstd.NewReader(f, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(256<<20))
		if err != nil {
			return err
		}
		defer z.Close()
		r = z
	case string(first[:]) == "PK\x03\x04":
		z, err := zip.NewReader(f, n.bytes)
		if err != nil {
			return err
		}
		var texts []io.Reader
		for _, e := range z.File {
			if linked(n.name) && !strings.HasSuffix(e.Name, ".rels") || kindOf(e.Name) == picture || kindOf(e.Name) == media {
				continue
			}
			t, err := e.Open()
			if err != nil {
				return err
			}
			defer t.Close()
			texts = append(texts, t, strings.NewReader("\n"))
		}
		r, room = io.MultiReader(texts...), chunk
	}
	// A path may also begin in one of these.
	starts := map[*node]bool{}
	for d := n.parent; d != nil; d = d.parent {
		starts[d] = true
	}
	buf := make([]byte, min(chunk, room))
	binary := false
	for have, begun := 0, false; ; begun = true {
		if err := ctx.Err(); err != nil {
			return err
		}
		k, err := io.ReadFull(r, buf[have:])
		have += k
		b := buf[:have]
		if !begun {
			binary = bytes.IndexByte(b[:min(have, 4096)], 0) >= 0
			if binary && !Edited(n.name) && !bytes.HasPrefix(b, []byte{0xff, 0xfe}) {
				return nil // no text at all
			}
		}
		// Both ordinary and wide paths need a slash. An escaped path
		// can also start with %2F or %5C. Always retain the overlap below.
		percent := !binary && bytes.IndexByte(b, '%') >= 0
		if percent || bytes.IndexByte(b, '/') >= 0 || bytes.IndexByte(b, '\\') >= 0 {
			low := lowered(b)
			if !binary && (percent || bytes.Contains(low, []byte(`\u`))) {
				low = []byte(plain(string(low)))
			}
			names.steps(low, starts, found)
			if binary {
				names.steps(broad(low), starts, found)
			}
		}
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			return nil
		}
		if err != nil {
			return err
		}
		have = copy(buf, buf[len(buf)-overlap:])
	}
}

// lowered copies b with small letters. Names in Chinese have none.
func lowered(b []byte) []byte {
	out := make([]byte, len(b))
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		out[i] = c
	}
	return out
}

// broad reads what is around each slash that takes two bytes, as in some
// programs all letters do.
func broad(b []byte) []byte {
	const around = 600 // an even number
	var out []byte
	for i, done := 2, 0; i+1 < len(b); i++ {
		if b[i+1] != 0 || b[i-1] != 0 || b[i] != '/' && b[i] != '\\' || b[i-2] < ' ' || b[i-2] > '~' {
			continue
		}
		from, to := max(i%2, i-around), min(len(b), i+around)
		if from < done {
			from = done + (i-done)%2
		}
		out = append(append(out, Wide(b[from:to], false)...), '\n')
		done, i = to, to
	}
	return out
}

// steps notes each thing a path in b goes through: it is called so, and the
// folder it is in is called like the name before.
func (names sought) steps(b []byte, starts, found map[*node]bool) {
	prev, from := []byte(nil), 0
	for i := 0; i <= len(b); i++ {
		slash := i < len(b) && (b[i] == '/' || b[i] == '\\')
		if !slash && i < len(b) && b[i] >= ' ' && !stop(b[i]) {
			continue
		}
		part := b[from:i]
		from = i + 1
		if len(part) == 0 {
			if !slash {
				prev = nil
			}
			continue // two slashes are as good as one
		}
		if slash || prev != nil {
			names.step(string(prev), part, starts, found)
		}
		if prev = nil; slash {
			prev = part
		}
	}
}

func (names sought) step(in string, part []byte, starts, found map[*node]bool) {
	if len(part) > nameLimit {
		part = part[len(part)-nameLimit:]
	}
	if in == "." || in == ".." {
		in = ""
	}
	check := func(name []byte) (hit bool) {
		for _, n := range names[string(name)] {
			if in == "" && starts[n.parent] || in != "" && ended(in, strings.ToLower(n.parent.name)) {
				found[n] = true
				hit = true
			}
		}
		return hit
	}
	if check(part) {
		return
	}
	if in == "" {
		// Something else may stand before it: src=temp/pack.
		if i := bytes.LastIndexFunc(part, func(r rune) bool { return r < utf8.RuneSelf && loose(byte(r)) }); i >= 0 {
			check(part[i+1:])
		}
		return
	}
	// And something may follow.
	for range 8 {
		cut := bytes.LastIndexFunc(part, ends)
		if cut <= 0 || check(part[:cut]) {
			return
		}
		part = part[:cut]
	}
}

// ended says that s ends in a name.
func ended(s, name string) bool {
	rest, ok := strings.CutSuffix(s, name)
	if !ok || rest == "" {
		return ok
	}
	r, _ := utf8.DecodeLastRuneInString(rest)
	return ends(r)
}
