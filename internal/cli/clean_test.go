package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/history"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
)

type fixture struct {
	t     *testing.T
	root  string
	paths appdir.Paths
}

func mustClean(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func setupClean(t *testing.T) fixture {
	home := testenv.Home(t)
	paths, err := appdir.Resolve()
	mustClean(t, err)
	root := filepath.Join(home, "demo")
	mustClean(t, os.MkdirAll(root, 0700))
	mustClean(t, os.WriteFile(filepath.Join(root, "package.json"), []byte("{}"), 0600))
	old := time.Now().Add(-240 * time.Hour)
	mustClean(t, os.Chtimes(filepath.Join(root, "package.json"), old, old))
	testenv.Remember(t, "fixture", root)
	return fixture{t, root, paths}
}

func (f fixture) add(name, file string, old bool) string {
	dir := filepath.Join(f.root, name)
	mustClean(f.t, os.MkdirAll(dir, 0700))
	path := filepath.Join(dir, file)
	mustClean(f.t, os.WriteFile(path, make([]byte, 4096), 0600))
	if old {
		then := time.Now().Add(-10 * 24 * time.Hour)
		for _, p := range []string{path, dir} {
			mustClean(f.t, os.Chtimes(p, then, then))
		}
	}
	return dir
}

func (f fixture) clean(code int, input string, args ...string) string {
	f.t.Helper()
	var out, errs bytes.Buffer
	got := runClean(append([]string{"--root", f.root}, args...), strings.NewReader(input), input != "", &out, &errs)
	if got != code {
		f.t.Fatalf("exit %d: %s %s", got, out.String(), errs.String())
	}
	return out.String()
}

func (f fixture) exists(path string, want bool) {
	f.t.Helper()
	_, err := os.Stat(path)
	if want && err != nil || !want && !os.IsNotExist(err) {
		f.t.Fatalf("%s wanted exists=%v: %v", path, want, err)
	}
}

func TestCleanSafe(t *testing.T) {
	f := setupClean(t)
	old := f.add(".turbo", "app", true)
	recent := f.add("node_modules", ".package-lock.json", false)
	key := f.add("build", ".env", true)
	kept := f.add(".next", "app", true)
	var buf bytes.Buffer
	if runProtect([]string{"add", kept}, &buf, &buf) != 0 {
		t.Fatal(buf.String())
	}
	f.clean(2, "")
	f.clean(1, "", "--yes", "--id", "missing")
	var p plan
	mustClean(t, json.Unmarshal([]byte(f.clean(0, "", "--dry-run", "--json")), &p))
	if p.Schema != 1 || p.RunID == "" || p.Planned != 1 || len(p.Protected) != 2 || p.Protected[0].Protected != "白名单" {
		t.Fatalf("%+v", p)
	}
	f.exists(old, true)
	f.exists(f.paths.HistoryFile(), false)
	output := f.clean(0, "", "--safe", "--yes")
	t.Log(strings.ReplaceAll(output, filepath.Dir(p.Items[0].Path), "~/demo"))
	f.exists(old, false)
	for _, d := range []string{recent, key, kept} {
		f.exists(d, true)
	}
	data, err := os.ReadFile(f.paths.HistoryFile())
	mustClean(t, err)
	lines := bytes.Split(bytes.TrimSpace(data), []byte("\n"))
	if len(lines) != 4 {
		t.Fatal(string(data))
	}
	for i, kind := range []string{"run-start", "item", "item", "run-end"} {
		var e history.Event
		mustClean(t, json.Unmarshal(lines[i], &e))
		if e.Type != kind || e.Pending != (i == 1) || i == 1 && (e.Result == nil || e.Result.StagingPath == "" || e.Result.Error == "") {
			t.Fatal(e)
		}
	}
	buf.Reset()
	if runHistory([]string{"--json", "--limit", "1"}, &buf, &buf) != 0 || !strings.Contains(buf.String(), `"success":1`) {
		t.Fatal(buf.String())
	}
}

func TestCleanInteractive(t *testing.T) {
	f := setupClean(t)
	d := f.add("dist", "app", false)
	f.clean(0, "1\n\nno\n")
	f.exists(d, true)
	f.exists(f.paths.HistoryFile(), false)
	f.clean(0, "1\na\n\nyes\n")
	f.exists(d, true)
	f.clean(0, "n\n1\n\nyes\n")
	f.exists(d, false)
}

func TestCleanRequiresJournal(t *testing.T) {
	f := setupClean(t)
	d := f.add(".turbo", "app", true)
	mustClean(t, os.MkdirAll(f.paths.HistoryFile(), 0700))
	f.clean(1, "", "--yes")
	f.exists(d, true)
}

func TestCleanIDsAndProjectProtection(t *testing.T) {
	f := setupClean(t)
	d := f.add("dist", "app", false)
	other := f.add("build", "app", true)
	var buf bytes.Buffer
	mustClean(t, os.MkdirAll(f.paths.Config, 0700))
	mustClean(t, os.WriteFile(f.paths.ConfigFile(), []byte(`{"other":5,"protect":{"future":42}}`), 0600))
	protect := func(cmd string) {
		if runProtect([]string{cmd, f.root}, &buf, &buf) != 0 {
			t.Fatal(buf.String())
		}
	}
	protect("add")
	cfg, err := f.paths.ReadConfig()
	mustClean(t, err)
	if len(cfg.Protect.Projects) != 1 {
		t.Fatal(cfg)
	}
	var p plan
	mustClean(t, json.Unmarshal([]byte(f.clean(0, "", "--dry-run", "--json")), &p))
	if len(p.Protected) != 2 {
		t.Fatal(p)
	}
	id := p.Protected[1].ID
	f.clean(0, "", "--yes", "--id", id)
	f.exists(d, true)
	protect("remove")
	data, err := os.ReadFile(f.paths.ConfigFile())
	mustClean(t, err)
	if !bytes.Contains(data, []byte(`"future":42`)) || !bytes.Contains(data, []byte(`"other":5`)) {
		t.Fatal(string(data))
	}
	f.clean(0, "", "--yes", "--id", id)
	f.exists(d, false)
	f.exists(other, true)
	mustClean(t, os.WriteFile(f.paths.ConfigFile(), []byte("{"), 0600))
	f.clean(1, "", "--yes")
	f.exists(other, true)
}

func TestCleanStaging(t *testing.T) {
	f := setupClean(t)
	name := ".dist.ajk-deleting-" + strings.Repeat("A", 26)
	f.add(name, "app", false)
	for _, bad := range []string{name + "A", name[1:], name[:len(name)-1], name + "!"} {
		f.add(bad, "app", true)
	}
	var p plan
	mustClean(t, json.Unmarshal([]byte(f.clean(0, "", "--dry-run", "--json")), &p))
	if len(p.Items) != 1 || p.Planned != 0 || p.Items[0].Kind != "build" || p.Items[0].Project.Name != "demo" || filepath.Base(p.Items[0].Path) != name {
		t.Fatal(p)
	}
}

type beforeConfirm func()

func (fn beforeConfirm) Read(b []byte) (int, error) { fn(); return copy(b, "\nyes\n"), nil }

func TestCleanRecheck(t *testing.T) {
	f := setupClean(t)
	dir := f.add(".turbo", "app", true)
	var out bytes.Buffer
	input := beforeConfirm(func() { mustClean(t, os.WriteFile(filepath.Join(dir, ".env"), []byte("test"), 0600)) })
	// An explicit selection exercises the final deletion guard even when
	// interactive defaults are now withdrawn before confirmation.
	r := scan.Run(os.Getenv("HOME"), appdir.Config{}, []string{f.root})
	if len(r.Items) != 1 {
		t.Fatal(r.Items)
	}
	if code := runClean([]string{"--root", f.root, "--id", r.Items[0].ID, "--json"}, input, true, &out, &bytes.Buffer{}); code != 1 {
		t.Fatalf("%d %s", code, out.String())
	}
	var p plan
	mustClean(t, json.Unmarshal(out.Bytes(), &p))
	if p.Failed != 1 || p.Bytes != 0 || !p.Complete {
		t.Fatal(p)
	}
	f.exists(dir, true)
	runs, err := history.Read(f.paths.HistoryFile())
	mustClean(t, err)
	if len(runs) != 1 || runs[0].Failed != 1 || !runs[0].Complete {
		t.Fatal(runs)
	}
}

func TestCleanListing(t *testing.T) {
	testenv.Home(t)
	now := time.Now()
	p := plan{Items: []choice{
		{Item: scan.Item{Path: "dist", Kind: scan.Build, LastActivity: now, Size: scan.Size{Bytes: 1000}}},
		{Item: scan.Item{Path: "node_modules", Kind: scan.Dependency, Agent: "codex", LastActivity: now.Add(-10 * 24 * time.Hour), Size: scan.Size{Bytes: 2000}}, Selected: true},
	}}
	for _, interactive := range []bool{false, true} {
		p.DryRun = !interactive
		var out bytes.Buffer
		confirm(&p, strings.NewReader("\nno\n"), &out, interactive)
		for _, want := range []string{`1 [ ] build 未知 1.0 KB 最近活动 刚刚 "dist"`, `2 [x] dependency codex 2.0 KB 最近活动 10 天前 "node_modules"`, "计划清理 1 项，共 2.0 KB"} {
			if !strings.Contains(out.String(), want) {
				t.Errorf("interactive=%v missing %q in %s", interactive, want, out.String())
			}
		}
	}
}

func TestOwnFiles(t *testing.T) {
	f := setupClean(t)
	d := f.add("dist", "notes.md", true)
	b := f.add("build", "ICON.ICNS", true)
	f.clean(0, "", "--yes")
	f.exists(d, true)
	f.exists(b, true)
}

func TestDependencySecretsSafe(t *testing.T) {
	f := setupClean(t)
	dir := f.add("node_modules", "private.key", true)
	var p plan
	mustClean(t, json.Unmarshal([]byte(f.clean(0, "", "--dry-run", "--json", "--safe")), &p))
	if p.Planned != 0 || len(p.Protected) != 1 || p.Protected[0].DefaultSelected {
		t.Fatal(p)
	}
	f.clean(0, "", "--safe", "--yes")
	f.exists(filepath.Join(dir, "private.key"), true)
}

func TestDependencyPackageFixtures(t *testing.T) {
	f := setupClean(t)
	dir := filepath.Join(f.root, "node_modules")
	for _, file := range []string{
		".package-lock.json", "npm-pkg/package.json", "npm-pkg/test/private.key",
		".modules.yaml", ".pnpm/example@1.0.0/node_modules/example/package.json", ".pnpm/example@1.0.0/node_modules/example/test.sqlite",
		".yarn-integrity", ".yarn-state.yml", "@scope/pkg/package.json", "@scope/pkg/fixtures/.env.example",
	} {
		path := filepath.Join(dir, file)
		mustClean(t, os.MkdirAll(filepath.Dir(path), 0700))
		mustClean(t, os.WriteFile(path, []byte("{}"), 0600))
	}
	for path, name := range map[string]string{"npm-pkg": "npm-pkg", "@scope/pkg": "@scope/pkg", ".pnpm/example@1.0.0/node_modules/example": "example"} {
		mustClean(t, os.WriteFile(filepath.Join(dir, path, "package.json"), []byte(`{"name":"`+name+`","version":"1.0.0"}`), 0600))
	}
	if os.PathSeparator != '\\' {
		mustClean(t, os.Symlink(".pnpm/example@1.0.0/node_modules/example", filepath.Join(dir, "example")))
	}
	var p plan
	mustClean(t, json.Unmarshal([]byte(f.clean(0, "", "--dry-run", "--json")), &p))
	if len(p.Items) != 1 || len(p.Protected) != 0 {
		t.Fatal(p)
	}
	f.clean(0, "", "--id", p.Items[0].ID, "--yes")
	f.exists(dir, false)
}

func TestBuildDatabasePreview(t *testing.T) {
	f := setupClean(t)
	dir := f.add(".next", "store.sqlite", true)
	var p plan
	mustClean(t, json.Unmarshal([]byte(f.clean(0, "", "--dry-run", "--safe", "--json")), &p))
	if p.Planned != 0 || len(p.Protected) != 1 || p.Protected[0].DefaultSelected {
		t.Fatal(p)
	}
	f.clean(0, "", "--yes", "--safe")
	f.exists(filepath.Join(dir, "store.sqlite"), true)
}

func TestConfirmRecordsReadOnly(t *testing.T) {
	testenv.AgedDirectories(t, &scan.OutputDirectoryTime)
	f := setupClean(t)
	f.add("node_modules", ".package-lock.json", true)
	out := f.clean(0, "\nyes\n")
	if strings.Contains(out, "回收站") || !strings.Contains(out, "日志和会话不会清理") || !strings.Contains(out, "永久删除") {
		t.Fatal(out)
	}
}
