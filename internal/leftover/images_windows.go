package leftover

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func imageHeader(n *node, b []byte) bool {
	if len(b) < 24 {
		return false
	}
	// Exporters sometimes preserve an image suffix while writing HDR data.
	line, _, _ := bytes.Cut(b[:24], []byte("\n"))
	if magic := string(bytes.TrimSuffix(line, []byte("\r"))); magic == "#?RADIANCE" || magic == "#?RGBE" {
		return true
	}
	switch strings.ToLower(filepath.Ext(n.name)) {
	case ".png":
		return bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"))
	case ".jpg", ".jpeg":
		return bytes.HasPrefix(b, []byte("\xff\xd8\xff"))
	case ".webp":
		return string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP"
	}
	return false
}

// Only compare possible duplicates (same length and extension) from a
// recently created task folder with files outside temporary storage. Never
// return the other side as an item or assume which copy came first.
type imageSize struct {
	ext  string
	size int64
}

func imageKey(n *node) imageSize {
	if n.dir || n.far || n.bytes < 24 || n.bytes > 32<<20 {
		return imageSize{}
	}
	switch ext := strings.ToLower(filepath.Ext(n.name)); ext {
	case ".png", ".jpg", ".jpeg", ".webp", ".hdr", ".rgbe":
		return imageSize{ext, n.bytes}
	}
	return imageSize{}
}

type imageBudget struct {
	files  int
	bytes  int64
	buffer []byte
}

// Limit the number of opens and bytes independently. A partial read, a
// changed file or two names for one file cannot establish a separate copy.
func (b *imageBudget) digest(ctx context.Context, s *scene, n *node) ([32]byte, os.FileInfo) {
	var sum [32]byte
	if b.files == 0 || b.bytes < n.bytes || ctx.Err() != nil {
		return sum, nil
	}
	b.files--
	b.bytes -= n.bytes
	f, err := s.open(n)
	if err != nil {
		return sum, nil
	}
	defer f.Close()
	before, err := f.Stat()
	if err != nil || !before.Mode().IsRegular() || before.Size() != n.bytes || distant(before) {
		return sum, nil
	}
	if born, written := stamps(before); born != n.born || written != n.write {
		return sum, nil
	}
	h := sha256.New()
	if b.buffer == nil {
		b.buffer = make([]byte, 128<<10)
	}
	for left := n.bytes; left > 0; {
		p := b.buffer[:min(int64(len(b.buffer)), left)]
		if ctx.Err() != nil {
			return sum, nil
		}
		if _, err := io.ReadFull(f, p); err != nil || left == n.bytes && !imageHeader(n, p) {
			return sum, nil
		}
		h.Write(p)
		left -= int64(len(p))
	}
	after, err := f.Stat()
	if err != nil || after.Size() != before.Size() || !before.ModTime().Equal(after.ModTime()) {
		return sum, nil
	}
	h.Sum(sum[:0])
	return sum, after
}

func (s *scene) imageCopies(ctx context.Context, finished func(span) (span, bool), available func(*node) bool, skip func(string) bool, claimed map[*node]bool, add func(*node, *node, span, string, string, string)) {
	// Directory activity can establish a batch, not an individual writer.
	// A failed background call is never an anchor. A later successful
	// inspection in the same completed task can corroborate that batch.
	type observation struct {
		task  span
		until int64
	}
	dirs := map[*node][]observation{}
	for dir, ops := range s.touches {
		// A task can reproduce an entire source tree, including folders
		// called "materials". Test the task location for input/backup
		// names, but check explicit keep instructions on each file.
		if !dir.dir || dir.shed() == nil || dir.given() {
			continue
		}
		latest := map[span]int{}
		for _, a := range ops {
			t, ok := a.confirmed(finished)
			if !ok || !t.has(dir.born) {
				continue
			}
			until := max(a.to, a.reviewTo)
			if i, found := latest[t]; found {
				dirs[dir][i].until = max(dirs[dir][i].until, until)
			} else {
				latest[t] = len(dirs[dir])
				dirs[dir] = append(dirs[dir], observation{t, until})
			}
		}
	}
	if len(dirs) == 0 {
		return
	}
	type candidate struct {
		n, dir *node
		task   span
		scope  string
	}
	var list []candidate
	peers := map[imageSize][]*node{}
	s.top.each(func(n *node) {
		k := imageKey(n)
		if k.size == 0 || claimed[n] || ctx.Err() != nil {
			return
		}
		for dir := range n.above() {
			for _, obs := range dirs[dir] {
				if n.born < dir.born-slack || !obs.task.has(n.born) || !obs.task.has(n.write) || max(n.born, n.write) > obs.until+slack {
					continue
				}
				if scope, ok := processScope(n); ok && available(n) {
					list = append(list, candidate{n, dir, obs.task, scope})
					peers[k] = nil
				}
				return
			}
		}
	})
	if len(list) < 2 {
		return
	}
	s.top.each(func(n *node) {
		k := imageKey(n)
		if _, ok := peers[k]; !ok || ctx.Err() != nil || n.shed() != nil || library(n) || n.keys > 0 || skip != nil && skip(filepath.Join(s.root, n.path())) {
			return
		}
		peers[k] = append(peers[k], n)
	})
	order := func(a, b *node) int {
		return cmp.Or(cmp.Compare(b.bytes, a.bytes), strings.Compare(a.path(), b.path()))
	}
	slices.SortFunc(list, func(a, b candidate) int { return order(a.n, b.n) })
	for _, ps := range peers {
		slices.SortFunc(ps, order)
	}
	budget := imageBudget{files: 2048, bytes: 768 << 20}
	// Index each size once. A large directory of equally sized images
	// should not cause a full peer scan for every candidate.
	cache := map[imageSize]map[[32]byte][]os.FileInfo{}
	type batch struct {
		dir  *node
		task span
	}
	matches := map[batch][]candidate{}
	for _, c := range list {
		if ctx.Err() != nil || budget.files == 0 {
			break
		}
		key := imageKey(c.n)
		ps := peers[key]
		if len(ps) == 0 || budget.bytes < c.n.bytes {
			continue
		}
		sum, info := budget.digest(ctx, s, c.n)
		if info == nil {
			continue
		}
		if cache[key] == nil {
			cache[key] = map[[32]byte][]os.FileInfo{}
			for _, p := range ps {
				if budget.files == 0 || budget.bytes < key.size || ctx.Err() != nil {
					break
				}
				if hash, stat := budget.digest(ctx, s, p); stat != nil {
					cache[key][hash] = append(cache[key][hash], stat)
				}
			}
		}
		for _, peer := range cache[key][sum] {
			if !os.SameFile(info, peer) {
				k := batch{c.dir, c.task}
				matches[k] = append(matches[k], c)
				break
			}
		}
	}
	for _, group := range matches {
		if len(group) < 2 {
			continue
		}
		for _, c := range group {
			add(c.n, c.dir, c.task, "images", "imageCopy", c.scope)
		}
	}
}
