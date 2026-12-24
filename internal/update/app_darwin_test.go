package update

import (
	"crypto/sha256"
	"fmt"
	"github.com/zixin947/ajk/internal/testenv"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func makeApp(t *testing.T, dir, v, id string) {
	t.Helper()
	bin := filepath.Join(dir, "Contents/MacOS/ajk")
	if e := os.MkdirAll(filepath.Dir(bin), 0700); e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile("../../packaging/macos/Info.plist")
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(dir, "Contents/Info.plist"), []byte(strings.ReplaceAll(strings.ReplaceAll(string(b), "@VERSION@", v), "io.github.zixin947.ajk", id)), 0600); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(bin, []byte("#!/bin/sh\necho v"+v+"\n"), 0700); e != nil {
		t.Fatal(e)
	}
	if b, e := exec.Command("/usr/bin/codesign", "-fs", "-", dir).CombinedOutput(); e != nil {
		t.Fatal(string(b), e)
	}
}

const id = "io.github.zixin947.ajk"

func TestStage(t *testing.T) {
	h := testenv.Home(t)
	a := App{Path: filepath.Join(h, "AJK.app"), Current: "v1.0.0"}
	if os.Symlink(h, a.stage()) != nil || a.Cleanup() == nil {
		t.Fatal("link")
	}
	if owned(1, 2) {
		t.Fatal("foreign")
	}
	if os.Remove(a.stage()) != nil || os.WriteFile(a.stage(), []byte("mine"), 0600) != nil || a.Cleanup() == nil {
		t.Fatal("file")
	}
	if os.Remove(a.stage()) != nil {
		t.Fatal("stage")
	}
	makeApp(t, a.Path, "1.0.0", id)
	if e := a.preflight(); e != nil {
		t.Fatal(e)
	}
	bin := filepath.Join(a.Path, "Contents/MacOS")
	for _, n := range []string{"data", ".portable"} {
		if e := os.Mkdir(filepath.Join(bin, n), 0700); e != nil {
			t.Fatal(e)
		}
		if Code(a.preflight()) != "moved" {
			t.Fatal(n)
		}
		if e := os.Remove(filepath.Join(bin, n)); e != nil {
			t.Fatal(e)
		}
	}
	for _, d := range []string{h, a.Path, filepath.Join(a.Path, "Contents"), bin} {
		if e := os.Chmod(d, 0555); e != nil {
			t.Fatal(e)
		}
		code := Code(a.preflight())
		if e := os.Chmod(d, 0700); e != nil {
			t.Fatal(e)
		}
		if code != "readonly" {
			t.Fatal(d, code)
		}
	}
	if e := a.preflight(); e != nil {
		t.Fatal(e)
	}
	a.Path = filepath.Join(h, "AppTranslocation/AJK.app")
	if Code(a.preflight()) != "moved" {
		t.Fatal("translocation")
	}
}

// Only the staging folder goes: not its neighbours, nor what a link in it leads to.
func TestCleanupKeepsFiles(t *testing.T) {
	h := testenv.Home(t)
	a := App{Path: filepath.Join(h, "AJK.app"), Current: "v1.0.0"}
	kept := []string{"notes.txt", ".ajk-update.txt", ".ajk-update-old/notes.txt", "photos/one.jpg", "AJK.app/Contents/notes.txt"}
	for _, n := range kept {
		p := filepath.Join(h, n)
		if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(p, []byte("mine"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	if e := os.MkdirAll(filepath.Join(a.stage(), "AJK.app"), 0700); e != nil {
		t.Fatal(e)
	}
	for from, to := range map[string]string{"photos": "photos", "AJK.app/notes.txt": "notes.txt"} {
		if e := os.Symlink(filepath.Join(h, to), filepath.Join(a.stage(), from)); e != nil {
			t.Fatal(e)
		}
	}
	if e := a.Cleanup(); e != nil {
		t.Fatal(e)
	}
	if _, e := os.Lstat(a.stage()); !os.IsNotExist(e) {
		t.Fatal("stage left", e)
	}
	for _, n := range kept {
		if b, e := os.ReadFile(filepath.Join(h, n)); e != nil || string(b) != "mine" {
			t.Error(n, e)
		}
	}
}
func TestSwap(t *testing.T) {
	h := testenv.Home(t)
	a := App{Path: filepath.Join(h, "AJK.app"), Current: "v1.0.0"}
	makeApp(t, a.Path, "1.0.0", id)
	p := filepath.Join(a.stage(), "AJK.app")
	if e := os.Mkdir(a.stage(), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.Symlink(a.Path, p); e != nil || a.validate("v1.0.0") == nil {
		t.Fatal("link")
	}
	os.Remove(p)
	makeApp(t, p, "2.0.0", "wrong")
	if a.validate("v2.0.0") == nil {
		t.Fatal("id")
	}
	makeApp(t, p, "2.0.0", id)
	if a.validate("v3.0.0") == nil {
		t.Fatal("version")
	}
	x := filepath.Join(a.stage(), "extra")
	os.WriteFile(x, nil, 0600)
	if a.validate("v2.0.0") == nil {
		t.Fatal("extra")
	}
	os.Remove(x)
	if e := a.validate("v2.0.0"); e != nil {
		t.Fatal(e)
	}
	os.WriteFile(filepath.Join(p, "Contents/MacOS/ajk"), []byte("#!/bin/sh\necho v2.0.0 "), 0700)
	if a.validate("v2.0.0") == nil {
		t.Fatal("tamper")
	}
	makeApp(t, p, "2.0.0", id)
	makeApp(t, a.Path, "1.1.0", id)
	if a.Swap("v2.0.0") == nil {
		t.Fatal("manual change")
	}
	makeApp(t, p, "2.0.0", id)
	makeApp(t, a.Path, "1.0.0", id)
	zip := filepath.Join(h, "release.zip")
	if b, e := exec.Command("/usr/bin/ditto", "-c", "-k", "--keepParent", p, zip).CombinedOutput(); e != nil {
		t.Fatal(string(b), e)
	}
	data, e := os.ReadFile(zip)
	if e != nil {
		t.Fatal(e)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case releases + "download/v2.0.0/SHA256SUMS":
			fmt.Fprintf(w, "%x  %s\n", sha256.Sum256(data), archive)
		case releases + "download/v2.0.0/" + archive:
			w.Write(data)
		default:
			t.Error(r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	old := origin
	origin = server.URL
	defer func() { origin = old }()
	left := func() (names []string) {
		entries, e := os.ReadDir(h)
		if e != nil {
			t.Fatal(e)
		}
		for _, entry := range entries {
			if strings.HasPrefix(entry.Name(), ".") {
				names = append(names, entry.Name())
			}
		}
		return names
	}
	good := data
	for name, bad := range map[string][]byte{"cut short": data[:len(data)/2], "not an archive": []byte("x")} {
		data = bad
		if e := a.Prepare("v2.0.0", nil); Code(e) != "damaged" || !identity(a.Path, "v1.0.0") || len(left()) != 0 {
			t.Fatal(name, e, left())
		}
	}
	data = good
	var done int64
	if e := a.Prepare("v2.0.0", func(n, total int64) { done = n }); e != nil || done != int64(len(data)) {
		t.Fatal(e, done)
	}
	if names := left(); len(names) != 1 || names[0] != filepath.Base(a.stage()) {
		t.Fatal(names)
	}
	if e := a.Swap("v2.0.0"); e != nil {
		t.Fatal(e)
	}
	if !identity(a.Path, "v2.0.0") || len(left()) != 0 {
		t.Fatal("swap", left())
	}
}
