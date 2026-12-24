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

func TestStage(t *testing.T) {
	h := testenv.Home(t)
	a := App{Path: filepath.Join(h, "AJK.app"), Current: "v1.0.0"}
	if os.Symlink(h, a.stage()) != nil || a.Cleanup() == nil {
		t.Fatal("link")
	}
	if owned(1, 2) {
		t.Fatal("foreign")
	}
	if os.Remove(a.stage()) != nil {
		t.Fatal("stage")
	}
	if err := os.MkdirAll(filepath.Join(a.Path, "Contents/MacOS/data"), 0700); err != nil {
		t.Fatal(err)
	}
	if a.preflight() == nil {
		t.Fatal("portable")
	}
	if err := os.WriteFile(filepath.Join(a.Path, "Contents/MacOS/.portable"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(a.Path, "Contents/MacOS/data")); err != nil || a.preflight() == nil {
		t.Fatal("marker")
	}
	if err := os.Remove(filepath.Join(a.Path, "Contents/MacOS/.portable")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(h, 0555); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(h, 0700)
	if a.preflight() == nil {
		t.Fatal("readonly")
	}
	a.Path = filepath.Join(h, "AppTranslocation/AJK.app")
	if Code(a.preflight()) != "moved" {
		t.Fatal("translocation")
	}
}
func TestSwap(t *testing.T) {
	h := testenv.Home(t)
	a := App{Path: filepath.Join(h, "AJK.app"), Current: "v1.0.0"}
	makeApp := func(dir, v, id string) {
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
	makeApp(a.Path, "1.0.0", id)
	p := filepath.Join(a.stage(), "AJK.app")
	if e := os.Mkdir(a.stage(), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.Symlink(a.Path, p); e != nil || a.validate("v1.0.0") == nil {
		t.Fatal("link")
	}
	os.Remove(p)
	makeApp(p, "2.0.0", "wrong")
	if a.validate("v2.0.0") == nil {
		t.Fatal("id")
	}
	makeApp(p, "2.0.0", id)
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
	makeApp(p, "2.0.0", id)
	makeApp(a.Path, "1.1.0", id)
	if a.Swap("v2.0.0") == nil {
		t.Fatal("manual change")
	}
	makeApp(p, "2.0.0", id)
	makeApp(a.Path, "1.0.0", id)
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
