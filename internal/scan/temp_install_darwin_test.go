package scan

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha512"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/testenv"
)

func InstallationFixture(t *testing.T, kind, change string) ([]Item, string) {
	s, root, _ := mixedTemp(t, 2)
	dir := filepath.Join(root, "verified", map[string]string{"node": "node_modules", "venv": ".venv", "go": "go-build"}[kind])
	put := func(name, data string) { write(t, filepath.Join(dir, name), data) }
	switch kind {
	case "node":
		var buf bytes.Buffer
		z := gzip.NewWriter(&buf)
		a := tar.NewWriter(z)
		payload := map[string]string{"package.json": `{"name":"pkg","version":"1.0.0"}`, "index.js": "original"}
		if strings.HasPrefix(change, "bin-") || strings.HasPrefix(change, "wrong-") {
			decl := `"bin":{"pkg":"./index.js"}`
			target := "../pkg/index.js"
			switch change {
			case "bin-string":
				decl = `"bin":"index.js"`
			case "bin-dir":
				decl = `"directories":{"bin":"cli"}`
				payload["cli/pkg"] = "cmd"
				target = "../pkg/cli/pkg"
			case "wrong-command":
				decl = `"bin":{"different":"index.js"}`
			case "wrong-target":
				target = "../pkg/package.json"
			}
			payload["package.json"] = `{"name":"pkg","version":"1.0.0",` + decl + "}"
			mkdir(t, filepath.Join(dir, ".bin"))
			mustTemp(t, os.Symlink(target, filepath.Join(dir, ".bin/pkg")))
		}
		for name, data := range payload {
			prefix := "pkg-v1/"
			if change == "prefix" && name == "index.js" {
				prefix = "other/"
			}
			mustTemp(t, a.WriteHeader(&tar.Header{Name: prefix + name, Size: int64(len(data)), Mode: 0600}))
			_, e := a.Write([]byte(data))
			mustTemp(t, e)
			put("pkg/"+name, data)
		}
		mustTemp(t, a.Close())
		mustTemp(t, z.Close())
		sum := sha512.Sum512(buf.Bytes())
		lock := fmt.Sprintf(`{"lockfileVersion":3,"requires":true,"packages":{"node_modules/pkg":{"integrity":"sha512-%s"}}}`, base64.StdEncoding.EncodeToString(sum[:]))
		put("../package-lock.json", lock)
		put(".package-lock.json", lock)
		cache := filepath.Join(root, "cache/npm/_cacache/content-v2", npmObject(buf.String()))
		if change != "missing" {
			write(t, cache, buf.String())
		}
		if change == "custom" {
			mkdir(t, filepath.Join(dir, ".bin"))
			mustTemp(t, os.Symlink("../pkg/index.js", filepath.Join(dir, ".bin/my-custom-command")))
		}
		if change == "empty" {
			mkdir(t, filepath.Join(dir, "private-empty"))
		}
		if change == "tamper" {
			write(t, cache, "tampered")
		}
		if change == "overwrite" {
			put("pkg/index.js", "modified")
		}
		if change == "hidden" {
			put(".package-lock.json", strings.Replace(lock, "{", `{"extra":"secret",`, 1))
		}
	case "venv":
		put("pyvenv.cfg", "home = /opt/python@3.9/bin\nimplementation = CPython\nuv = 0.7.6\nversion_info = 3.9.6\ninclude-system-site-packages = false\n")
		mkdir(t, filepath.Join(dir, "bin"))
		for name, target := range map[string]string{"python": "/opt/python@3.9/bin/python3", "python3": "python", "python3.9": "python"} {
			if change == "link" && name == "python" {
				target = "/outside"
			}
			mustTemp(t, os.Symlink(target, filepath.Join(dir, "bin", name)))
		}
		for _, pkg := range []string{"demo", "other"} {
			site := "lib/python3.9/site-packages/"
			put(site+pkg+".py", "code")
			rec := strings.ReplaceAll(wheelRecord(pkg+".py", "code"), "demo.dist-info", pkg+".dist-info")
			if change == "record" && pkg == "other" {
				rec = ""
			}
			put(site+pkg+".dist-info/RECORD", rec)
		}
		if change == "overwrite" {
			put("lib/python3.9/site-packages/demo.py", "edit")
		}
		if change == "activate" {
			put("bin/activate", "personal")
		}
		if change == "pyc" {
			put("lib/python3.9/site-packages/__pycache__/demo.cpython-39.pyc", "unknown")
		}
	case "go":
		for n := range 256 {
			mkdir(t, filepath.Join(dir, fmt.Sprintf("%02x", n)))
		}
		put("README", goCacheReadme)
		key := goObject("data")
		put(key, "data")
		id := strings.Repeat("a", 64)
		action := fmt.Sprintf("v1 %s %s %20d %20d\n", id, key[3:67], 4, time.Now().UnixNano())
		if change == "id" {
			action = strings.Replace(action, id, strings.Repeat("b", 64), 1)
		}
		if change == "width" {
			action = strings.Replace(action, "  ", " ", 1)
		}
		if change == "overwrite" {
			put(key, "edit")
		}
		put("aa/"+id+"-a", action)
	}
	if change == "extra" {
		put("note.txt", "private")
	}
	if strings.HasPrefix(change, "secret/") {
		put(change, "private")
	}
	if change == "renamed" {
		put("image.bin", "-----BEGIN RSA PRIVATE KEY-----")
	}
	old := tempNow
	tempNow = futureTemp
	defer func() { tempNow = old }()
	appendTemps(s, nil)
	var out []Item
	for _, i := range s.result.Items {
		if contains(i.Path, dir) {
			out = append(out, i)
		}
	}
	return out, dir
}

