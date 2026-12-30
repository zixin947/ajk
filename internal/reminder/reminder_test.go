package reminder

import (
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestReminder(t *testing.T) {
	h := testenv.Home(t)
	p, e := appdir.Resolve()
	if e != nil {
		t.Fatal(e)
	}
	cfg, e := p.ReadConfig()
	if e != nil {
		t.Fatal(e)
	}
	root := filepath.Join(h, "project")
	dist := filepath.Join(root, ".next")
	must := func(e error) {
		if e != nil {
			t.Fatal(e)
		}
	}
	must(os.MkdirAll(dist, 0700))
	must(os.WriteFile(filepath.Join(root, "package.json"), []byte("{}"), 0600))
	file := filepath.Join(dist, "file")
	must(os.WriteFile(file, []byte("abc"), 0600))
	now := time.Now()
	old := now.Add(-10 * 24 * time.Hour)
	must(os.Chtimes(filepath.Join(root, "package.json"), old, old))
	must(os.Chtimes(file, old, old))
	must(os.Chtimes(dist, old, old))
	testenv.Remember(t, "fixture", root)
	cfg.Roots = []string{root}
	must(p.SaveConfig(cfg))
	if _, ok := tick(t.Context(), now, now.Add(23*time.Hour)); ok {
		t.Fatal("early")
	}
	r := cfg.Preferences.Reminder
	want := scan.Run(h, cfg, []string{root}).Items[0].Size.Estimate()
	if want <= 0 {
		t.Fatal(want)
	}
	for _, n := range []int64{want, want - 1} {
		r.Threshold = n
		must(Save(r))
		u, ok := tick(t.Context(), now, now.Add(24*time.Hour))
		if !ok || u.Err != nil || u.Bytes != want || u.Notify != (n < want) {
			t.Fatal(u)
		}
	}
	r.Enabled = false
	must(Save(r))
	if _, ok := tick(t.Context(), old, now); ok {
		t.Fatal("disabled")
	}
	_, e = os.Stat(file)
	must(e)
}
