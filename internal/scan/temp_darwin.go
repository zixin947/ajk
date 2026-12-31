package scan

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/zixin947/ajk/internal/safety/check"
	"golang.org/x/sys/unix"
)

// InspectAll may dispatch multiple independent deletion checks. Keep
// content verification serial even when the scan worker pool is larger.
var tempProofSlot = make(chan struct{}, 1)

var tempChanged = errors.New("临时目录、会话或活动时间已变化")
var cacheBucket = regexp.MustCompile(`^[0-9a-f]{2}$`)
var cacheObject = regexp.MustCompile(`^[0-9a-f]{64}-[ad]$`)

var trimStamp = regexp.MustCompile(`^[0-9]{10}$`)

const goCacheReadme = `This directory holds cached build artifacts from the Go build system.
Run "go clean -cache" if the directory is getting too large.
Run "go clean -fuzzcache" to delete the fuzz cache.
See go.dev to learn more about Go.
`

type tempLink struct {
	left  uint16
	size  int64
	count uint16
}
type tempTree struct {
	links                   map[uint64]tempLink
	bytes                   int64
	latest                  time.Time
	digest                  [32]byte
	buckets, objects        int
	cache                   bool
	blocks, manual          []tempPart
	unsafeGit, wholeBlocked bool
	omittedRuntime          bool
	free                    int64
}
type tempPart struct {
	path, kind string
	tree       tempTree
}

func inspectTemp(ctx context.Context, path string, now time.Time, staged bool) (tempTree, error) {
	return measureTemp(ctx, path, now, staged, "")
}

func tempOwner(stat *syscall.Stat_t, dev int32) bool {
	return stat.Dev == dev && stat.Uid == uint32(os.Getuid())
}

