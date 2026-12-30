package scan

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/zixin947/ajk/internal/testenv"
)

func TestTruncatedHistory(t *testing.T) {
	h := sandbox(t)
	p := filepath.Join(h, ".claude/history.jsonl")
	line := "{\"project\":\"/demo\",\"timestamp\":1000000000000}\n  \n"
	write(t, p, line)
	if _, e := claudeHistory(t.Context(), h); e != nil {
		t.Fatal(e)
	}
	write(t, p, line+"{\"timestamp\":")
	if seen, e := claudeHistory(t.Context(), h); e == nil || len(seen) != 1 {
		t.Fatal(seen, e)
	}
}

func TestActivationRead(t *testing.T) {
	p := filepath.Join(sandbox(t), "bin/activate")
	if activationReason(p) == "" {
		t.Error("missing script accepted")
	}
	write(t, p, "export PATH=/bin\n"+strings.Repeat("#", 500000))
	if why := activationReason(p); why != "" {
		t.Error(why)
	}
	write(t, p, "export API_KEY=fixture\n"+strings.Repeat("#", 600000))
	if activationReason(p) == "" {
		t.Error("oversized script accepted")
	}
}

func TestRecordDigest(t *testing.T) {
	root := filepath.Join(sandbox(t), ".venv")
	site := filepath.Join(root, "lib/site-packages")
	write(t, filepath.Join(root, "pyvenv.cfg"), "")
	write(t, filepath.Join(site, "demo/a.pem"), "key")
	for _, hash := range []string{"", recordDigest("old"), recordDigest("key")} {
		write(t, filepath.Join(site, "demo.dist-info/RECORD"), "demo/a.pem,"+hash+",3\ndemo.dist-info/RECORD,,\n")
		if why := protectionFor(t, root, Dependency); (why == "") != (hash == recordDigest("key")) {
			t.Errorf("digest %q: %q", hash, why)
		}
	}
	normal, _ := testenv.Certificates(t)
	write(t, filepath.Join(site, "certifi/cacert.pem"), string(normal))
	if why := protectionFor(t, root, Dependency); why != "" {
		t.Fatal(why)
	}
}
