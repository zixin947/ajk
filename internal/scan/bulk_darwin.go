package scan

import (
	"context"
	"encoding/binary"
	"errors"
	"io/fs"
	"os"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

// Packed order from sys/attr.h and getattrlist(2). FSOPT_PACK_INVAL_ATTRS
// fixes offsets within a group, but directory and file groups are exclusive.
const (
	commonMask = 0xa2060e0b // returned, error, name, device, type, birth, mtime, ctime, mode, flags, file ID
	fileMask   = 0x201      // link count and data length
	dirMask    = 4          // mount status
	dirRecord  = 112        // smallest record: a folder with its mount status
	fileRecord = 128        // a file adds its length and extended flags
)

var unsupported = errors.New("unsupported directory attributes")
var buffers = sync.Pool{New: func() any { return new([64 << 10]byte) }}

type metadata struct {
	shared  bool
	private int64
	name    string
	mode    fs.FileMode
	stat    syscall.Stat_t
}

func (m *metadata) privateSize() int64         { return m.private }
func (m *metadata) Name() string               { return m.name }
func (m *metadata) Type() fs.FileMode          { return m.mode.Type() }
func (m *metadata) Mode() fs.FileMode          { return m.mode }
func (m *metadata) IsDir() bool                { return m.mode.IsDir() }
func (m *metadata) Info() (fs.FileInfo, error) { return m, nil }
func (m *metadata) Sys() any                   { return &m.stat }
func (m *metadata) Size() int64                { return m.stat.Size }
func (m *metadata) ModTime() time.Time         { return time.Unix(m.stat.Mtimespec.Sec, m.stat.Mtimespec.Nsec) }

func decodeEntry(b []byte) (*metadata, error) {
	le := binary.LittleEndian
	if len(b) < dirRecord || le.Uint32(b[4:])&commonMask != commonMask || le.Uint32(b[24:]) != 0 {
		return nil, unsupported
	}
	off := 28 + int(int32(le.Uint32(b[28:])))
	size := int(le.Uint32(b[32:]))
	if off < dirRecord || size < 2 || off+size > len(b) || b[off+size-1] != 0 {
		return nil, unsupported
	}
	name := string(b[off : off+size-1])
	if name == "." || name == ".." || strings.ContainsAny(name, "/\x00") {
		return nil, unsupported
	}
	m := &metadata{name: name}
	m.stat.Dev = int32(le.Uint32(b[36:]))
	m.stat.Birthtimespec = syscall.Timespec{Sec: int64(le.Uint64(b[44:])), Nsec: int64(le.Uint64(b[52:]))}
	m.stat.Mtimespec = syscall.Timespec{Sec: int64(le.Uint64(b[60:])), Nsec: int64(le.Uint64(b[68:]))}
	m.stat.Ctimespec = syscall.Timespec{Sec: int64(le.Uint64(b[76:])), Nsec: int64(le.Uint64(b[84:]))}
	m.mode = fs.FileMode(le.Uint32(b[92:])).Perm()
	m.stat.Flags = le.Uint32(b[96:])
	m.stat.Ino = le.Uint64(b[100:])
	switch le.Uint32(b[40:]) {
	case 1:
		if off < fileRecord || le.Uint32(b[16:])&fileMask != fileMask {
			return nil, unsupported
		}
		n := le.Uint32(b[108:])
		if n == 0 || n > 65535 {
			return nil, unsupported
		}
		m.stat.Nlink = uint16(n)
		m.private = -1
		if le.Uint32(b[20:])&0x200 != 0 {
			m.shared = le.Uint64(b[120:])&1 != 0 // EF_MAY_SHARE_BLOCKS
		}
		m.stat.Size = int64(le.Uint64(b[112:]))
		if m.stat.Size < 0 {
			return nil, unsupported
		}
	case 2:
		if le.Uint32(b[12:])&dirMask == 0 || le.Uint32(b[108:])&1 != 0 {
			return nil, unsupported
		}
		m.mode |= fs.ModeDir
	case 5:
		m.mode |= fs.ModeSymlink
	default:
		return nil, unsupported
	}
	return m, nil
}
func fastRead(path string) ([]os.DirEntry, error) {
	if err := localDirectory(path); err != nil {
		return nil, err
	}
	entries, err := bulkRead(path)
	if err != nil {
		return os.ReadDir(path)
	}
	return entries, nil
}
func bulkRead(path string) ([]os.DirEntry, error) {
	return readChecked(path, nil)
}
func readChecked(path string, beforeCheck func()) ([]os.DirEntry, error) {
	return readMetadata(context.Background(), path, beforeCheck, true)
}

// Discovery needs source mtimes, but never needs allocation details.
func sourceContext(ctx context.Context, path string) ([]os.DirEntry, error) {
	entries, e := readMetadata(ctx, path, nil, false)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if e != nil {
		return os.ReadDir(path)
	}
	return entries, nil
}
func readMetadata(ctx context.Context, path string, beforeCheck func(), estimate bool) ([]os.DirEntry, error) {
	fd, e := unix.Open(path, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if e != nil {
		return nil, e
	}
	defer unix.Close(fd)
	return readMetadataFD(ctx, fd, beforeCheck, estimate, false)
}

func readMetadataFD(ctx context.Context, fd int, beforeCheck func(), estimate, owner bool) ([]os.DirEntry, error) {
	var before, after unix.Stat_t
	if e := unix.Fstat(fd, &before); e != nil {
		return nil, e
	}
	buf := buffers.Get().(*[64 << 10]byte)
	defer buffers.Put(buf)
	attrs := [6]uint32{5, commonMask, 0, dirMask, fileMask, 0x200} // ATTR_CMNEXT_EXT_FLAGS
	if owner {
		attrs[1] |= 0x8000
	} // ATTR_CMN_OWNERID
	var result []os.DirEntry
	for {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		n, _, errno := syscall.Syscall6(unix.SYS_GETATTRLISTBULK, uintptr(fd), uintptr(unsafe.Pointer(&attrs)), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 8|32, 0)
		runtime.KeepAlive(buf)
		if errno != 0 {
			return nil, errno
		}
		if n == 0 {
			break
		}
		b := buf[:]
		for ; n > 0; n-- {
			if len(b) < 4 {
				return nil, unsupported
			}
			length := int(binary.LittleEndian.Uint32(b))
			if length < dirRecord || length > len(b) {
				return nil, unsupported
			}
			record := b[:length]
			var uid uint32
			if owner {
				// OWNERID precedes ACCESSMASK. Shift the fixed prefix to reuse
				// the existing decoder without moving variable-length filenames.
				le := binary.LittleEndian
				if length < dirRecord+4 || le.Uint32(record[4:])&0x8000 == 0 {
					return nil, unsupported
				}
				uid = le.Uint32(record[92:])
				copy(record[4:96], record[:92])
				record = record[4:]
				le.PutUint32(record[28:], le.Uint32(record[28:])-4)
			}
			m, e := decodeEntry(record)
			if e != nil {
				return nil, e
			}
			if owner {
				m.stat.Uid = uid
			}
			if estimate && m.shared {
				m.private = privateBytes(fd, m)
			}
			result = append(result, m)
			b = b[length:]
		}
	}
	if beforeCheck != nil {
		beforeCheck()
	}
	if unix.Fstat(fd, &after) != nil || before.Mtim != after.Mtim || before.Ctim != after.Ctim {
		return nil, unsupported
	}
	return result, nil
}

func init() {
	readFolder = fastRead
	cancellableRead = func(ctx context.Context, path string) ([]os.DirEntry, error) {
		if e := localDirectory(path); e != nil {
			return nil, e
		}
		entries, e := readMetadata(ctx, path, nil, true)
		if e != nil && ctx.Err() == nil {
			return os.ReadDir(path)
		}
		return entries, e
	}
}

// SF_DATALESS marks a placeholder. Listing a placeholder directory can
// materialize its children, so check before opening it, including on fallback.
func localDirectory(path string) error {
	var st syscall.Stat_t
	if err := syscall.Lstat(path, &st); err != nil {
		return err
	}
	return directoryStatus(st)
}
func directoryStatus(st syscall.Stat_t) error {
	if st.Flags&0x40000000 != 0 || st.Mode&syscall.S_IFMT != syscall.S_IFDIR {
		return unsupported
	}
	return nil
}

// Only query potentially shared large files. Unavailable attributes fall
// back to logical length, while small clones are conservatively discounted.
func privateBytes(fd int, m *metadata) int64 {
	if m.Size() < 32<<10 {
		return 0
	}
	name, e := unix.BytePtrFromString(m.name)
	if e != nil {
		return m.Size()
	}
	attrs := [6]uint32{5, 0x80000000, 0, 0, 0, 8} // returned attributes and private size
	var b [32]byte
	_, _, errno := syscall.Syscall6(unix.SYS_GETATTRLISTAT, uintptr(fd), uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&attrs)), uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), 32|1) // extended, nofollow
	runtime.KeepAlive(name)
	le := binary.LittleEndian
	if errno != 0 || le.Uint32(b[:]) < 32 || le.Uint32(b[20:])&8 == 0 {
		return m.Size()
	}
	return int64(min(uint64(m.Size()), le.Uint64(b[24:])))
}

func sameVolume(a, b string) bool {
	var x, y syscall.Stat_t
	return syscall.Stat(a, &x) == nil && syscall.Stat(b, &y) == nil && x.Dev == y.Dev
}
