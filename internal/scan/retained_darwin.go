package scan

import (
	"bytes"
	"context"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"

	"golang.org/x/sys/unix"
)

// A second copy can only count if it survives this entire operation.
// Keep the common path (no suspects) free of an extra project traversal.
type retainedFiles struct {
	root, project string
	treeReason    *string
	mu            sync.Mutex
	suspects      map[string]string
}

func (r *retainedFiles) add(path, reason string) string {
	if r == nil {
		return reason
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.suspects) >= 512 {
		return reason
	}
	if r.suspects == nil {
		r.suspects = map[string]string{}
	}
	r.suspects[path] = reason
	return ""
}

func (r *retainedFiles) check(ctx context.Context) string {
	if len(r.suspects) == 0 {
		return ""
	}
	reason := func() string {
		first := ""
		for path := range r.suspects {
			if first == "" || path < first {
				first = path
			}
		}
		return r.suspects[first]
	}
	base := filepath.Dir(r.root)
	if r.project != "" && contains(r.project, base) {
		base = r.project
	}
	if base == "/" || !realDir(base) || excluded(base) {
		return reason()
	}
	inRepo := false
	// Tracked files in a linked checkout survive a standalone cleanup.
	// The same evidence must never authorize deleting the checkout itself.
	var tracked map[string]bool
	for dir := filepath.Dir(r.root); ; dir = filepath.Dir(dir) {
		st, e := os.Lstat(filepath.Join(dir, ".git"))
		if e == nil {
			// A subproject may bundle assets from anywhere in its own repository.
			if dir == "/" || excluded(dir) {
				return reason()
			}
			inRepo = true
			base = dir
			if !st.IsDir() {
				if r.treeReason == nil || !st.Mode().IsRegular() {
					return reason()
				}
				files, err := git(ctx, dir, "ls-files", "--cached", "-z")
				if err != nil {
					return reason()
				}
				tracked = make(map[string]bool)
				for _, file := range strings.Split(files, "\x00") {
					if filepath.IsLocal(file) {
						tracked[filepath.Join(dir, file)] = true
					}
				}
				*r.treeReason = reason()
			}
			break
		}
		if !os.IsNotExist(e) {
			return reason()
		}
		if filepath.Dir(dir) == dir {
			break
		}
	}
	type candidate struct {
		path string
		info os.FileInfo
	}
	// Resource maps can change both the basename and the extension. Never
	// read contents just because a filename happens to look familiar.
	bySize := map[int64][]candidate{}
	for path := range r.suspects {
		st, e := os.Lstat(path)
		if e != nil || !availableFile(st) {
			return reason()
		}
		bySize[st.Size()] = append(bySize[st.Size()], candidate{path, st})
	}
	root, e := os.Lstat(base)
	if e != nil {
		return reason()
	}
	device := root.Sys().(*syscall.Stat_t).Dev
	left := 100000
	budget := int64(2 << 30) // one GiB per side, including short comparisons
	_ = filepath.WalkDir(base, func(path string, d fs.DirEntry, e error) error {
		left--
		if ctx.Err() != nil || left < 0 || len(r.suspects) == 0 || budget <= 0 {
			return fs.SkipAll
		}
		if path == base || e != nil {
			return nil
		}
		if d.IsDir() {
			name := d.Name()
			// A vendor tree is never a cleanup target and may hold original assets.
			if path == r.root || strings.HasPrefix(name, ".") || excluded(name) && !(inRepo && name == "vendor") {
				return fs.SkipDir
			}
			if _, ok := lookupRule(name); ok {
				return fs.SkipDir
			}
			st, e := d.Info()
			if e != nil || st.Sys().(*syscall.Stat_t).Dev != device || st.Sys().(*syscall.Stat_t).Flags&0x40000000 != 0 {
				return fs.SkipDir
			}
			if _, e := os.Lstat(filepath.Join(path, ".git")); !os.IsNotExist(e) {
				return fs.SkipDir
			}
			if k, _ := outputContext(ctx, path); k != "" {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || tracked != nil && !tracked[path] {
			return nil
		}
		st, err := d.Info()
		if err != nil || !availableFile(st) {
			return nil
		}
		for _, c := range bySize[st.Size()] {
			if _, pending := r.suspects[c.path]; pending && st.Size() <= budget/2 {
				if equalFiles(ctx, path, st, c.path, c.info, &budget) {
					delete(r.suspects, c.path)
				}
			}
		}
		return nil
	})
	return reason()
}

func availableFile(st os.FileInfo) bool {
	return st.Mode().IsRegular() && st.Sys().(*syscall.Stat_t).Flags&0x40000000 == 0
}

func openRegular(path string, st os.FileInfo) *os.File {
	f, e := os.OpenFile(path, os.O_RDONLY|unix.O_NOFOLLOW_ANY|unix.O_NONBLOCK, 0)
	if e != nil {
		return nil
	}
	if now, err := f.Stat(); err != nil || !availableFile(now) || !(evidenceEntry{path, st}).matches(now) {
		f.Close()
		return nil
	}
	return f
}

func equalFiles(ctx context.Context, x string, a os.FileInfo, y string, b os.FileInfo, budget *int64) bool {
	if a.Size() != b.Size() {
		return false
	}
	f := openRegular(x, a)
	if f == nil {
		return false
	}
	defer f.Close()
	g := openRegular(y, b)
	if g == nil {
		return false
	}
	defer g.Close()
	var u, v [32 << 10]byte
	for left := a.Size(); left > 0; {
		n := min(left, int64(len(u)))
		if ctx.Err() != nil {
			return false
		}
		read, err := io.ReadFull(f, u[:n])
		*budget -= int64(read)
		if err != nil {
			return false
		}
		read, err = io.ReadFull(g, v[:n])
		*budget -= int64(read)
		if err != nil || !bytes.Equal(u[:n], v[:n]) {
			return false
		}
		left -= n
	}
	return ctx.Err() == nil && (evidenceGroup{{x, a}, {y, b}}).unchanged()
}
