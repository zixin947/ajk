package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/testenv"
	"os"
	"path/filepath"
	"testing"
)

func TestRejectCorrupt(t *testing.T) {
	h := testenv.Home(t)
	file := filepath.Join(h, "ajk")
	if e := os.WriteFile(file, []byte("old"), 0700); e != nil {
		t.Fatal(e)
	}
	if replace(file, []byte("bad"), "wrong") == nil {
		t.Fatal("bad digest accepted")
	}
	if b, e := os.ReadFile(file); e != nil || string(b) != "old" {
		t.Fatal(e)
	}
	if managed(file, h) {
		t.Fatal("accepted unmanaged executable")
	}
}

func TestAtomicReplace(t *testing.T) {
	h, e := filepath.EvalSymlinks(testenv.Home(t))
	if e != nil {
		t.Fatal(e)
	}
	exe := appdir.LocalCLI(h)
	must := func(e error) {
		if e != nil {
			t.Fatal(e)
		}
	}
	must(os.MkdirAll(filepath.Dir(exe), 0700))
	must(os.WriteFile(exe, []byte("old"), 0700))
	must(os.WriteFile(exe+".install", []byte("ajk-local-v1\n"), 0600))
	if !managed(exe, h) {
		t.Fatal("missing receipt")
	}
	var payload bytes.Buffer
	gz := gzip.NewWriter(&payload)
	tw := tar.NewWriter(gz)
	must(tw.WriteHeader(&tar.Header{Name: filepath.Base(exe), Mode: 0755, Size: 3}))
	_, e = tw.Write([]byte("new"))
	must(e)
	must(tw.Close())
	must(gz.Close())
	must(replace(exe, payload.Bytes(), fmt.Sprintf("%x", sha256.Sum256(payload.Bytes()))))
	b, e := os.ReadFile(exe)
	must(e)
	if string(b) != "new" {
		t.Fatal("not updated")
	}
}

func TestMissingPlatform(t *testing.T) {
	exe := filepath.Join(testenv.Home(t), "ajk")
	if err := os.WriteFile(exe, []byte("old"), 0700); err != nil {
		t.Fatal(err)
	}
	err := update(exe, func(name string, _ int64) ([]byte, error) {
		if name != "SHA256SUMS" {
			t.Fatalf("unexpected download %s", name)
		}
		return []byte("abc  AJK-macos.zip\n"), nil
	})
	if err == nil || err.Error() != "最新版本没有这个平台的安装包" {
		t.Fatal(err)
	}
	data, e := os.ReadFile(exe)
	if e != nil || string(data) != "old" {
		t.Fatal(e)
	}
}
