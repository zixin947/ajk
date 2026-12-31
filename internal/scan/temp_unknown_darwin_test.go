package scan

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/testenv"
	"golang.org/x/sys/unix"
)

func UnknownFixture(t *testing.T, mode string) ([]Item, string) {
	home := testenv.Home(t)
	base := t.TempDir()
	t.Setenv("TMPDIR", base)
	dir := filepath.Join(base, "unknown-root")
	if mode == "space" {
		mustTemp(t, os.MkdirAll(filepath.Join(dir, "my alias"), 0700))
	}
	cache := filepath.Join(dir, "npm/_cacache/content-v2")
	file := filepath.Join(cache, npmObject("data"))
	write(t, file, "data")
	switch mode {
	case "fork":
		mustTemp(t, os.WriteFile(file+"/..namedfork/rsrc", []byte("note"), 0600))
	case "xattr", "dir-attr", "root-attr":
		target := file
		if mode == "dir-attr" {
			target = filepath.Dir(file)
		} else if mode == "root-attr" {
			target = cache
		}
		mustTemp(t, unix.Setxattr(target, "com.example.notes", []byte("note"), 0))
	case "profile":
		write(t, filepath.Join(dir, "Local State"), "profile")
	case "nested":
		write(t, filepath.Join(dir, "npm", "Login Data"), "login")
	case "key", "db", "note":
		write(t, filepath.Join(cache, map[string]string{"key": "client.key", "db": "state.db", "note": "notes.md"}[mode]), "keep")
	case "link":
		mustTemp(t, os.Symlink(home, filepath.Join(cache, "outside")))
	case "root-link":
		mustTemp(t, os.Rename(dir, filepath.Join(home, "actual")))
		mustTemp(t, os.Symlink(filepath.Join(home, "actual"), dir))
	}
	old := tempNow
	if mode != "recent" {
		tempNow = futureTemp
	}
	defer func() { tempNow = old }()
	s := newScanner()
	s.home = home
	s.inventoryRoots = inventoryBases(home)
	appendTemps(s, nil)
	for n := range s.result.Items {
		i := &s.result.Items[n]
		i.LastActivity = i.LastActivity.Add(-10 * 24 * time.Hour)
		i.ProjectActivity = i.LastActivity.UTC().Format(time.RFC3339Nano)
	}
	s.result.InteractiveDefaults(nil)
	return s.result.Items, file
}

func TestUnknownDiscovery(t *testing.T) {
	for _, mode := range []string{"recent", "key", "db", "note", "link", "root-link", "profile", "nested"} {
		t.Run(mode, func(t *testing.T) {
			items, file := UnknownFixture(t, mode)
			if len(items) != 0 {
				t.Fatal("unsafe choice", mode)
			}
			if b, e := os.ReadFile(file); e != nil || string(b) != "data" {
				t.Fatal(e)
			}
		})
	}
}

func TestUnknownScanModes(t *testing.T) {
	home := testenv.Home(t)
	base := t.TempDir()
	t.Setenv("TMPDIR", base)
	root := filepath.Join(base, "unattributed")
	write(t, filepath.Join(root, "npm/_cacache/content-v2", npmObject("ok")), "ok")
	write(t, filepath.Join(root, "node_modules/.package-lock.json"), "{}")
	write(t, filepath.Join(root, "node_modules/notes.md"), string(make([]byte, 2<<20)))
	old := tempNow
	tempNow = futureTemp
	defer func() { tempNow = old }()
	cfg := appdir.Config{}
	preview := RunPhased(t.Context(), home, cfg, nil, nil, func(Result) {})
	found := false
	for _, row := range preview.Inventory {
		for _, member := range row.Members {
			if member.Path == root {
				found = true
			}
		}
	}
	if !found {
		t.Fatal("unverified data missing from inventory")
	}
	for _, r := range []Result{preview, RunContext(t.Context(), home, cfg, nil, &Selection{Paths: []string{root}, Since: time.Now()})} {
		n := 0
		for _, i := range r.Items {
			if i.Temporary() {
				n++
				if i.TempKind != "npm-content" || i.Agent != "" || i.Session != "" || i.DeleteMode != Permanent {
					t.Fatal(i.Notice)
				}
			}
		}
		if n != 1 {
			t.Fatal("missing independent cache", n)
		}
	}
	r := RunBackground(t.Context(), home, cfg)
	for _, i := range r.Items {
		if i.Temporary() {
			t.Fatal("background included temp")
		}
	}
}

func TestTempExtraDataRevalidation(t *testing.T) {
	items, file := UnknownFixture(t, "clean")
	if len(items) != 1 {
		t.Fatal(len(items))
	}
	i := items[0]
	mustTemp(t, i.CheckTemp(t.Context(), ""))
	mustTemp(t, unix.Setxattr(file, "com.example.note", []byte("keep"), 0))
	if i.CheckTemp(t.Context(), "") == nil {
		t.Fatal("late attribute")
	}
	mustTemp(t, unix.Removexattr(file, "com.example.note"))
	// Only the staged root ctime is ignored. Use a fresh proof to isolate that case.
	items, _ = UnknownFixture(t, "clean")
	if len(items) != 1 {
		t.Fatal(len(items))
	}
	i = items[0]
	stage := i.Path + ".stage"
	mustTemp(t, os.Rename(i.Path, stage))
	mustTemp(t, i.CheckTemp(t.Context(), stage))
	mustTemp(t, unix.Setxattr(stage, "com.example.note", []byte("keep"), 0))
	if i.CheckTemp(t.Context(), stage) == nil {
		t.Fatal("staged directory attribute ignored")
	}
}

