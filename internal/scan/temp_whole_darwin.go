package scan

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"hash"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/safety/check"
	"golang.org/x/sys/unix"
)

// Partition the snapshot at independently removable blocks. Their direct
// parents are the only entries whose timestamps our own removals may update.
type remainderSnapshot struct {
	sums    map[string][32]byte
	parents map[string]tempStamp
	hint    TempContents
	latest  time.Time
}

func (s remainderSnapshot) digest() [32]byte {
	h := sha256.New()
	for _, p := range slices.Sorted(maps.Keys(s.sums)) {
		fmt.Fprintf(h, "%q %x\n", p, s.sums[p])
	}
	for _, p := range slices.Sorted(maps.Keys(s.parents)) {
		fmt.Fprintf(h, "%q %v\n", p, s.parents[p])
	}
	return [32]byte(h.Sum(nil))
}
func wholeLocation(root string) bool {
	paths, e := appdir.Resolve()
	if e != nil || !tempLocation(root) || !realDir(root) || runtimeData(root) {
		return false
	}
	for _, p := range []string{paths.Config, paths.Cache, paths.State} {
		if contains(root, p) || contains(p, root) {
			return false
		}
	}
	// A bind-like mount can be on the same device.
	n, err := unix.Getfsstat(nil, unix.MNT_NOWAIT)
	if err != nil || n <= 0 {
		return false
	}
	mounts := make([]unix.Statfs_t, n+1)
	n, err = unix.Getfsstat(mounts, unix.MNT_NOWAIT)
	if err != nil || n <= 0 || n >= len(mounts) {
		return false
	}
	for _, mount := range mounts[:n] {
		if contains(root, tempPath(unix.ByteSliceToString(mount.Mntonname[:]))) {
			return false
		}
	}
	name := strings.ToLower(filepath.Base(root))
	for _, word := range []string{"installer", "installing", "sparkle", "softwareupdate", "chromium", "firefox", "safari", "webkit", "chrome", "sandbox", "apptranslocation"} {
		if strings.Contains(name, word) {
			return false
		}
	}
	return true
}
func readRemainder(ctx context.Context, root string, now time.Time, blocks map[string]bool, changed map[string]tempStamp) (remainderSnapshot, error) {
	s := remainderSnapshot{sums: map[string][32]byte{}, parents: map[string]tempStamp{}}
	if !wholeLocation(root) {
		return s, tempChanged
	}
	base, e := os.Stat(filepath.Dir(root))
	if e != nil {
		return s, e
	}
	dev := base.Sys().(*syscall.Stat_t).Dev
	r, e := os.OpenRoot(root)
	if e != nil {
		return s, e
	}
	defer r.Close()
	sums := map[string]hash.Hash{"": sha256.New()}
	for rel := range blocks {
		s.parents[filepath.Dir(rel)] = tempStamp{}
	}
	public := filepath.Dir(root) == "/private/tmp"
	var active string
	type linked struct {
		left     uint16
		size     int64
		category string
	}
	links := map[uint64]linked{}
	add := func(category string, n int64) {
		switch category {
		case "dependencies":
			s.hint.Dependencies += n
		case "venv":
			s.hint.Environments += n
		case "build":
			s.hint.Build += n
		default:
			s.hint.Other += n
		}
	}
	e = walkTemp(ctx, r, true, func(rel string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		st := info.Sys().(*syscall.Stat_t)
		if !tempOwner(st, dev) || !info.IsDir() && !info.Mode().IsRegular() && info.Mode()&os.ModeSymlink == 0 {
			return tempChanged
		}
		if agentDataName(d.Name()) {
			return tempChanged
		}
		name := strings.ToLower(d.Name())
		switch name {
		case "local state", "login data", "cookies", "places.sqlite", "prefs.js", "user data", "browser-profile", "chrome-profile", "firefox-profile", "profiles.ini", "indexeddb", "session storage", "preferences", "local storage", "profiles", "browser-data", "prefs.sqlite":
			if !public || filepath.Dir(rel) == "." && !info.IsDir() {
				return tempChanged
			}
			s.hint.NestedApp = true
		case "installinfo.plist":
			return tempChanged
		case ".git":
			// uv writes an empty .git sentinel. It cannot contain a gitdir pointer.
			if !info.IsDir() && (!info.Mode().IsRegular() || info.Size() != 0) {
				return tempChanged
			}
		}
		if info.IsDir() && (strings.HasSuffix(name, ".app") || strings.HasSuffix(name, ".framework") || strings.HasSuffix(name, ".bundle")) {
			if !public {
				return tempChanged
			}
			s.hint.NestedApp = true
		}
		if info.IsDir() && (strings.HasSuffix(name, ".pkg") || strings.HasSuffix(rel, ".git/worktrees")) {
			return tempChanged
		}
		if active != "" && !strings.HasPrefix(rel, active+"/") {
			active = ""
		}
		if removed, ok := blocks[rel]; ok {
			if removed || !info.IsDir() {
				return tempChanged
			}
			active = rel
			sums[rel] = sha256.New()
		}
		m, c := info.ModTime().UnixNano(), st.Ctimespec.Nano()
		stamp := tempStamp{st.Ino, c}
		if expected, ok := changed[rel]; ok {
			if stamp != expected {
				return tempChanged
			}
		} else if max(m, c) > now.Add(-24*time.Hour).UnixNano() {
			return tempChanged
		}
		if t := time.Unix(0, max(m, c)); t.After(s.latest) {
			s.latest = t
		}
		if _, parent := s.parents[rel]; parent {
			s.parents[rel] = stamp
			m, c = 0, 0
		}
		h := sums[active]
		var b [56]byte
		if !info.IsDir() {
			binary.LittleEndian.PutUint64(b[48:], uint64(info.Size()))
		}
		for j, v := range []uint64{uint64(len(rel)), st.Ino, uint64(info.Mode()), uint64(m), uint64(c), uint64(st.Flags)} {
			binary.LittleEndian.PutUint64(b[j*8:], v)
		}
		h.Write(b[:])
		h.Write([]byte(rel))
		if info.IsDir() || active != "" {
			return nil
		}
		lower := "/" + strings.ToLower(rel)
		if strings.Contains(lower, "/.git/objects/") || strings.Contains(lower, "/.git/refs/heads/") {
			s.hint.Git = true
		}
		switch filepath.Ext(name) {
		case ".md", ".txt", ".pdf", ".html", ".png", ".jpg", ".log":
			s.hint.Reports = true
		case ".py", ".sh", ".js", ".ts", ".rb", ".pl", ".zsh":
			s.hint.Scripts = true
		case ".db", ".sqlite", ".sqlite3", ".sql":
			s.hint.Database = true
		}
		if sensitiveTempName(name) {
			s.hint.Sensitive = true
		}
		category := ""
		switch {
		case strings.Contains(lower, "/node_modules/") || strings.Contains(lower, "/vendor/"):
			category = "dependencies"
		case strings.Contains(lower, "/.venv/") || strings.Contains(lower, "/venv/") || strings.Contains(lower, "/site-packages/"):
			category = "venv"
		case strings.Contains(lower, "/build/") || strings.Contains(lower, "/dist/") || strings.Contains(lower, "/target/") || strings.Contains(lower, "/cache/"):
			category = "build"
		}
		size := info.Size()
		if meta, ok := info.(*metadata); ok && meta.private >= 0 && meta.shared {
			size = meta.private
		}
		if st.Nlink > 1 {
			l, ok := links[st.Ino]
			if !ok {
				l = linked{st.Nlink, size, category}
			}
			l.left--
			links[st.Ino] = l
			if l.left == 0 {
				add(l.category, l.size)
			}
		} else {
			add(category, size)
		}
		return nil
	})
	if e != nil {
		return s, e
	}
	for rel, removed := range blocks {
		if !removed && sums[rel] == nil {
			return s, tempChanged
		}
	}
	for rel, h := range sums {
		s.sums[rel] = [32]byte(h.Sum(nil))
	}
	return s, nil
}

