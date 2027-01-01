package dupes

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/zixin947/ajk/internal/scan"
	"golang.org/x/sys/windows"
)

// A scan still inventories the live tree. Only expensive content measurements
// survive: no paths, user text, cleanup choices, or decisions about what stays.
// Rebuild the index from entries used in the current pass so changes or removed
// files don't accumulate. An interrupted scan never replaces a complete index.
const (
	cacheVersion = "windows-hashes-v1"
	cacheLimit   = 12 << 20
	maxDigests   = 65536
)

type hashCache struct {
	dir, name   string
	volume      uint32
	mu          sync.Mutex
	old, next   map[string]string
	count, hits int
	dirty       bool
}

// The cache itself may not exist yet. Compare its nearest existing parent
// with the resolved project roots, including when TEMP uses an 8.3 alias.
// Only use this for comparison; openHashes still checks the original path.
func cacheLocation(cache string) string {
	if !scan.LocalProject(cache) {
		return ""
	}
	dir := filepath.Join(cache, cacheVersion)
	for p := dir; ; p = filepath.Dir(p) {
		st, err := os.Lstat(p)
		if os.IsNotExist(err) && p != filepath.Dir(p) {
			continue
		}
		if err != nil || !st.IsDir() {
			return ""
		}
		real, err := scan.ResolvePath(p)
		if err != nil || !scan.LocalProject(real) {
			return ""
		}
		return strings.ToLower(filepath.Join(long(real), dir[len(p):]))
	}
}

