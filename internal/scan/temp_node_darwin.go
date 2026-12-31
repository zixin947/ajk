package scan

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Use only the project lock outside the deletion boundary. A hidden
// lock is disposable only when its entries match that independent copy.
type tempLock struct {
	Name, Version   string
	LockfileVersion int
	Requires        bool
	Packages        map[string]json.RawMessage
}

func nodeArchiveProof(ctx context.Context, root, original string, files map[string]os.FileInfo) bool {
	path := filepath.Join(filepath.Dir(original), "package-lock.json")
	st, e := os.Lstat(path)
	if e != nil {
		return false
	}
	var lock tempLock
	if json.Unmarshal(tempRead(path, st, 16<<20), &lock) != nil || lock.LockfileVersion < 2 || len(lock.Packages) == 0 {
		return false
	}
	if hidden := files[".package-lock.json"]; hidden != nil {
		var h tempLock
		data := tempRead(filepath.Join(root, ".package-lock.json"), hidden, 16<<20)
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.DisallowUnknownFields()
		if !uniqueLockKeys(data) || dec.Decode(&h) != nil || dec.Decode(new(any)) != io.EOF || h.Name != lock.Name || h.Version != lock.Version || h.LockfileVersion != 3 || !h.Requires || len(h.Packages) == 0 {
			return false
		}
		for name, entry := range h.Packages {
			if !strings.HasPrefix(name, "node_modules/") || !bytes.Equal(entry, lock.Packages[name]) {
				return false
			}
		}
		delete(files, ".package-lock.json")
	}
	var caches []string
	if top, _ := ctx.Value(tempContainer{}).(string); top != "" {
		for _, dir := range []string{"cache/npm", "npm", "home/.npm", ".npm", "npm-cache"} {
			caches = append(caches, filepath.Join(top, dir))
		}
	}
	if home, e := os.UserHomeDir(); e == nil {
		caches = append(caches, filepath.Join(home, ".npm"))
	}
	packages := 0
	bins := map[string]string{}
	for key, raw := range lock.Packages {
		if ctx.Err() != nil {
			return false
		}
		if !strings.HasPrefix(key, "node_modules/") {
			continue
		}
		pkg := strings.TrimPrefix(key, "node_modules/")
		if !filepath.IsLocal(pkg) || filepath.Clean(pkg) != pkg || files[pkg+"/package.json"] == nil {
			continue
		}
		var meta struct{ Integrity string }
		if json.Unmarshal(raw, &meta) != nil || !strings.HasPrefix(meta.Integrity, "sha512-") {
			return false
		}
		sum, e := base64.StdEncoding.DecodeString(meta.Integrity[7:])
		if e != nil || len(sum) != 64 {
			return false
		}
		key := hex.EncodeToString(sum)
		var archive []byte
		for _, cache := range caches {
			p := filepath.Join(cache, "_cacache/content-v2/sha512", key[:2], key[2:4], key[4:])
			st, e := os.Lstat(p)
			if e != nil {
				continue
			}
			archive = tempRead(p, st, 32<<20)
			digest := sha512.Sum512(archive)
			if bytes.Equal(digest[:], sum) {
				break
			}
			archive = nil
		}
		if !matchTempArchive(ctx, root, pkg, archive, files, bins) {
			return false
		}
		packages++
	}
	for name, st := range files {
		if st.Mode()&os.ModeSymlink == 0 || filepath.Base(filepath.Dir(name)) != ".bin" {
			return false
		}
		target, e := os.Readlink(filepath.Join(root, name))
		if e != nil || filepath.IsAbs(target) || bins[name] != target {
			return false
		}
		dest := filepath.Join(filepath.Dir(name), target)
		if !filepath.IsLocal(dest) {
			return false
		}
		info, e := os.Lstat(filepath.Join(root, dest))
		if e != nil || !info.Mode().IsRegular() || !realDir(filepath.Dir(filepath.Join(root, dest))) {
			return false
		}
	}
	return packages > 0
}

