package cli

import (
	"bytes"
	"github.com/zixin947/ajk/internal/agent"
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func init() {
	agent.Register(agent.Plugin{ID: "recordfixture", Records: []agent.Record{{Dir: "records", Pattern: "^demo$", Cwd: func([]byte) (string, error) { return "", nil }}}})
}
func TestCleanRecordID(t *testing.T) {
	h := testenv.Home(t)
	f := filepath.Join(h, "records", "demo")
	mustClean(t, os.MkdirAll(filepath.Dir(f), 0700))
	mustClean(t, os.WriteFile(f, []byte("{}"), 0600))
	mustClean(t, os.Chtimes(f, time.Unix(1, 0), time.Unix(1, 0)))
	r := scan.RunWithDiscovery(h, appdir.Config{}, nil, false)
	if len(r.Items) != 1 {
		t.Fatal(r)
	}
	var b bytes.Buffer
	if runClean([]string{"--yes", "--no-agent-roots", "--id", r.Items[0].ID}, &b, false, &b, &b) == 0 {
		t.Fatal("session ID accepted")
	}
	_, err := os.Stat(f)
	mustClean(t, err)
}
