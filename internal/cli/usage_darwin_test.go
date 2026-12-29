package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/agent"
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/testenv"
)

func init() {
	agent.Register(agent.Plugin{ID: "claudecode", Records: []agent.Record{{Dir: ".claude/projects", Pattern: `^[^/]+/[^/]+\.jsonl$`, Cwd: func(b []byte) (string, error) {
		var v struct{ Cwd string }
		e := json.Unmarshal(b, &v)
		return v.Cwd, e
	}}}})

	agent.Register(agent.Plugin{ID: "pagefixture", DiscoverRecords: true, Records: []agent.Record{{Dir: ".usage-sessions", Pattern: `^[^/]+\.jsonl$`, Session: true}}})
}
func TestUsageAndSessions(t *testing.T) {
	h := testenv.Home(t)
	p, _ := appdir.Resolve()
	dir := filepath.Join(h, ".usage-sessions")
	mustClean(t, os.MkdirAll(dir, 0700))
	mustClean(t, os.WriteFile(filepath.Join(dir, "line\nbreak.jsonl"), []byte("CANARY"), 0600))
	for _, tc := range []struct {
		args     string
		code     int
		contains string
	}{
		{"usage --json", 0, `"sessionFiles":1`},
		{"usage --agent pagefixture --json", 0, `"revealId":null`},
		{"sessions --window 7d --json", 0, `"undatedFiles":0`},
		{"sessions --search absent --json", 0, `"total":0`},
		{"sessions --search absent --shared --json", 2, "usage_args"},
		{"sessions --search absent", 0, "匹配的项目"},
		{"sessions --unassigned --json", 0, `"reason":"unsupported"`},
		{"sessions --unassigned", 0, `line\nbreak`},
		{"sessions --shared --window 30d --json", 2, "usage_args"},
		{"sessions --unassigned --project /a --json", 2, "usage_args"},
		{"sessions --project relative --json", 2, "usage_args"},
		{"sessions --project /unknown --json", 1, "usage_not_found"},
		{"usage --limit 1 --json", 2, "usage_args"},
		{"usage --agent unknown --json", 1, "usage_not_found"},
		{"usage --root /tmp --json", 2, "usage_args"},
		{"sessions --limit 51 --json", 2, "usage_args"},
		{"sessions --window 7 --json", 2, "usage_args"},
		{"sessions --json --clean", 2, "usage_args"},
	} {
		var out, errs bytes.Buffer
		code := run("test", strings.Fields(tc.args), &out, &errs)
		v, empty := &out, &errs
		if tc.code != 0 {
			v, empty = empty, v
		}
		if code != tc.code || empty.Len() > 0 || !strings.Contains(v.String(), tc.contains) || strings.Contains(v.String(), "CANARY") || strings.Contains(tc.args, "--json") && !json.Valid(v.Bytes()) {
			t.Fatal(tc.args, code, out.String(), errs.String())
		}
	}
	for _, f := range []string{p.LastScan(), p.HistoryFile(), filepath.Join(p.State, "agent-usage.json"), filepath.Join(p.State, "usage.json")} {
		if _, e := os.Stat(f); !os.IsNotExist(e) {
			t.Fatal(f)
		}
	}
}

func TestUsageSkipsActionCache(t *testing.T) {
	h := testenv.Home(t)
	p, _ := appdir.Resolve()
	d := filepath.Join(h, ".claude/projects/a")
	mustClean(t, os.MkdirAll(d, 0700))
	header, _ := json.Marshal(map[string]string{"cwd": h})
	mustClean(t, os.WriteFile(filepath.Join(d, "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee.jsonl"), append(header, []byte("\n{\"text\":\"SYNTH-PRIVATE-BODY\"}\n")...), 0600))
	for _, name := range []string{"usage", "sessions"} {
		var b bytes.Buffer
		if run("test", []string{name, "--json"}, &b, &b) != 0 || bytes.Contains(b.Bytes(), []byte("SYNTH-PRIVATE-BODY")) {
			t.Fatal(name)
		}
		for _, file := range []string{filepath.Join(p.Cache, "agent-writes.json"), filepath.Join(p.State, "projects.json"), p.LastScan()} {
			if _, e := os.Stat(file); !os.IsNotExist(e) {
				t.Fatal("wrote", filepath.Base(file))
			}
		}
	}
}

func TestSessionsLargestFirst(t *testing.T) {
	h := testenv.Home(t)
	dir := filepath.Join(h, ".claude/projects/demo")
	mustClean(t, os.MkdirAll(dir, 0700))
	project := filepath.Join(h, "code/app")
	mustClean(t, os.MkdirAll(project, 0700))
	first := "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee.jsonl"
	second := "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeef.jsonl"
	b, _ := json.Marshal(map[string]string{"cwd": project})
	for _, n := range []string{first, second} {
		data := append(b, 10)
		if n == first {
			data = append(data, make([]byte, 1000)...)
		}
		mustClean(t, os.WriteFile(filepath.Join(dir, n), data, 0600))
	}
	old := time.Now().Add(-time.Hour)
	mustClean(t, os.Chtimes(filepath.Join(dir, first), old, old))
	var out, errs bytes.Buffer
	if code := run("test", []string{"sessions", "--project", project, "--limit", "1", "--json"}, &out, &errs); code != 0 || !strings.Contains(out.String(), first) || strings.Contains(out.String(), second) {
		t.Fatal(code, out.String(), errs.String())
	}
}
