package scan

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"

	"syscall"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/testenv"
)

func TestTempInstalledLayouts(t *testing.T) {
	testenv.Home(t)
	root := t.TempDir()
	put := func(rel, data string) { write(t, filepath.Join(root, rel), data) }
	put("node_modules/.package-lock.json", "{}")
	put("node_modules/rx/package.json", `{"name":"rx","version":"1"}`)
	put("node_modules/rx/util/reportUnhandledError.js", "code")
	put("node_modules/rx/bin/update.sh", "code")
	put(".venv/.lock", "")
	put(".venv/pyvenv.cfg", "cfg")
	put(".venv/bin/activate.nu", "activation")
	put(".venv/bin/demo", "installed")
	put(".venv/lib/python3/site-packages/demo/installation_report.py", "code")
	digest := sha256.Sum256([]byte("installed"))
	hash := base64.RawURLEncoding.EncodeToString(digest[:])
	put(".venv/lib/python3/site-packages/demo.dist-info/RECORD", fmt.Sprintf("../../../bin/demo,sha256=%s,9\ndemo.dist-info/RECORD,,\n", hash))
	put("uv/CACHEDIR.TAG", "cache")
	mkdir(t, filepath.Join(root, "uv/wheels-v5"))

	put("uv/archive-v0/pkg/demo/data.dat", "installed")
	put("uv/archive-v0/pkg/demo.dist-info/RECORD", fmt.Sprintf("demo/data.dat,sha256=%s,9\ndemo.dist-info/RECORD,,\n", hash))
	put("_cacache/tmp/other", "keep")
	put("_cacache/content-v2/"+npmObject("data"), "data")
	put("fixtures/session.jsonl", "keep")
	future := futureTemp().Add(time.Hour)
	mustTemp(t, os.Chtimes(filepath.Join(root, "fixtures/session.jsonl"), future, future))
	tree, e := inspectTemp(t.Context(), root, futureTemp(), false)
	mustTemp(t, e)
	if !tree.wholeBlocked || len(tree.blocks) != 2 {
		for _, b := range tree.blocks {
			t.Log(b.kind)
		}
		t.Fatal(len(tree.blocks))
	}
	put("node_modules/rx/report.png", "unique")
	put(".venv/bin/demo", "modified!")
	put("uv/archive-v0/pkg/demo/data.dat", "modified!")
	put("_cacache/content-v2/screenshot.png", "unique")
	tree, e = inspectTemp(t.Context(), root, futureTemp(), false)
	mustTemp(t, e)
	if len(tree.blocks) != 0 {
		t.Fatal("unexpected files selected", tree.blocks[0].kind)
	}
}
func TestTempActivityScope(t *testing.T) {
	s, root, _ := mixedTemp(t, 1)
	c := tempCall{creation: creation{At: time.Now().Add(time.Hour), Finished: time.Now().Add(time.Hour), Path: root}, session: "other"}
	s.tempCalls = append(s.tempCalls, c)
	resolveTemps(s)
	if len(s.temps) != 1 || !s.temps[0].LastActivity.Before(c.At) {
		t.Fatal("unrelated observation")
	}
	s.temps = nil
	s.tempCalls[len(s.tempCalls)-1].session = s.tempCalls[0].session
	resolveTemps(s)
	if len(s.temps) != 1 || !s.temps[0].LastActivity.Equal(c.Finished) {
		t.Fatal("creator activity lost")
	}
}
func TestTempBulkOwner(t *testing.T) {
	root := testenv.Home(t)
	write(t, filepath.Join(root, "fixture"), "hello")
	f, e := os.Open(root)
	mustTemp(t, e)
	defer f.Close()
	entries, e := readMetadataFD(t.Context(), int(f.Fd()), nil, false, true)
	mustTemp(t, e)
	for _, d := range entries {
		if d.Name() == "fixture" {
			st, e := d.Info()
			mustTemp(t, e)
			if st.Size() != 5 || st.Sys().(*syscall.Stat_t).Uid != uint32(os.Getuid()) {
				t.Fatal("incorrect owner or size")
			}
			return
		}
	}
	t.Fatal("missing entry")
}

func TestTempPackageResources(t *testing.T) {
	testenv.Home(t)
	root := t.TempDir()
	pkg := filepath.Join(root, "node_modules", "example")
	write(t, filepath.Join(root, "node_modules", ".package-lock.json"), "{}")
	write(t, filepath.Join(pkg, "package.json"), `{"name":"example","version":"1"}`)
	for _, rel := range []string{".github/ISSUE_TEMPLATE/bug_report.yml", "descriptions/ReportingOrigin.md", "integration/test.sh", "dist/DeviceEventReporter.js.flow", "docs/use-report.md", "generated/load_report.proto", "dist/images/report.svg", "templates/shell.zsh", "assets/illustration.png"} {
		write(t, filepath.Join(pkg, rel), "bundled")
	}
	inspect := func() int {
		tree, e := inspectTemp(t.Context(), root, futureTemp(), false)
		mustTemp(t, e)
		return len(tree.blocks)
	}
	if inspect() != 0 {
		t.Fatal("manifest and time cannot authorize package assets")
	}
	for _, rel := range []string{"assets/screenshot.png", "docs/report.md", "docs/report.flow", "run.sh", "custom.log", "report.html"} {
		file := filepath.Join(pkg, rel)
		write(t, file, "unique")
		if inspect() != 0 {
			t.Fatal(rel)
		}
		mustTemp(t, os.Remove(file))
	}
	write(t, filepath.Join(pkg, "package.json"), `{"name":"different","version":"1"}`)
	if inspect() != 0 {
		t.Fatal("wrong package")
	}
}