// The data-fork digest proves nothing about user metadata. Never follow
// the entry or fetch attribute values. An oversized list also fails closed.
func tempMetadataOK(path string) bool {
	var buf [512]byte
	n, err := unix.Llistxattr(path, buf[:])
	if err != nil || n < 0 || n > len(buf) {
		return false
	}
	for names := string(buf[:n]); names != ""; {
		name, rest, ok := strings.Cut(names, "\x00")
		if !ok {
			return false
		}
		names = rest
		switch name {
		case "com.apple.provenance": // Gatekeeper origin bookkeeping.
		case "com.apple.fileprovider.ignore#P": // File Provider sync exclusion.
		case "com.apple.metadata:com_apple_backup_excludeItem": // Time Machine cache exclusion.
		case "com.apple.ResourceFork":
			if size, e := unix.Lgetxattr(path, name, nil); e != nil || size != 0 {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func measureTemp(ctx context.Context, path string, now time.Time, staged bool, kind string) (tempTree, error) {
	var t tempTree
	parent, err := os.Stat(filepath.Dir(path))
	if err != nil {
		return t, err
	}
	dev := parent.Sys().(*syscall.Stat_t).Dev
	h := sha256.New()
	root, err := os.OpenRoot(path)
	if err != nil {
		return t, err
	}
	defer root.Close()
	original, _ := ctx.Value(tempOriginal{}).(string)
	if original == "" {
		original = path
	}
	links := map[uint64]tempLink{}
	t.links = links
	addLink := func(ino uint64, n, count uint16, size int64) {
		l, ok := links[ino]
		if !ok {
			l = tempLink{left: n, size: size}
			t.bytes += size
		}
		l.count += count
		l.left -= count
		if l.left == 0 {
			t.free += l.size
		}
		links[ino] = l
	}
	candidates := []string{}
	t.cache = kind == "venv" || kind == "node" || kind == "go" || kind == "npm-content" || kind == "uv-wheel"
	files := map[string]os.FileInfo{}
	empty := map[string]bool{}
	err = walkTemp(ctx, root, false, func(rel string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		info, e := d.Info()
		if e != nil {
			return e
		}
		stat := info.Sys().(*syscall.Stat_t)
		if !tempOwner(stat, dev) || !info.IsDir() && !info.Mode().IsRegular() && info.Mode()&os.ModeSymlink == 0 {
			return tempChanged
		}
		if t.cache && !tempMetadataOK(filepath.Join(path, rel)) {
			t.cache = false
		}
		if d.Name() == "HEAD" && !strings.EqualFold(filepath.Base(filepath.Dir(rel)), ".git") && realDir(filepath.Join(filepath.Dir(filepath.Join(path, rel)), "objects")) {
			t.unsafeGit = true
			t.wholeBlocked = true
		}
		if strings.EqualFold(d.Name(), ".git") {
			t.unsafeGit = true
			t.wholeBlocked = true
		}
		// A parsed public CA bundle still needs its distribution digest.
		if rel != "." && sensitiveTempName(d.Name()) && !((kind == "venv" || kind == "node") && strings.HasSuffix(rel, "/certifi/cacert.pem") && macPublicCertificate(filepath.Join(path, rel), rel)) {
			t.wholeBlocked = true
			t.cache = false
		}
		m, c := info.ModTime().UnixNano(), stat.Ctimespec.Nano()
		if staged && rel == "." {
			c = 0
		}
		// A future-dated fixture outside a cache cannot justify deleting the
		// container. Still inspect independent blocks when ctime proves inactivity.
		if kind == "" && !staged && m > c && c <= now.Add(-24*time.Hour).UnixNano() && m > now.Add(-24*time.Hour).UnixNano() {
			t.wholeBlocked = true
			m = c
		}
		if max(m, c) > now.Add(-24*time.Hour).UnixNano() {
			if kind != "" && !staged {
				t.cache = false
				t.wholeBlocked = true
				return nil
			}
			if !staged && info.IsDir() && tempBlock(filepath.Join(path, rel)) == "uv" {
				// Adding or removing a wheel changes the archive directory, not
				// every sibling. Keep checking each wheel on its own.
				t.wholeBlocked = true
				m, c = 0, 0
			} else if !staged && info.IsDir() && tempLabels[tempBlock(filepath.Join(path, rel))] != "" {
				t.wholeBlocked = true
				return fs.SkipDir
			} else {
				return tempChanged
			}
		}
		if latest := time.Unix(0, max(m, c)); latest.After(t.latest) {
			t.latest = latest
		}
		// Staging renames only the top inode, changing its ctime.
		if rel == "." {
			c = 0
		}
		var buf [48]byte
		le := binary.LittleEndian
		le.PutUint64(buf[:], uint64(len(rel)))
		le.PutUint64(buf[8:], stat.Ino)
		le.PutUint64(buf[16:], uint64(info.Mode()))
		if info.Mode().IsRegular() {
			le.PutUint64(buf[24:], uint64(info.Size()))
		}
		le.PutUint64(buf[32:], uint64(m))
		le.PutUint64(buf[40:], uint64(c))
		h.Write(buf[:])
		h.Write([]byte(rel))
		if kind == "" && !staged && rel != "README" && d.Name() == "README" && info.Mode().IsRegular() && info.Size() == int64(len(goCacheReadme)) {
			child := filepath.Dir(filepath.Join(path, rel))
			if tempBlock(child) == "" {
				candidates = append(candidates, child)
			}
		}
		if kind != "" && agentDataName(d.Name()) {
			t.wholeBlocked = true
			t.cache = false
		}
		if kind == "" && info.IsDir() && rel != "." && runtimeName(d.Name()) {
			t.omittedRuntime = true
			return fs.SkipDir
		}
		if kind == "" && !staged && info.IsDir() && rel != "." && !strings.Contains("/"+rel+"/", "/.git/") {
			child := filepath.Join(path, rel)
			k := tempBlock(child)
			if k != "" && k != "npm" && k != "uv" && blockShape(k, child) && realDir(child) && !tempTracked(ctx, child, path) && !runtimeAncestor(child, path) {
				block, e := measureTemp(context.WithValue(ctx, tempContainer{}, path), child, now, false, k)
				if e != nil {
					return e
				}
				h.Write(block.digest[:])
				if block.wholeBlocked {
					t.wholeBlocked = true
				}
				if block.latest.After(t.latest) {
					t.latest = block.latest
				}
				t.bytes += block.bytes
				t.free += block.free
				for ino, l := range block.links {
					t.bytes -= l.size
					if l.left == 0 {
						t.free -= l.size
					}
					addLink(ino, l.count+l.left, l.count, l.size)
				}
				block.links = nil
				if block.unsafeGit {
					t.wholeBlocked = true
				}
				if block.cache && block.objects > 0 && !block.unsafeGit && block.free > 0 {
					t.blocks = append(t.blocks, tempPart{child, k, block})
				} else if !block.wholeBlocked && !block.unsafeGit && block.free > 0 && (k != "go" || block.buckets == 256) {
					t.manual = append(t.manual, tempPart{child, k, block})
				}
				return fs.SkipDir
			}
		}
		if !info.IsDir() {
			if stat.Nlink <= 1 {
				t.bytes += info.Size()
				t.free += info.Size()
			} else {
				addLink(stat.Ino, stat.Nlink, 1, info.Size())
			}
		}
		if kind != "" && rel != "." {
			delete(empty, filepath.Dir(rel))
			if info.IsDir() && kind != "go" {
				empty[rel] = true
			}
			if !info.IsDir() {
				files[rel] = info
				t.objects++
			} else if kind == "go" {
				if cacheBucket.MatchString(rel) {
					t.buckets++
				} else {
					t.cache = false
				}
			}
		}
		return nil
	})
	if err != nil {
		return t, err
	}
	copy(t.digest[:], h.Sum(nil))
	if len(empty) > 0 {
		t.cache = false
	}
	if kind != "" && !t.wholeBlocked {
		select {
		case tempProofSlot <- struct{}{}:
			defer func() { <-tempProofSlot }()
		case <-ctx.Done():
			return t, ctx.Err()
		}
		hints, _ := ctx.Value(tempHintKey{}).(tempHints)
		if prior, ok := hints[path]; ok && prior.Kind == kind && prior.Digest == t.digest {
			t.cache = t.cache && !prior.Manual
		} else {
			headers := make([]*tempHeader, 0, len(files))
			for rel, info := range files {
				if info.Mode().IsRegular() {
					h := &tempHeader{FileInfo: info, rel: rel}
					headers = append(headers, h)
					files[rel] = h
				}
			}
			if t.cache {
				switch kind {
				case "venv":
					t.cache = venvProof(ctx, path, original, files)
				case "node":
					t.cache = nodeArchiveProof(ctx, path, original, files)
				case "uv-wheel":
					t.cache = wheelProof(ctx, path, files)
				case "go":
					t.cache = t.buckets == 256 && goProof(ctx, path, files)
				case "npm-content":
					for rel, info := range files {
						if !contentAddress(ctx, filepath.Join(path, rel), rel, info) {
							t.cache = false
							break
						}
					}
				}
			}
			for _, h := range headers {
				if ctx.Err() != nil {
					return t, ctx.Err()
				}
				if h.sensitive || !h.checked && tempSecret(filepath.Join(path, h.rel), h.FileInfo) {
					t.wholeBlocked = true
					t.cache = false
					break
				}
			}
		}
	}
	if ctx.Err() != nil {
		return t, ctx.Err()
	}
	for _, child := range candidates {
		if slices.ContainsFunc(t.blocks, func(b tempPart) bool { return contains(b.path, child) }) {
			continue
		}
		k := tempBlock(child)
		if k == "" {
			k = "go"
		}
		if !realDir(child) || !blockShape(k, child) || tempTracked(ctx, child, path) || runtimeAncestor(child, path) {
			continue
		}
		block, e := measureTemp(context.WithValue(ctx, tempContainer{}, path), child, now, false, k)
		if e == nil && block.buckets == 256 && !block.wholeBlocked && !block.unsafeGit && block.free > 0 {
			if block.cache && block.objects > 0 {
				t.blocks = append(t.blocks, tempPart{child, k, block})
			} else {
				t.manual = append(t.manual, tempPart{child, k, block})
			}
		}
	}
	return t, err
}

func appendTemps(s *scanner, sel *Selection) {
	resolveTemps(s)
	// Creation evidence only grants the optional manual fallback.
	seen := map[string]bool{}
	for _, v := range s.temps {
		seen[v.Path] = true
	}
	for _, base := range s.inventoryRoots {
		if base == "/" || base == s.home || personalName(s.home, base) != "" || heldMac(s.home, base) || !realDir(base) {
			continue
		}
		dirs, _ := os.ReadDir(base)
		for _, d := range dirs {
			if s.ctx.Err() != nil {
				return
			}
			if !d.IsDir() {
				continue
			}
			root := filepath.Join(base, d.Name())
			if seen[root] || !tempLocation(root) || runtimeName(root) {
				continue
			}
			seen[root] = true
			s.temps = append(s.temps, Item{Path: root, Project: Project{Name: d.Name(), Root: root}})
		}
	}
	// One temporary tree at a time, even on large machines.
	sessions := map[string]tempRecord{}
	for _, v := range s.temps {
		if s.ctx.Err() != nil {
			return
		}
		if personalName(s.home, v.Path) != "" || heldMac(s.home, v.Path) || contains(v.Path, s.home) || v.Session != "" && contains(v.Path, v.Session) {
			continue
		}
		if sel != nil && !slices.Contains(sel.Paths, v.Path) {
			continue
		}
		var items []Item
		if s.preview != nil {
			items = displayTemps(s.ctx, v, sessions)
		} else {
			items = tempItems(s.ctx, v, tempNow, sessions)
		}
		for _, item := range items {
			s.result.Items = append(s.result.Items, item)
			s.result.TotalBytes += item.Size.Bytes
		}
	}
}

type tempRecord struct {
	changed   syscall.Timespec
	creations []creation
}

func tempItems(ctx context.Context, v Item, clock func() time.Time, sessions map[string]tempRecord) []Item {
	root := v.Path
	now := clock()
	born := birth(root)
	if !tempLocation(root) || born.IsZero() || stampTemp(root, true).Inode == 0 || !realDir(root) || runtimeData(root) {
		return nil
	}
	t, err := inspectTemp(ctx, root, now, false)
	if err != nil {
		return nil
	}
	var session os.FileInfo
	if len(t.manual) > 0 && v.Session != "" && v.CreatedAt != nil && !born.Before(*v.CreatedAt) && !v.LastActivity.After(now.Add(-24*time.Hour)) {
		session = manualSession(ctx, v, sessions, born)
	}
	if session == nil {
		t.manual = nil
	}
	v.ActivityRoot = root
	v.Kind = Build
	v.StorageKind = "agent-temp"
	v.InteractiveOnly = true
	v.StrictOccupancy = true
	var out []Item
	makeItem := func(v Item, part tempPart) {
		tree := part.tree
		v.Path = part.path
		v.TempKind = part.kind
		v.Rebuildable = tree.cache
		v.DeleteMode = Permanent
		v.Notice = "只清理临时目录中的可重建产物 · " + part.kind
		if !tree.cache {
			v.DeleteMode = Trash
			v.Notice = tempManualNotice
		}
		if tree.cache {
			v.LastActivity = time.Time{}
		}
		if t.latest.After(v.LastActivity) {
			v.LastActivity = t.latest
		}
		v.ProjectActivity = v.LastActivity.UTC().Format(time.RFC3339Nano)
		v.interactiveIdle = v.Rebuildable
		v.ID = v.PathID()
		v.Size = Size{Bytes: tree.bytes, Freeable: &tree.free, Status: "complete"}
		v.Fingerprint, err = check.Capture(v.Path)
		if err != nil {
			return
		}
		proof := &tempProof{root: root, session: v.Session, digest: tree.digest}
		proof.verify = func(ctx context.Context, item Item, stage string) error {
			if !tempLocation(root) || stampTemp(root, true).Inode == 0 || item.Path != v.Path || item.DeleteMode != v.DeleteMode || !realDir(root) || !birth(root).Equal(born) {
				return tempChanged
			}
			if !tree.cache {
				f, e := os.Lstat(v.Session)
				if e != nil || !os.SameFile(f, session) || f.Sys().(*syscall.Stat_t).Ctimespec != session.Sys().(*syscall.Stat_t).Ctimespec {
					return tempChanged
				}
			}
			ctx = context.WithValue(ctx, tempContainer{}, root)
			if stage == "" {
				if !realDir(v.Path) || runtimeAncestor(v.Path, root) || tempTracked(ctx, v.Path, root) || !blockShape(part.kind, v.Path) {
					return tempChanged
				}
				if len(t.blocks)+len(t.manual) > 1 {
					cur, e := measureTemp(ctx, v.Path, clock(), false, part.kind)
					if e != nil || cur.digest != tree.digest || cur.cache != tree.cache || cur.wholeBlocked || cur.unsafeGit || !cur.latest.Equal(tree.latest) {
						return tempChanged
					}
					return nil
				}
			}
			if stage != "" {
				c, e := measureTemp(context.WithValue(ctx, tempOriginal{}, v.Path), stage, clock(), true, part.kind)
				if e != nil || c.cache != tree.cache || c.wholeBlocked || c.unsafeGit || c.digest != tree.digest {
					return tempChanged
				}
				return nil
			}
			cur, e := inspectTemp(ctx, root, clock(), false)
			if !slices.ContainsFunc(append(cur.blocks, cur.manual...), func(b tempPart) bool {
				return b.path == v.Path && b.tree.cache == tree.cache && b.tree.digest == tree.digest
			}) {
				return tempChanged
			}
			if e != nil || cur.wholeBlocked != t.wholeBlocked || cur.digest != t.digest || !cur.latest.Equal(t.latest) {
				return tempChanged
			}
			return nil
		}
		v.temp = proof
		out = append(out, v)
	}
	for _, part := range t.blocks {
		makeItem(v, part)
	}
	if t.bytes >= 100<<20 || t.omittedRuntime && filepath.Dir(root) == "/private/tmp" {
		if row, ok := remainderItem(ctx, v, out, clock); ok {
			return append(out, row)
		}
	}
	for _, part := range t.manual {
		makeItem(v, part)
	}
	return out
}

// Open one component relative to the already checked parent. This avoids
// repeatedly resolving the entire ancestry of deep package trees.
func walkTemp(ctx context.Context, root *os.Root, estimate bool, visit fs.WalkDirFunc) error {
	f, e := root.Open(".")
	if e != nil {
		return e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil {
		return e
	}
	if e = visit(".", fs.FileInfoToDirEntry(st), nil); e != nil {
		return e
	}
	return walkTempDir(ctx, root, int(f.Fd()), ".", estimate, visit)
}
func walkTempDir(ctx context.Context, root *os.Root, fd int, rel string, estimate bool, visit fs.WalkDirFunc) error {
	entries, e := readMetadataFD(ctx, fd, nil, estimate, true)
	if e != nil || slices.ContainsFunc(entries, func(d fs.DirEntry) bool { return d.Type()&os.ModeSymlink != 0 }) {
		entries, e = fs.ReadDir(root.FS(), rel)
		if e != nil {
			return e
		}
	} else {
		slices.SortFunc(entries, func(a, b os.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	}
	for _, entry := range entries {
		name := entry.Name()
		child := name
		if rel != "." {
			child = rel + "/" + name
		}
		if e = visit(child, entry, nil); e != nil {
			if e == fs.SkipDir && entry.IsDir() {
				continue
			}
			return e
		}
		if !entry.IsDir() {
			continue
		}
		next, err := unix.Openat(fd, name, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		if err != nil {
			return err
		}
		var stat unix.Stat_t
		info, err := entry.Info()
		if err != nil || unix.Fstat(next, &stat) != nil || stat.Ino != info.Sys().(*syscall.Stat_t).Ino || stat.Dev != info.Sys().(*syscall.Stat_t).Dev {
			unix.Close(next)
			return tempChanged
		}
		err = walkTempDir(ctx, root, next, child, estimate, visit)
		unix.Close(next)
		if err != nil {
			return err
		}
	}
	return nil
}

func manualSession(ctx context.Context, v Item, sessions map[string]tempRecord, born time.Time) os.FileInfo {
	session, err := os.Lstat(v.Session)
	if err != nil || !session.Mode().IsRegular() || session.Sys().(*syscall.Stat_t).Uid != uint32(os.Getuid()) {
		return nil
	}
	// The persisted index is a hint. Reconstruct creation from the actual
	// session before granting authority, even when size and mtime match.
	record, known := sessions[v.Session]
	changed := session.Sys().(*syscall.Stat_t).Ctimespec
	if !known {
		table, _, e := readRecord(ctx, Item{Path: v.Session, Agent: v.Agent}, recordTable{})
		if e == nil {
			record = tempRecord{changed: changed, creations: table.Creations}
		}
		sessions[v.Session] = record
	}
	if record.changed != changed || !slices.ContainsFunc(record.creations, func(a creation) bool {
		return matchesCreation(a, v.Path) && a.At.Equal(*v.CreatedAt) && !born.After(a.Finished) && creationConfirmed(a, v.Path)
	}) {
		return nil
	}
	return session
}

// Application bundles and browser profile trees are not test outputs.
func runtimeName(path string) bool {
	name := strings.ToLower(filepath.Base(path))
	if strings.HasSuffix(name, ".app") || strings.HasSuffix(name, ".bundle") || strings.HasSuffix(name, ".framework") {
		return true
	}
	switch name {
	case ".git", ".mozilla", ".ssh", ".claude", ".codex", "user data", "browser-data", "browser-profile", "chrome-profile", "firefox-profile", "profiles", "indexeddb", "local storage", "session storage", "sessions", "logs", "settings", ".t3":
		return true
	}
	return false
}
func runtimeAncestor(path, root string) bool {
	for p := path; contains(root, p); p = filepath.Dir(p) {
		if runtimeData(p) {
			return true
		}
	}
	return false
}
func runtimeData(path string) bool {
	return runtimeName(path) || marker(path, "Local State", "places.sqlite", "Login Data", "Cookies", "Preferences", "prefs.js")
}

func agentDataName(name string) bool {
	switch strings.ToLower(name) {
	case ".claude", ".codex", ".t3", "sessions", ".credentials.json", "auth.json":
		return true
	}
	return false
}
