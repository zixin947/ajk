package dupes

import (
	"archive/zip"
	"bufio"
	"compress/flate"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/nwaples/rardecode/v2"
)

var volumes = regexp.MustCompile(`\.part\d+\.rar$|\.[rsz]\d\d$|\.\d{3}$`)

// volume says that a file is one part of a set, which is worthless alone.
func (f *finder) volume(low string) bool {
	if volumes.MatchString(low) {
		return true
	}
	stem := strings.TrimSuffix(strings.TrimSuffix(low, ".rar"), ".zip")
	return stem != low && (f.byLow[stem+".r00"] != nil || f.byLow[stem+".z01"] != nil)
}

// entry is where an archive puts a member, in the form of a listed path.
func entry(name string) string {
	return strings.ToLower(strings.ReplaceAll(strings.TrimPrefix(path.Clean(strings.ReplaceAll(name, `\`, "/")), "/"), "/", `\`))
}

// members reads an archive. want says whether the content of a size matters.
// strict says that nothing is lost with the archive but these members.
func members(ctx context.Context, p string, want func(int64) bool) (out []member, strict bool, err error) {
	defer func() {
		// A damaged archive must not end the program.
		if r := recover(); r != nil {
			err = fmt.Errorf("panic %v", r)
		}
	}()
	names := map[string]bool{}
	add := func(name string, size int64, r io.Reader) error {
		k := entry(name)
		if names[k] {
			return fmt.Errorf("two entries named %s", name)
		}
		names[k] = true
		m := member{name: name, size: size}
		if size > 0 && want(size) {
			if m.h, err = sum(ctx, r, nil); err != nil {
				return err
			}
		}
		out = append(out, m)
		return ctx.Err()
	}
	switch strings.ToLower(filepath.Ext(p)) {
	case ".zip":
		z, err := zip.OpenReader(p)
		if err != nil {
			return nil, false, err
		}
		defer z.Close()
		starts := map[int64]int64{}
		strict = z.Comment == ""
		// Read each deflated stream just once. zip.File.Open still checks
		// the length and CRC; count bytes actually consumed by flate as
		// well, so extra data after the stream cannot go unnoticed. The
		// entries are read sequentially and share one inflater and buffer.
		counter := &counted{ctx: ctx, r: bufio.NewReaderSize(nil, 1<<16)}
		var inflater io.ReadCloser
		z.RegisterDecompressor(zip.Deflate, func(raw io.Reader) io.ReadCloser {
			counter.r.Reset(raw)
			counter.n = 0
			if inflater == nil || inflater.(flate.Resetter).Reset(counter, nil) != nil {
				inflater = flate.NewReader(counter)
			}
			return inflater
		})
		for _, f := range z.File {
			at, err := f.DataOffset()
			if err != nil {
				return nil, false, err
			}
			starts[at] = int64(f.CompressedSize64)
			strict = strict && len(f.Extra) <= 128
			if f.UncompressedSize64 == 0 && f.CompressedSize64 > 2 || f.FileInfo().IsDir() && f.UncompressedSize64 > 0 {
				strict = false
			}
			switch f.Method {
			case zip.Store:
				strict = strict && f.CompressedSize64 == f.UncompressedSize64
			case zip.Deflate:
			default:
				strict = false
			}
			if f.FileInfo().IsDir() {
				// File.Open treats directory entries as empty regardless
				// of their payload. Only accept an empty stream here.
				if strict && f.Method == zip.Deflate {
					raw, e := f.OpenRaw()
					var end [2]byte
					strict = e == nil && f.CompressedSize64 == 2
					if strict {
						_, e = io.ReadFull(raw, end[:])
						strict = e == nil && end == [2]byte{3, 0}
					}
				}
				continue
			}
			r, err := f.Open()
			if err != nil {
				return nil, false, err
			}
			err = add(f.Name, int64(f.UncompressedSize64), r)
			if strict && err == nil && f.Method == zip.Deflate {
				if out[len(out)-1].h == "" {
					// Even members not needed for comparison must end
					// exactly where the archive says they end.
					_, err = io.Copy(io.Discard, stoppable{ctx: ctx, r: r})
				}
				strict = err == nil && counter.n == int64(f.CompressedSize64)
			}
			r.Close()
			if err != nil {
				return nil, false, err
			}
		}
		strict = strict && accounted(p, starts) == nil
	case ".rar":
		z, err := rardecode.OpenReader(p)
		if err != nil {
			return nil, false, err
		}
		defer z.Close()
		for {
			f, err := z.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				return nil, false, err
			}
			if f.IsDir {
				continue
			}
			if err := add(f.Name, f.UnPackedSize, z); err != nil {
				return nil, false, err
			}
		}
		if len(z.Volumes()) > 1 {
			return nil, false, errors.New("a set of volumes")
		}
		strict = accountedRAR(p, nil) == nil
	default:
		return nil, false, errors.New("not an archive")
	}
	return out, strict, nil
}

// accounted says that every byte of a zip belongs to an entry it lists. Only
// then does having the entries mean that nothing is lost with the archive.
func accounted(p string, starts map[int64]int64) error {
	f, err := os.Open(p)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	odd := func(at int64) error { return fmt.Errorf("unlisted bytes at %d", at) }
	var b [46]byte
	le := binary.LittleEndian
	at := int64(0)
	for {
		if _, err := f.ReadAt(b[:30], at); err != nil {
			return odd(at)
		}
		sig := le.Uint32(b[:])
		if sig == 0x02014b50 {
			break
		}
		if sig != 0x04034b50 || le.Uint16(b[28:]) > 128 {
			return odd(at)
		}
		data := at + 30 + int64(le.Uint16(b[26:])) + int64(le.Uint16(b[28:]))
		n, ok := starts[data]
		if !ok {
			return odd(at)
		}
		delete(starts, data)
		next := data + n
		if le.Uint16(b[6:])&8 != 0 {
			// A descriptor follows, in one of four shapes.
			found := false
			for _, k := range []int64{16, 12, 24, 20} {
				var s [4]byte
				if _, err := f.ReadAt(s[:], next+k); err == nil {
					if v := le.Uint32(s[:]); v == 0x04034b50 || v == 0x02014b50 {
						next, found = next+k, true
						break
					}
				}
			}
			if !found {
				return odd(next)
			}
		}
		at = next
	}
	if len(starts) > 0 {
		return odd(at)
	}
	for {
		n, err := f.ReadAt(b[:], at)
		if n < 4 {
			return fmt.Errorf("no end: %w", err)
		}
		switch le.Uint32(b[:]) {
		case 0x02014b50:
			if n < 46 || le.Uint16(b[32:]) != 0 {
				return odd(at)
			}
			at += 46 + int64(le.Uint16(b[28:])) + int64(le.Uint16(b[30:]))
		case 0x06064b50:
			if n < 12 || le.Uint64(b[4:]) != 44 {
				return odd(at)
			}
			at += 56
		case 0x07064b50:
			at += 20
		case 0x06054b50:
			if at+22 != st.Size() {
				return odd(at + 22)
			}
			return nil
		default:
			return odd(at)
		}
	}
}

// accountedRAR walks the blocks of a RAR5 archive for the same reason. It tells
// each about the entries on the way.
func accountedRAR(p string, each func(name string, size int64)) error {
	f, err := os.Open(p)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	sig := make([]byte, 8)
	if _, err := io.ReadFull(f, sig); err != nil || string(sig) != "Rar!\x1a\x07\x01\x00" {
		return errors.New("not RAR5")
	}
	at := int64(8)
	for at >= 0 && at < st.Size() {
		if _, err := f.Seek(at, io.SeekStart); err != nil {
			return err
		}
		r := bufio.NewReaderSize(f, 4096)
		if _, err := r.Discard(4); err != nil {
			return err
		}
		size, err := binary.ReadUvarint(r)
		if err != nil || size == 0 || size > 2<<20 {
			return fmt.Errorf("bad block at %d", at)
		}
		vint := int64(1)
		for v := size; v >= 128; v >>= 7 {
			vint++
		}
		head := make([]byte, size)
		if _, err := io.ReadFull(r, head); err != nil {
			return err
		}
		q := strings.NewReader(string(head))
		kind, _ := binary.ReadUvarint(q)
		flags, _ := binary.ReadUvarint(q)
		var extra, data uint64
		if flags&1 != 0 {
			extra, _ = binary.ReadUvarint(q)
		}
		if flags&2 != 0 {
			data, _ = binary.ReadUvarint(q)
		}
		if data > uint64(st.Size()) {
			return fmt.Errorf("bad block at %d", at)
		}
		at += 4 + vint + int64(size) + int64(data)
		switch kind {
		case 1:
			if a, _ := binary.ReadUvarint(q); a&1 != 0 {
				return errors.New("one volume of a set")
			}
		case 2:
			if extra > 256 {
				return errors.New("a large extra record")
			}
			ff, _ := binary.ReadUvarint(q)
			n, _ := binary.ReadUvarint(q)
			if (ff&1 != 0 || n == 0) && data > 0 {
				return errors.New("an empty entry holds data")
			}
			if each != nil && ff&1 == 0 {
				if ff&8 != 0 || n > 1<<50 {
					return errors.New("an entry of unknown size")
				}
				q := strings.NewReader(string(head))
				for range 2 {
					binary.ReadUvarint(q)
				}
				if flags&1 != 0 {
					binary.ReadUvarint(q)
				}
				if flags&2 != 0 {
					binary.ReadUvarint(q)
				}
				name := blockName(q)
				if name == "" {
					return errors.New("an entry without a name")
				}
				each(name, int64(n))
			}
		case 3:
			// Quick open and recovery records repeat what is there already.
			if n := blockName(q); n != "QO" && n != "RR" || extra > 256 {
				return errors.New("a comment, stream or permission record")
			}
		case 5:
			if at != st.Size() {
				return fmt.Errorf("unlisted bytes at %d", at)
			}
			return nil
		default:
			return fmt.Errorf("block type %d", kind)
		}
	}
	return errors.New("no end")
}

// blockName reads the name of a file or service header after its common part.
func blockName(q *strings.Reader) string {
	flags, _ := binary.ReadUvarint(q)
	binary.ReadUvarint(q) // unpacked size
	binary.ReadUvarint(q) // attributes
	if flags&2 != 0 {
		q.Seek(4, io.SeekCurrent)
	}
	if flags&4 != 0 {
		q.Seek(4, io.SeekCurrent)
	}
	binary.ReadUvarint(q) // method
	binary.ReadUvarint(q) // system
	n, err := binary.ReadUvarint(q)
	if err != nil || n > 1024 {
		return ""
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(q, b); err != nil {
		return ""
	}
	return string(b)
}

type counted struct {
	ctx context.Context
	r   *bufio.Reader
	n   int64
}

func (c *counted) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

func (c *counted) ReadByte() (byte, error) {
	b, err := c.r.ReadByte()
	if err == nil {
		c.n++
	}
	return b, err
}