func remainderItem(ctx context.Context, v Item, parts []Item, clock func() time.Time) (Item, bool) {
	root := v.Path
	if filepath.Dir(root) != "/private/tmp" && v.Session == "" && !marker(root, "go.mod", "package.json", "pyproject.toml", "Cargo.toml") {
		return Item{}, false
	}
	blocks := map[string]bool{}
	var verified int64
	for _, p := range parts {
		rel, err := filepath.Rel(root, p.Path)
		if err != nil || !filepath.IsLocal(rel) || rel == "." {
			return Item{}, false
		}
		blocks[rel] = false
		verified += p.Size.Estimate()
	}
	changed := map[string]tempStamp{}
	snap, e := readRemainder(ctx, root, clock(), blocks, changed)
	if e != nil {
		return Item{}, false
	}
	h := snap.hint
	n := h.Dependencies + h.Environments + h.Build + h.Other
	if n+verified < 100<<20 || n == 0 {
		return Item{}, false
	}
	v.Fingerprint, e = check.Capture(root)
	if e != nil {
		return Item{}, false
	}

	v.TempKind = "remainder"
	v.ID = v.PathID()
	v.DeleteMode = Trash
	v.TempContents = &h
	v.DisplayName = "整个目录的其余部分 · " + filepath.Base(root)
	v.Notice = h.remainderNotice()
	v.Size = Size{Bytes: n, Freeable: &n, Status: "complete"}
	v.LastActivity = snap.latest
	v.ProjectActivity = v.LastActivity.UTC().Format(time.RFC3339Nano)
	v.DefaultSelected = false
	v.Rebuildable = false
	proof := &tempProof{remaining: n + verified, root: root, session: v.Session, digest: snap.digest()}
	proof.verify = func(ctx context.Context, item Item, stage string) error {
		if stage != "" || item.Path != root || item.DeleteMode != Trash || item.DefaultSelected || item.TempKind != "remainder" {
			return tempChanged
		}
		cur, e := readRemainder(ctx, root, clock(), blocks, changed)
		if e != nil || !maps.Equal(cur.parents, snap.parents) || !maps.Equal(cur.sums, snap.sums) {
			return tempChanged
		}
		return nil
	}
	proof.removed = func(i *Item, part Item) {
		rel, err := filepath.Rel(root, part.Path)
		if removed, ok := blocks[rel]; err != nil || !ok || removed || part.ActivityRoot != root || part.DeleteMode != Permanent {
			return
		}
		parent := filepath.Dir(rel)
		stamp := stampTemp(filepath.Join(root, parent), true)
		if stamp.Inode == 0 || stamp.Inode != snap.parents[parent].Inode {
			return
		}
		blocks[rel] = true
		proof.remaining -= part.Size.Estimate()
		delete(snap.sums, rel)
		changed[parent] = stamp
		snap.parents[parent] = stamp
		if parent == "." {
			if fp, e := check.Capture(root); e == nil && fp.Inode == i.Fingerprint.Inode && fp.Device == i.Fingerprint.Device {
				i.Fingerprint = fp
			}
		}
	}
	v.temp = proof
	return v, true
}

const tempRemainderNotice = "手动移入废纸篓，包括未单独清理的分块。大小为估计值，清空废纸篓后才释放空间。"

func (h TempContents) remainderNotice() string {
	if h.NestedApp {
		return "含应用或浏览器资料，请先检查。" + tempRemainderNotice
	}
	return tempRemainderNotice
}
