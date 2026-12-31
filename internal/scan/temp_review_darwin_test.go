package scan

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/testenv"
)

func TestReviewCreation(t *testing.T) {
	testenv.Home(t)
	for _, cmd := range []string{"exit; mkdir ", "mkdir -m ", "alias mkdir=echo; mkdir ", "mkdir(){ :; }; mkdir ", "sleep 1; ls ", "echo mkdir ", "mkdir /elsewhere; cat ", "false && mkdir ", "# mkdir ", "echo ok; echo ", "mkdir -p /else; ls "} {
		t.Run(cmd, func(t *testing.T) {
			base := t.TempDir()
			t.Setenv("TMPDIR", base)
			dir := filepath.Join(base, "example.AbCd")
			at := time.Now().Add(-time.Second)
			mkdir(t, dir)
			var r recordTable
			for _, event := range []map[string]any{
				{"type": "assistant", "timestamp": at, "message": map[string]any{"content": []any{map[string]any{"type": "tool_use", "id": "x", "name": "Bash", "input": map[string]string{"command": cmd + dir}}}}},
				{"type": "user", "timestamp": time.Now(), "message": map[string]any{"content": []any{map[string]string{"type": "tool_result", "tool_use_id": "x"}}}},
			} {
				b, _ := json.Marshal(event)
				temporaryCalls(&r, "claudecode", b)
			}
			s := newScanner()
			collectTemps(s, Item{Path: "fixture"}, r)
			resolveTemps(s)
			if len(s.temps) > 0 {
				t.Fatal("claimed without creation")
			}
		})
	}
}
func TestReviewAmbiguity(t *testing.T) {
	for _, pending := range []bool{false, true} {
		s, root, _ := mixedTemp(t, 2)
		if pending {
			s.tempCalls = append(s.tempCalls, tempCall{creation: creation{Path: root, At: birth(root).Add(-time.Second), Call: "pending"}, session: "other"})
		} else {
			mkdir(t, root[:len(root)-4]+"QWER")
			s.tempCalls[0].Finished = time.Now()
		}
		resolveTemps(s)
		if len(s.temps) != 0 {
			t.Error("ambiguous claim", pending)
		}
	}
}
func TestReviewInventory(t *testing.T) {
	h := testenv.Home(t)
	base := t.TempDir()
	t.Setenv("TMPDIR", base)
	write(t, filepath.Join(h, "Documents/Private/verify-personal/data"), "x")
	for _, name := range []string{"x", "测试产物"} {
		write(t, filepath.Join(base, name, "file"), string(make([]byte, 2<<20)))
	}
	s := newScanner()
	s.home = h
	s.inventoryRoots = []string{base}
	inventoryMac(s)
	n := 0
	for _, v := range s.result.Inventory {
		if v.Path != "" {
			t.Error("unauthorized Documents")
		}
		n += len(v.Members)
	}
	if n != 2 {
		t.Error("short/unicode hidden", n)
	}
}
func TestReviewCanceled(t *testing.T) {
	s, _, _ := mixedTemp(t, 2)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	s.ctx = ctx
	resolveTemps(s)
	if len(s.temps) > 0 {
		t.Fatal("continued after cancel")
	}
}
func ReviewTargets(t *testing.T, rel string) ([]Item, string) {
	s, root, _ := mixedTemp(t, 2)
	write(t, filepath.Join(root, "home/code/node_modules/demo/package.json"), `{"name":"demo","version":"1"}`)
	file := filepath.Join(root, rel)
	write(t, file, "unique")
	switch filepath.Base(file) {
	case "key.pem":
		key, e := rsa.GenerateKey(rand.Reader, 2048)
		mustTemp(t, e)
		mustTemp(t, os.WriteFile(file, pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}), 0600))
	case ".env":
		write(t, file, "API_KEY=synthetic")
	case "screen.PNG":
		png, e := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=")
		mustTemp(t, e)
		mustTemp(t, os.WriteFile(file, png, 0600))
	case "data.sqlite":
		mustTemp(t, os.Remove(file))
		mustTemp(t, exec.Command("/usr/bin/sqlite3", file, "CREATE TABLE sample(v); INSERT INTO sample VALUES(1);").Run())
	}
	old := tempNow
	tempNow = futureTemp
	defer func() { tempNow = old }()
	appendTemps(s, nil)
	var out []Item
	for _, v := range s.result.Items {
		if (contains(v.Path, file) || v.TempKind == "npm-content") && v.DeleteMode == Permanent {
			out = append(out, v)
		}
	}
	return out, file
}
func TestReviewGit(t *testing.T) {
	for _, action := range []string{"stash", "assume-unchanged", "skip-worktree", "ref"} {
		t.Run(action, func(t *testing.T) {
			h := testenv.Home(t)
			run := func(args ...string) { _, e := git(t.Context(), h, args...); mustTemp(t, e) }
			run("init", "-q")
			write(t, filepath.Join(h, "a"), "base")
			run("add", "a")
			run("-c", "user.name=test", "-c", "user.email=test@example.invalid", "commit", "-qm", "base")
			run("update-ref", "refs/remotes/origin/main", "HEAD")
			switch action {
			case "stash":
				write(t, filepath.Join(h, "a"), "new")
				run("-c", "user.name=test", "-c", "user.email=test@example.invalid", "stash", "push")
			case "ref":
				run("update-ref", "refs/private/keep", "HEAD")
			default:
				run("update-index", "--"+action, "a")
				write(t, filepath.Join(h, "a"), "new")
			}
			tree, e := inspectTemp(t.Context(), h, futureTemp(), false)
			mustTemp(t, e)
			if !tree.wholeBlocked {
				t.Fatal("git container offered")
			}
		})
	}
}

