package cli

import (
	"bytes"
	"github.com/zixin947/ajk/internal/testenv"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestQuotedRestore(t *testing.T) {
	d := filepath.Join(testenv.Home(t), "demo\x1b[31m")
	if e := os.MkdirAll(filepath.Join(d, "node_modules"), 0700); e != nil {
		t.Fatal(e)
	}
	for _, f := range []string{"package.json", "package-lock.json"} {
		if e := os.WriteFile(filepath.Join(d, f), []byte("{}"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	var out bytes.Buffer
	if runScan([]string{"--root", d}, &out, &out) != 0 || strings.Contains(out.String(), "\x1b") || !strings.Contains(out.String(), `恢复依据 locked，在 "`) || !strings.Contains(out.String(), `demo\x1b[31m" 运行 npm ci`) {
		t.Fatal(out.String())
	}
}
