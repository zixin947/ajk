package cli

import (
	"bytes"
	"encoding/json"
	"github.com/zixin947/ajk/internal/agent"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"os"
	"path/filepath"
	"testing"
)

func init() {
	agent.Register(agent.Plugin{ID: "usagefixture", Storage: []agent.Storage{{Kind: "database", Path: ".codex/logs_2.sqlite", Note: "test"}}})
}
func TestStorageCLI(t *testing.T) {
	h := testenv.Home(t)
	p := filepath.Join(h, ".codex/logs_2.sqlite")
	mustClean(t, os.MkdirAll(filepath.Dir(p), 0700))
	mustClean(t, os.WriteFile(p, []byte("data"), 0600))
	var b bytes.Buffer
	if runScan([]string{"--json"}, &b, &b) != 0 {
		t.Fatal(b.String())
	}
	var r scan.Result
	mustClean(t, json.Unmarshal(b.Bytes(), &r))
	if len(r.Items) != 1 || r.TotalBytes != 4 || r.ReclaimableBytes != 0 || r.Items[0].Kind != scan.AgentStorage {
		t.Fatal(r)
	}
	b.Reset()
	if runClean([]string{"--yes", "--id", r.Items[0].ID}, &b, false, &b, &b) == 0 {
		t.Fatal(b.String())
	}
	_, err := os.Stat(p)
	mustClean(t, err)
}