func WholeFixture(t *testing.T, mode string) ([]Item, string) {
	testenv.Home(t)
	base := t.TempDir()
	t.Setenv("TMPDIR", base)
	root := filepath.Join(base, "test-project")
	if mode == "space" {
		mustTemp(t, os.MkdirAll(filepath.Join(root, "my alias"), 0700))
	}
	if mode != "unknown" {
		write(t, filepath.Join(root, "package.json"), "{}")
	}
	write(t, filepath.Join(root, "npm/_cacache/content-v2", npmObject("data")), "data")
	file := filepath.Join(root, "notes.md")
	write(t, file, "keep")
	if mode != "small" {
		mustTemp(t, os.Truncate(file, 101<<20))
	}
	write(t, filepath.Join(root, "uv/sdists-v9/.git"), "")
	write(t, filepath.Join(root, "client.key"), "key")
	write(t, filepath.Join(root, "nested-repo/.git/refs/heads/test"), "test")
	write(t, filepath.Join(root, "data.db"), "db")
	write(t, filepath.Join(root, "run.sh"), "test")
	switch mode {
	case "app":
		write(t, filepath.Join(root, "x.app/Contents/info"), "x")
	case "browser":
		write(t, filepath.Join(root, "nested/Local State"), "x")
	case "worktree":
		write(t, filepath.Join(root, "nested/.git"), "gitdir: /git")
	case "self":
		t.Setenv("XDG_CACHE_HOME", filepath.Join(root, "cache"))
	case "socket":
		fd, e := unix.Socket(unix.AF_UNIX, unix.SOCK_STREAM, 0)
		mustTemp(t, e)
		defer unix.Close(fd)
		mustTemp(t, unix.Bind(fd, &unix.SockaddrUnix{Name: filepath.Join(root, "s")}))
	case "alias":
		mustTemp(t, os.Rename(root, root+".real"))
		mustTemp(t, os.Symlink(root+".real", root))
	case "hard":
		mustTemp(t, os.Link(file, filepath.Join(root, "second.md")))
	}
	clock := futureTemp
	if mode == "recent" {
		clock = time.Now
	}
	v := Item{Path: root, Project: Project{Root: root}}
	return tempItems(t.Context(), v, clock, nil), root
}
func TestWholeBoundaries(t *testing.T) {
	for _, mode := range []string{"small", "app", "browser", "worktree", "self", "alias", "unknown", "recent", "socket", "hard"} {
		t.Run(mode, func(t *testing.T) {
			items, _ := WholeFixture(t, mode)
			for _, i := range items {
				if i.TempRemainder() {
					if mode != "hard" || i.Size.Estimate() >= 102<<20 {
						t.Fatal(mode, i.Size.Estimate())
					}
					return
				}
			}
			if mode == "hard" {
				t.Fatal("missing")
			}
		})
	}
}

func TestWholeDisplayCache(t *testing.T) {
	items, root := WholeFixture(t, "clean")
	if len(items) != 2 {
		t.Fatal(len(items))
	}
	old := tempNow
	tempNow = futureTemp
	defer func() { tempNow = old }()
	for range 2 {
		rows := displayTemps(t.Context(), Item{Path: root, Project: Project{Root: root}}, nil)
		if len(rows) != 2 || !rows[1].SameTemp(items[1]) || rows[1].TempContents == nil || rows[1].DefaultSelected || rows[1].CheckTemp(t.Context(), "") == nil {
			t.Fatal("display cache must not authorize moves")
		}
		rows[1].Protected = "busy"
		shown, _ := TempRows(rows)
		if len(shown) != 1 {
			t.Fatal("busy remainder shown")
		}
	}
}

func TestNestedPublicTemp(t *testing.T) {
	testenv.Home(t)
	for _, name := range []string{"out/X.app/Contents/x", "user/Default/Local State", "Default/Preferences"} {
		root, e := os.MkdirTemp("/private/tmp", "fixture-test-")
		mustTemp(t, e)
		defer os.RemoveAll(root)
		write(t, filepath.Join(root, name), "x")
		file := filepath.Join(root, "notes")
		if strings.Contains(name, ".app/") {
			file = filepath.Join(root, name)
		}
		write(t, file, "x")
		mustTemp(t, os.Truncate(file, 110<<20))
		items := tempItems(t.Context(), Item{Path: root}, futureTemp, nil)
		if len(items) != 1 || !items[0].TempRemainder() || items[0].DefaultSelected || items[0].DeleteMode != Trash || !strings.Contains(items[0].Notice, "应用或浏览器") {
			t.Errorf("nested %s", name)
		}
	}
}
