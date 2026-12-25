package scan

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/zixin947/ajk/internal/safety/check"
)

// Never use archive paths to open files. Match a bounded, in-memory inventory
// against names from the actual directory walk, including ignored dotfiles.
const (
	maxCrateBytes   = 512 << 20
	maxCrateEntries = 100000
)

var crateMismatch = errors.New("源码与下载包不一致")
var crateInvalid = errors.New("下载包损坏、格式异常或超过核对上限")

type crateReader struct {
	ctx context.Context
	r   io.Reader
}

func (r crateReader) Read(b []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(b)
}

func crateInventory(ctx context.Context, archive, name string) (map[string][32]byte, error) {
	st, e := os.Lstat(archive)
	if e != nil || !st.Mode().IsRegular() || !realDir(filepath.Dir(archive)) {
		return nil, errors.New("缺少可核实的下载包")
	}
	if st.Size() > maxCrateBytes {
		return nil, crateInvalid
	}
	f, e := os.Open(archive)
	if e != nil {
		return nil, crateInvalid
	}
	defer f.Close()
	if info, e := f.Stat(); e != nil || !os.SameFile(st, info) {
		return nil, crateInvalid
	}
	br := bufio.NewReader(crateReader{ctx, f})
	gz, e := gzip.NewReader(br)
	if e != nil {
		return nil, crateInvalid
	}
	defer gz.Close()
	gz.Multistream(false)
	stream := &io.LimitedReader{R: crateReader{ctx, gz}, N: maxCrateBytes + 1}
	tr := tar.NewReader(stream)
	files := map[string][32]byte{}
	var buf [32768]byte
	nameBudget := 16 << 20
	for n := 0; ; n++ {
		h, e := tr.Next()
		if e == io.EOF {
			break
		}
		if e != nil || n >= maxCrateEntries || len(h.Name) > 4096 || strings.Contains(h.Name, "\\") {
			return nil, crateInvalid
		}
		nameBudget -= len(h.Name)
		if nameBudget < 0 || strings.Count(h.Name, "/") > 128 {
			return nil, crateInvalid
		}
		key := strings.TrimSuffix(h.Name, "/")
		if !fs.ValidPath(key) || key != name && !strings.HasPrefix(key, name+"/") {
			return nil, crateInvalid
		}
		if h.Typeflag == tar.TypeDir {
			continue
		}
		if h.Typeflag != tar.TypeReg || h.Name != key || key == name || h.Size > maxCrateBytes {
			return nil, crateInvalid
		}
		rel := strings.TrimPrefix(key, name+"/")
		if _, dup := files[rel]; dup || rel == ".cargo-ok" {
			return nil, crateInvalid
		}
		sum := sha256.New()
		if size, e := io.CopyBuffer(sum, tr, buf[:]); e != nil || size != h.Size {
			return nil, crateInvalid
		}
		files[rel] = [32]byte(sum.Sum(nil))
	}
	// tar EOF precedes the gzip checksum. Reject truncated and concatenated data.
	for {
		n, e := stream.Read(buf[:])
		for _, b := range buf[:n] {
			if b != 0 {
				return nil, crateInvalid
			}
		}
		if e == io.EOF {
			break
		}
		if e != nil {
			return nil, crateInvalid
		}
	}
	if _, e = br.Peek(1); e != io.EOF || stream.N == 0 {
		return nil, crateInvalid
	}
	return files, nil
}

func verifyCrate(ctx context.Context, root, pkg string, dev uint64) error {
	if !realDir(pkg) || !sameVolume(root, pkg) {
		return crateMismatch
	}
	name := filepath.Base(pkg)
	archive := filepath.Join(filepath.Dir(root), "cache", filepath.Base(filepath.Dir(pkg)), name+".crate")
	files, err := crateInventory(ctx, archive, name)
	if err != nil {
		return err
	}
	dirs := map[string]bool{}
	for file := range files {
		for dir := path.Dir(file); dir != "." && !dirs[dir]; dir = path.Dir(dir) {
			dirs[dir] = true
		}
	}
	var buf [32768]byte
	remaining := maxCrateEntries
	err = filepath.WalkDir(pkg, func(p string, d fs.DirEntry, e error) error {
		if e != nil {
			return crateMismatch
		}
		if p == pkg {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		remaining--
		rel := strings.TrimPrefix(p, pkg+string(filepath.Separator))
		fp, e := check.Capture(p)
		if remaining < 0 || e != nil || fp.Device != dev || check.Synced(d.Name()) || strings.EqualFold(d.Name(), ".git") {
			return crateMismatch
		}
		if d.IsDir() {
			if !dirs[rel] {
				return crateMismatch
			}
			return nil
		}
		if rel == ".cargo-ok" || d.Name() == ".DS_Store" && files[rel] == ([32]byte{}) {
			return nil
		}
		want, ok := files[rel]
		if !ok {
			return crateMismatch
		}
		f, e := os.Open(p)
		if e != nil {
			return crateMismatch
		}
		sum := sha256.New()
		n, e := io.CopyBuffer(sum, io.LimitReader(crateReader{ctx, f}, maxCrateBytes+1), buf[:])
		f.Close()
		if e != nil || n > maxCrateBytes || [32]byte(sum.Sum(nil)) != want {
			return crateMismatch
		}
		delete(files, rel)
		return nil
	})
	if err != nil {
		return err
	}
	if len(files) != 0 {
		return crateMismatch
	}
	return nil
}

func checkCrate(ctx context.Context, root, pkg string, dev uint64) error {
	err := verifyCrate(ctx, root, pkg, dev)
	if ctx.Err() != nil {
		err = errors.New("核对超时或被取消")
	}
	if err != nil {
		return fmt.Errorf("Cargo 包 %s：%w", filepath.Base(pkg), err)
	}
	return nil
}
