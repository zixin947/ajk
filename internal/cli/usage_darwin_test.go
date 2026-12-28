package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zixin947/ajk/internal/agent"
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/testenv"
)

func init() {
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
