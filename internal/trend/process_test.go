package trend

import (
	"encoding/json"
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/clean"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestUsageProcesses(t *testing.T) {
	if !recorded {
		t.Skip("usage disabled")
	}
	at := time.Date(2026, 2, 4, 10, 0, 0, 0, time.Local)
	if arg := os.Getenv("AJK_USAGE_TEST_OFFSET"); arg != "" {
		offset, e := time.ParseDuration(arg)
		if e != nil {
			t.Fatal(e)
		}
		h := os.Getenv("HOME")
		Record(appdir.Paths{State: h}, scan.Result{Roots: []string{h}, ReadableRoot: true}, at.Add(offset), true)
		return
	}
	h := testenv.Home(t)
	run := func(arg string) *exec.Cmd {
		c := exec.Command(os.Args[0], "-test.run=^TestUsageProcesses$")
		c.Env = append(os.Environ(), "AJK_USAGE_TEST_OFFSET="+arg)
		return c
	}
	for _, arg := range []string{"24h", "0h", "-1h"} {
		if b, e := run(arg).CombinedOutput(); e != nil {
			t.Fatal(e, string(b))
		}
	}
	a, b := run("48h"), run("72h")
	if e := a.Start(); e != nil {
		t.Fatal(e)
	}
	if e := b.Run(); e != nil {
		t.Fatal(e)
	}
	if e := a.Wait(); e != nil {
		t.Fatal(e)
	}
	var rows []sample
	data, e := os.ReadFile(filepath.Join(h, "usage.json"))
	if e != nil {
		t.Fatal(e)
	}
	if json.Unmarshal(data, &rows) != nil || len(rows) != 4 || !rows[0].Time.Equal(at) {
		t.Fatal(rows)
	}
}

func TestUsageTimeout(t *testing.T) {
	if !recorded {
		t.Skip("usage disabled")
	}
	h := testenv.Home(t)
	p := appdir.Paths{State: h}
	r := scan.Result{ReadableRoot: true, Roots: []string{h}}
	release, e := clean.Lock(p)
	if e != nil {
		t.Fatal(e)
	}
	defer release()
	Record(p, r, time.Now().Add(-48*time.Hour), true)
	lock, e := clean.UsageLock(p)
	if e != nil {
		t.Fatal(e)
	}
	defer lock()
	start := time.Now()
	if Record(p, r, start, true) == nil || time.Since(start) > 4*time.Second {
		t.Fatal("comparison blocked")
	}
	var rows []sample
	b, e := os.ReadFile(filepath.Join(h, "usage.json"))
	if e != nil || json.Unmarshal(b, &rows) != nil || len(rows) != 1 {
		t.Fatal(e, rows)
	}
}