func TestTempManualCache(t *testing.T) {
	s, root, _ := mixedTemp(t, 2)
	old := tempNow
	tempNow = futureTemp
	defer func() { tempNow = old }()
	resolveTemps(s)
	v := s.temps[0]
	for n := range 2 {
		items := displayTemps(t.Context(), v, map[string]tempRecord{})
		found := false
		for _, i := range items {
			if i.CheckTemp(t.Context(), "") == nil {
				t.Fatal("preview granted authority")
			}
			if i.TempKind == "node" {
				found = true
				if i.DeleteMode != Trash || i.Notice != tempManualNotice || i.Rebuildable {
					t.Fatal("unsafe cached mode", n)
				}

			}
		}
		if !found {
			t.Fatal("manual choice missing")
		}
	}
	write(t, filepath.Join(root, "home/code/node_modules/demo/credentials.json"), "private")
	for _, i := range tempItems(t.Context(), v, tempNow, map[string]tempRecord{}) {
		if i.TempKind == "node" || i.TempKind == "" {
			t.Fatal("sensitive child offered")
		}
	}
}

func TestTempModesNeverMerge(t *testing.T) {
	a := Item{StorageKind: "agent-temp", TempKind: "uv-wheel", DeleteMode: Permanent, ID: "one", Path: "/tmp/demo/a"}
	b := a
	b.DeleteMode = Trash
	b.ID = "two"
	b.Path = "/tmp/demo/b"
	rows, groups := TempRows([]Item{a, b})
	if len(rows) != 2 || len(groups) != 2 || !strings.Contains(rows[1].Notice, tempManualNotice) {
		t.Fatal("manual wheel merged into permanent group")
	}
	a.temp = &tempProof{}
	b.temp = &tempProof{}
	if a.SameTemp(b) {
		t.Fatal("mode changed after confirmation")
	}
}

func TestTempDuplicateLock(t *testing.T) {
	if uniqueLockKeys([]byte(`{"packages":{"pkg":{"version":"one","version":"two"}}}`)) {
		t.Fatal("duplicate field accepted")
	}
}

func TestTempVenvPublicBundle(t *testing.T) {
	items, dir := InstallationFixture(t, "venv", "")
	if len(items) != 1 {
		t.Fatal("missing clean fixture")
	}
	cert, _ := testenv.Certificates(t)
	site := filepath.Join(dir, "lib/python3.9/site-packages")
	file := filepath.Join(site, "certifi/cacert.pem")
	write(t, file, string(cert))
	record := filepath.Join(site, "demo.dist-info/RECORD")
	write(t, record, strings.Split(wheelRecord("demo.py", "code"), "\n")[0]+"\n"+wheelRecord("certifi/cacert.pem", string(cert)))
	inspect := func() tempTree {
		tree, e := measureTemp(t.Context(), dir, futureTemp(), false, "venv")
		mustTemp(t, e)
		return tree
	}
	if !inspect().cache {
		t.Fatal("hashed public certificate rejected")
	}
	write(t, file, string(cert)+"\n-----BEGIN PRIVATE KEY-----")
	if got := inspect(); got.cache || !got.wholeBlocked {
		t.Fatal("mixed private key allowed")
	}
}
