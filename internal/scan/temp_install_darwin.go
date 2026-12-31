package scan

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/zixin947/ajk/internal/safety/check"
)

type tempOriginal struct{}
type tempContainer struct{}

func sensitiveTempName(name string) bool {
	n := strings.ToLower(name)
	if check.Entry(n, true) != "" || check.DatabaseName(n) != "" {
		return true
	}
	switch n {
	case ".npmrc", ".netrc", ".pypirc", "auth.json", "token.json", "secrets.json", "id_dsa", ".ssh", ".aws", ".gnupg", "cookies", "login data":
		return true
	}
	switch filepath.Ext(n) {
	case ".env", ".mdb", ".db3", ".kdbx", ".der", ".gpg", ".asc", ".sql", ".dbf", ".ppk":
		return true
	}
	return false
}

func tempRead(path string, st os.FileInfo, limit int64) []byte {
	if st == nil || st.Size() > limit {
		return nil
	}
	st = nativeTempFile(path, st)
	if st == nil {
		return nil
	}
	f := openRegular(path, st)
	if f == nil {
		return nil
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, st.Size()+1))
	if e != nil || int64(len(b)) != st.Size() || !(evidenceGroup{{path, st}}).unchanged() {
		return nil
	}
	return b
}

func tempSecret(path string, st os.FileInfo) bool {
	st = nativeTempFile(path, st)
	if st == nil {
		return true
	}
	f := openRegular(path, st)
	if f == nil {
		return true
	}
	defer f.Close()
	var buf [512]byte
	n, e := io.ReadFull(f, buf[:])
	if e != nil && e != io.ErrUnexpectedEOF && e != io.EOF {
		return true
	}
	return secretHeader(buf[:n])
}

func secretHeader(buf []byte) bool {
	return bytes.HasPrefix(buf, []byte("SQLite format 3\x00")) || bytes.Contains(buf, []byte("PRIVATE KEY-----"))
}

// cmd/go/internal/cache.writeIndexEntry uses exactly these widths and
// lowercase identifiers. Eviction can leave an index without its data.
func goAction(path, id string, st os.FileInfo) bool {
	b := tempRead(path, st, 175)
	if len(b) != 175 {
		return false
	}
	out := string(b[68:132])
	if !cacheObject.MatchString(out + "-d") {
		return false
	}
	size, e := strconv.ParseUint(strings.TrimSpace(string(b[133:153])), 10, 63)
	if e != nil {
		return false
	}
	stamp, e := strconv.ParseUint(strings.TrimSpace(string(b[154:174])), 10, 63)
	return e == nil && stamp > 0 && string(b) == fmt.Sprintf("v1 %s %s %20d %20d\n", id, out, size, stamp)
}

func goProof(ctx context.Context, root string, files map[string]os.FileInfo) bool {
	data := false
	for rel, st := range files {
		if ctx.Err() != nil || !st.Mode().IsRegular() {
			return false
		}
		path := filepath.Join(root, rel)
		switch rel {
		case "README":
			if string(tempRead(path, st, 512)) != goCacheReadme {
				return false
			}
		case "trim.txt":
			if !trimStamp.Match(tempRead(path, st, 10)) {
				return false
			}
		default:
			if len(rel) != 69 || rel[2] != '/' || rel[:2] != rel[3:5] || !cacheObject.MatchString(rel[3:]) {
				return false
			}
			if strings.HasSuffix(rel, "-a") {
				if !goAction(path, rel[3:67], st) {
					return false
				}
			} else {
				if hex.EncodeToString(tempDigest(ctx, path, st, sha256.New())) != rel[3:67] {
					return false
				}
				data = true
			}
		}
	}
	return data && files["README"] != nil
}