func matchTempArchive(ctx context.Context, root, pkg string, archive []byte, files map[string]os.FileInfo, bins map[string]string) bool {
	z, e := gzip.NewReader(bytes.NewReader(archive))
	if e != nil {
		return false
	}
	defer z.Close()
	r := tar.NewReader(io.LimitReader(z, 256<<20))
	manifest := false
	verified := map[string]bool{}
	var manifestData []byte
	var prefix string
	for ctx.Err() == nil {
		h, e := r.Next()
		if e == io.EOF {
			return manifest && manifestBins(pkg, manifestData, verified, bins)
		}
		if e != nil {
			return false
		}
		if h.Typeflag == tar.TypeDir {
			continue
		}
		// npm strips exactly one archive component. Older publishers
		// used the package name instead of the literal "package".
		top, rel, ok := strings.Cut(h.Name, "/")
		if h.Typeflag != tar.TypeReg || !ok || top == "" || top == "." || top == ".." || !filepath.IsLocal(rel) || filepath.Clean(rel) != rel || (prefix != "" && top != prefix) {
			return false
		}
		prefix = top
		name := pkg + "/" + rel
		st := files[name]
		if st == nil || !st.Mode().IsRegular() || st.Size() != h.Size {
			return false
		}
		hash := sha256.New()
		for left := h.Size; left > 0; {
			if ctx.Err() != nil {
				return false
			}
			n, e := io.CopyN(hash, r, min(left, 256<<10))
			if e != nil {
				return false
			}
			left -= n
		}
		if !bytes.Equal(hash.Sum(nil), tempDigest(ctx, filepath.Join(root, name), st, sha256.New())) {
			return false
		}
		if name == pkg+"/package.json" {
			b := tempRead(filepath.Join(root, name), st, 2<<20)
			sum := sha256.Sum256(b)
			if b == nil || !bytes.Equal(hash.Sum(nil), sum[:]) {
				return false
			}
			manifestData = b
		}
		verified[rel] = true
		delete(files, name)
		manifest = manifest || name == pkg+"/package.json"
	}
	return false
}

// JSON decoders otherwise discard earlier duplicate fields, allowing
// unrelated bytes to hide in an apparently matching lock.
func uniqueLockKeys(data []byte) bool {
	dec := json.NewDecoder(bytes.NewReader(data))
	var value func(int) bool
	value = func(depth int) bool {
		if depth > 64 {
			return false
		}
		token, e := dec.Token()
		if e != nil {
			return false
		}
		switch token {
		case json.Delim('{'):
			keys := map[string]bool{}
			for dec.More() {
				k, e := dec.Token()
				name, ok := k.(string)
				if e != nil || !ok || keys[strings.ToLower(name)] || !value(depth+1) {
					return false
				}
				keys[strings.ToLower(name)] = true
			}
		case json.Delim('['):
			for dec.More() {
				if !value(depth + 1) {
					return false
				}
			}
		default:
			return true
		}
		_, e = dec.Token()
		return e == nil
	}
	return value(0)
}

func manifestBins(pkg string, data []byte, verified map[string]bool, bins map[string]string) bool {
	var m struct {
		Name        string
		Bin         json.RawMessage
		Directories struct{ Bin string }
	}
	if json.Unmarshal(data, &m) != nil || !uniqueLockKeys(data) {
		return false
	}
	entries := map[string]string{}
	if len(m.Bin) > 0 {
		var target string
		if json.Unmarshal(m.Bin, &target) == nil {
			entries[filepath.Base(m.Name)] = target
		} else if json.Unmarshal(m.Bin, &entries) != nil {
			return false
		}
	} else if m.Directories.Bin != "" {
		dir := filepath.Clean(m.Directories.Bin)
		if !filepath.IsLocal(dir) {
			return false
		}
		for file := range verified {
			if filepath.Dir(file) == dir {
				entries[filepath.Base(file)] = file
			}
		}
	}
	parent := filepath.Dir(pkg)
	if strings.HasPrefix(filepath.Base(parent), "@") {
		parent = filepath.Dir(parent)
	}
	for cmd, file := range entries {
		file = strings.TrimPrefix(file, "./")
		if cmd == "" || cmd == "." || cmd == ".." || filepath.Base(cmd) != cmd || !verified[file] {
			continue
		}
		name := filepath.Join(parent, ".bin", cmd)
		target, e := filepath.Rel(filepath.Dir(name), filepath.Join(pkg, file))
		if e != nil {
			return false
		}
		if prior, ok := bins[name]; ok && prior != target {
			bins[name] = ""
		} else {
			bins[name] = target
		}
	}
	return true
}