func wheelRecord(name, data string) string {
	hash := sha256.Sum256([]byte(data))
	return fmt.Sprintf("%s,sha256=%s,%d\ndemo.dist-info/RECORD,,\n", name, base64.RawURLEncoding.EncodeToString(hash[:]), len(data))
}
func npmObject(data string) string {
	key := fmt.Sprintf("%x", sha512.Sum512([]byte(data)))
	return "sha512/" + key[:2] + "/" + key[2:4] + "/" + key[4:]
}
func goObject(data string) string {
	key := fmt.Sprintf("%x", sha256.Sum256([]byte(data)))
	return key[:2] + "/" + key + "-d"
}

func TestReviewBackground(t *testing.T) {
	home := testenv.Home(t)
	old := addTemps
	t.Cleanup(func() { addTemps = old })
	called := false
	addTemps = func(*scanner, *Selection) { called = true }
	s := newScanner()
	s.background = true
	s.tempCalls = []tempCall{{}}
	s.run(t.Context(), home, appdir.Config{}, nil, true, nil, nil, nil)
	if called {
		t.Fatal("background scanned temporary trees")
	}
}
func TestReviewRecordMatrix(t *testing.T) {
	testenv.Home(t)
	for _, kind := range []string{"empty", "invalid", "duplicate", "wrong-size", "wrong-hash", "traversal", "missing-self", "unregistered"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			row := wheelRecord("demo.py", "code")
			switch kind {
			case "empty":
				row = ""
			case "invalid":
				row = "demo"
			case "duplicate":
				row += row
			case "wrong-size":
				row = strings.Replace(row, ",4\n", ",5\n", 1)
			case "wrong-hash":
				row = wheelRecord("demo.py", "edit")
			case "traversal":
				row = wheelRecord("../demo.py", "code")
			case "missing-self":
				row = strings.Split(row, "\n")[0]
			case "unregistered":
				write(t, filepath.Join(root, "demo.dist-info/notes.txt"), "keep")
			}
			write(t, filepath.Join(root, "demo.py"), "code")
			write(t, filepath.Join(root, "demo.dist-info/RECORD"), row)
			tree, e := measureTemp(t.Context(), root, futureTemp(), false, "uv-wheel")
			mustTemp(t, e)
			if tree.cache {
				t.Fatal("invalid wheel accepted")
			}
		})
	}
}

func TestReviewBackgroundIndex(t *testing.T) {
	s, _, _ := mixedTemp(t, 0)
	record := Item{Path: s.tempCalls[0].session, Agent: "claudecode"}
	table := writeTable{background: true, Records: map[string]recordTable{}}
	table.update(t.Context(), []Item{record})
	if r := table.Records[record.Path]; !r.DeferredTemp || len(r.Creations) != 0 {
		t.Fatal("background built temporary evidence")
	}
	table.background = false
	table.update(t.Context(), []Item{record})
	if r := table.Records[record.Path]; r.DeferredTemp || len(r.Creations) == 0 {
		t.Fatal("interactive evidence lost")
	}
}

func TestReviewKeptT3(t *testing.T) {
	h := testenv.Home(t)
	write(t, filepath.Join(h, ".t3/caches/npm/_cacache/data"), "keep")
	write(t, filepath.Join(h, "npm"), "#!/bin/sh\nexit 0\n")
	mustTemp(t, os.Chmod(filepath.Join(h, "npm"), 0700))
	t.Setenv("PATH", h)
	r := RunWithDiscovery(h, appdir.Config{}, nil, false)
	r.InteractiveDefaults(nil)
	for _, v := range r.Items {
		if v.Tool == "npm-t3" {
			if v.DeleteMode != ReportOnly || v.DefaultSelected || v.Notice == "" {
				t.Fatal("T3 policy lost")
			}
			return
		}
	}
	t.Fatal("missing T3 cache")
}
