package scan

import (
	"context"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/csv"
	"encoding/hex"
	"hash"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// Proofs consume their file maps. Keep an independent checklist so even
// a partial or failed proof cannot skip the manual-mode secret check.
type tempHeader struct {
	os.FileInfo
	rel                string
	checked, sensitive bool
}

// A lockfile describes a downloaded archive, not the files currently
// installed beneath node_modules. Only content-addressed objects and
// fully inventoried wheels have a per-file check here.
func tempDigest(ctx context.Context, path string, st os.FileInfo, h hash.Hash) []byte {
	header, _ := st.(*tempHeader)
	st = nativeTempFile(path, st)
	if st == nil {
		return nil
	}
	f := openRegular(path, st)
	if f == nil {
		return nil
	}
	defer f.Close()
	left := st.Size()
	if header != nil {
		var prefix [512]byte
		n, e := io.ReadFull(f, prefix[:min(left, 512)])
		if e != nil {
			return nil
		}
		header.checked = true
		header.sensitive = secretHeader(prefix[:n])
		if header.sensitive {
			return nil
		}
		h.Write(prefix[:n])
		left -= int64(n)
	}
	for left > 0 {
		if ctx.Err() != nil {
			return nil
		}
		n, e := io.CopyN(h, f, min(left, 256<<10))
		if e != nil {
			return nil
		}
		left -= n
	}
	if !(evidenceGroup{{path, st}}).unchanged() {
		return nil
	}
	return h.Sum(nil)
}
func contentAddress(ctx context.Context, path, rel string, st os.FileInfo) bool {
	if !npmContent.MatchString("content-v2/" + rel) {
		return false
	}
	sum := tempDigest(ctx, path, st, sha512.New())
	return hex.EncodeToString(sum) == strings.ReplaceAll(strings.TrimPrefix(rel, "sha512/"), "/", "")
}

// RECORD must inventory exactly the regular files present, including
// a single self row with empty digest and length (the wheel convention).
func wheelProof(ctx context.Context, root string, files map[string]os.FileInfo) bool {
	var record string
	for path := range files {
		if filepath.Base(path) == "RECORD" && strings.HasSuffix(filepath.Dir(path), ".dist-info") && !strings.Contains(filepath.Dir(path), "/") {
			if record != "" {
				return false
			}
			record = path
		}
	}
	if record == "" || len(files) < 2 || files[record].Size() > 8<<20 {
		return false
	}
	recordPath := filepath.Join(root, record)
	native := nativeTempFile(recordPath, files[record])
	if native == nil {
		return false
	}
	f := openRegular(recordPath, native)
	if f == nil {
		return false
	}
	defer f.Close()
	reader := csv.NewReader(io.LimitReader(f, files[record].Size()+1))
	reader.FieldsPerRecord = 3
	for {
		row, e := reader.Read()
		if e == io.EOF {
			return len(files) == 0
		}
		if e != nil || ctx.Err() != nil {
			return false
		}
		name := row[0]
		st, ok := files[name]
		if !ok || !filepath.IsLocal(name) || filepath.Clean(name) != name {
			return false
		}
		delete(files, name)
		if name == record {
			if row[1] != "" || row[2] != "" {
				return false
			}
			continue
		}
		if row[2] != strconv.FormatInt(st.Size(), 10) {
			return false
		}
		digest := tempDigest(ctx, filepath.Join(root, name), st, sha256.New())
		if digest == nil || row[1] != "sha256="+base64.RawURLEncoding.EncodeToString(digest) {
			return false
		}
	}
}

// Bulk metadata cannot be passed to os.SameFile. Bind the native stat
// used by openRegular to the entry that was just enumerated.
func nativeTempFile(path string, info os.FileInfo) os.FileInfo {
	st, e := os.Lstat(path)
	if e != nil || !availableFile(st) || st.Size() != info.Size() {
		return nil
	}
	a, b := info.Sys().(*syscall.Stat_t), st.Sys().(*syscall.Stat_t)
	if a.Dev != b.Dev || a.Ino != b.Ino || a.Ctimespec != b.Ctimespec {
		return nil
	}
	return st
}