func openHashes(root, cache string, quick bool) *hashCache {
	dir := filepath.Join(cache, cacheVersion)
	if !filepath.IsAbs(cache) || strings.HasPrefix(cache, `\\`) ||
		under(strings.ToLower(root), strings.ToLower(dir)) {
		return nil
	}
	// Require local NTFS change times and stable volume/file identifiers.
	for _, path := range []string{root, dir} {
		volume := filepath.VolumeName(path)
		if len(volume) != 2 || windows.GetDriveType(windows.StringToUTF16Ptr(volume+`\`)) != windows.DRIVE_FIXED {
			return nil
		}
	}
	d, err := os.Open(root)
	if err != nil {
		return nil
	}
	defer d.Close()
	rootInfo, err := d.Stat()
	if err != nil {
		return nil
	}
	var fsname [32]uint16
	var volume uint32
	if windows.GetVolumeInformationByHandle(windows.Handle(d.Fd()), nil, 0, &volume, nil, nil, &fsname[0], uint32(len(fsname))) != nil ||
		windows.UTF16ToString(fsname[:]) != "NTFS" || volume == 0 {
		return nil
	}
	// Never follow a junction to put application data inside a scanned project.
	for p := dir; p != filepath.Dir(p); p = filepath.Dir(p) {
		st, e := os.Lstat(p)
		if os.IsNotExist(e) {
			continue
		}
		if e != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 || os.SameFile(st, rootInfo) {
			return nil
		}
	}
	// A quick scan must not evict the full hashes of the deep scan, or vice versa.
	name := fmt.Sprintf("%x.idx", sha256.Sum256([]byte(strings.ToLower(root))))
	if quick {
		name = "quick-" + name
	}
	c := &hashCache{dir: dir, name: name, volume: volume, next: map[string]string{}}
	p := filepath.Join(dir, c.name)
	st, err := os.Lstat(p)
	if os.IsNotExist(err) {
		return c
	}
	if err != nil || !st.Mode().IsRegular() || distant(st) {
		return nil
	}
	if st.Size() > cacheLimit || st.Size() <= sha256.Size {
		return c
	}
	f, err := os.Open(p)
	if err != nil {
		return c
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, cacheLimit+1))
	if err != nil || int64(len(data)) != st.Size() {
		return c
	}
	body := data[sha256.Size:]
	check := sha256.Sum256(body)
	if bytes.Equal(check[:], data[:sha256.Size]) {
		var entries map[string]string
		if json.Unmarshal(body, &entries) == nil && len(entries) <= maxDigests {
			c.old = entries
		}
	}
	return c
}

// A path and a timestamp alone miss replacements and restored mtimes. The
// change time is NTFS FileBasicInfo.ChangeTime, not last access time.
func (c *hashCache) key(x *file, id state, kind string) string {
	if c == nil || id.volume != c.volume || id.id == 0 || id.changed <= 0 || id.links != 1 || id.size != x.size || x.bad {
		return ""
	}
	k := fmt.Sprintf("%s:%d:%d:%d:%d:%d:%d", kind, id.volume, id.id, id.changed, x.raw, x.mod, x.size)
	return fmt.Sprintf("%x", sha256.Sum256([]byte(k)))
}

func (c *hashCache) get(key string, count int) string {
	if key == "" || count <= 0 || count > maxDigests {
		return ""
	}
	h := c.old[key]
	if len(h) != count*sha256.Size*2 {
		return ""
	}
	if _, err := hex.DecodeString(h); err != nil {
		return ""
	}
	return h
}

func (c *hashCache) put(key, h string) {
	if key == "" || h == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	n := len(h) / (sha256.Size * 2)
	if _, ok := c.next[key]; ok || c.count+n > maxDigests {
		return
	}
	c.next[key] = h
	c.count += n
	if c.old[key] == h {
		c.hits += n
	} else {
		c.dirty = true
	}
}

func (c *hashCache) save() {
	if c == nil || !c.dirty && len(c.next) == len(c.old) {
		return
	}
	data, err := json.Marshal(c.next)
	if err != nil || len(data)+sha256.Size > cacheLimit || os.MkdirAll(c.dir, 0700) != nil {
		return
	}
	dir, err := os.OpenRoot(c.dir)
	if err != nil {
		return
	}
	defer dir.Close()
	name := ".writing-" + rand.Text()
	f, err := dir.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return
	}
	defer dir.Remove(name)
	check := sha256.Sum256(data)
	_, err = f.Write(check[:])
	if err == nil {
		_, err = f.Write(data)
	}
	if e := f.Close(); err == nil && e == nil {
		_ = dir.Rename(name, c.name)
	}
}

// Compare a freshly read directory of members with the order, names and
// lengths which were verified. Never persist member paths or a partial proof.
func memberIndex(list []member) string {
	h := sha256.New()
	for _, m := range list {
		fmt.Fprintf(h, "%d:%s:%d;", len(m.name), m.name, m.size)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func (f *finder) scanMembers(a *archive, want func(int64) bool) ([]member, bool, error) {
	read := func() ([]member, bool, error) { return members(f.ctx, a.f.path, want) }
	if f.cache == nil || f.ctx.Err() != nil {
		return read()
	}
	before, ok := unchanged(a.f)
	if !ok {
		return read()
	}
	key := f.cache.key(a.f, before, "members")
	if key == "" {
		return read()
	}
	const width = sha256.Size * 2
	if f.cache.old[key] != "" {
		list := a.m
		if list == nil {
			var err error
			list, err = index(a.f.path)
			if err != nil {
				return read()
			}
		}
		packed := f.cache.get(key, 1+len(list))
		if len(packed) >= width && packed[:width] == memberIndex(list) {
			// The quick scanner fills m.h with a sample guess. Return a
			// separate slice, so no cached proof ever overwrites its marks.
			ms := append([]member(nil), list...)
			for i := range ms {
				ms[i].h = ""
				if ms[i].size > 0 && want(ms[i].size) {
					ms[i].h = packed[(i+1)*width : (i+2)*width]
				}
			}
			if after, ok := unchanged(a.f); ok && before == after {
				f.cache.put(key, packed)
				return ms, true, nil
			}
			return nil, false, errChanged
		}
	}
	ms, strict, err := read()
	if err != nil || !strict || len(ms) == 0 || len(ms) >= maxDigests {
		return ms, strict, err
	}
	if after, ok := unchanged(a.f); !ok || before != after {
		return nil, false, errChanged
	}
	var packed strings.Builder
	packed.Grow((len(ms) + 1) * width)
	packed.WriteString(memberIndex(ms))
	for _, m := range ms {
		switch {
		case m.size == 0:
			packed.WriteString(strings.Repeat("0", width))
		case len(m.h) == width:
			packed.WriteString(m.h)
		default:
			return ms, strict, nil
		}
	}
	f.cache.put(key, packed.String())
	return ms, strict, nil
}
