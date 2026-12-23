package trend

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/history"
	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestWindowsDaily(t *testing.T) {
	home := testenv.Home(t)
	p := appdir.Paths{State: home}
	now := time.Now()
	item := scan.Item{Path: filepath.Join(home, "app", "dist"), Kind: scan.Build, Size: scan.Size{Bytes: 100e6}, Project: scan.Project{Root: filepath.Join(home, "app"), Name: "app"}}
	r := scan.Result{ReadableRoot: true, Roots: []string{home}, Items: []scan.Item{item}}
	if Record(p, r, now.Add(-48*time.Hour), true) != nil {
		t.Fatal("nothing to compare with")
	}
	j, err := history.Start(p.HistoryFile(), "test")
	must(t, err)
	must(t, j.Write(history.Event{Type: "item", ID: "x", Path: item.Path, ProjectRoot: item.Project.Root, Result: &safety.Result{Bytes: 80e6}}))
	j.Close()
	r.Items[0].Size.Bytes = 90e6
	got := Record(p, r, time.Now(), true)
	if got == nil || got.Added != 70e6 || got.Cleaned != 80e6 || got.Net != -10e6 || got.Days != 2 || len(got.Points) != 2 || len(got.Projects) != 1 || got.Projects[0].Name != "app" {
		t.Fatalf("%+v", got)
	}
}

func TestWindowsMovingRoots(t *testing.T) {
	home := testenv.Home(t)
	now := time.Now()
	dir := func(name string) string {
		path := filepath.Join(home, name)
		must(t, os.MkdirAll(path, 0700))
		return path
	}
	size := func(n int64) Project { return Project{Delta: Delta{Net: n}} }
	kept, expired, widened, part, fresh, found := dir("kept"), dir("expired"), dir("widened"), dir("part"), dir("fresh"), dir("found")
	deleted, unplugged := filepath.Join(home, "deleted"), noDrive(t)+`\app`
	born := now.Add(-300 * time.Hour)
	stamp(t, found, born)

	before := sample{Point: Point{Time: now.Add(-169 * time.Hour)}, Roots: []string{kept, expired, filepath.Join(widened, "web"), filepath.Join(part, "web"), deleted, unplugged}, Projects: map[string]Project{
		kept: size(100e6), expired: size(500e6), widened: size(10e6), part: size(10e6), deleted: size(40e6), unplugged: size(900e6),
	}}
	after := sample{Point: Point{Time: now}, Roots: []string{kept, widened, filepath.Join(part, "web"), fresh, found}, Projects: map[string]Project{
		kept: size(160e6), widened: size(800e6), part: size(70e6), fresh: size(90e6), found: size(700e6),
	}}
	log := filepath.Join(home, "history.jsonl")
	j, err := history.Start(log, "test")
	must(t, err)
	must(t, j.Write(history.Event{Type: "item", ID: "x", Path: filepath.Join(expired, "dist"), ProjectRoot: expired, Result: &safety.Result{Bytes: 300e6}}))
	j.Close()
	after.Time = time.Now()
	for _, projects := range []map[string]Project{before.Projects, after.Projects} {
		for root, p := range projects {
			p.Root = root
			projects[root] = p
		}
	}

	got := compare([]sample{before, after}, log)
	// kept 60, part 60 and fresh 90 grew. deleted is 40 less. The others were
	// not seen in full both times.
	if got == nil || got.Added != 210e6 || got.Net != 170e6 || got.Cleaned != 0 || len(got.Projects) != 3 || got.Projects[0].Root != fresh {
		t.Fatalf("%+v", got)
	}
}

// noDrive is a letter without a drive.
func noDrive(t *testing.T) string {
	t.Helper()
	for c := 'Z'; c > 'C'; c-- {
		if _, err := os.Stat(string(c) + `:\`); os.IsNotExist(err) {
			return string(c) + ":"
		}
	}
	t.Skip("every letter is taken")
	return ""
}

func stamp(t *testing.T, path string, at time.Time) {
	t.Helper()
	name, err := syscall.UTF16PtrFromString(path)
	must(t, err)
	h, err := syscall.CreateFile(name, syscall.GENERIC_WRITE, syscall.FILE_SHARE_READ, nil, syscall.OPEN_EXISTING, syscall.FILE_FLAG_BACKUP_SEMANTICS, 0)
	must(t, err)
	defer syscall.CloseHandle(h)
	c := syscall.NsecToFiletime(at.UnixNano())
	must(t, syscall.SetFileTime(h, &c, nil, nil))
}
