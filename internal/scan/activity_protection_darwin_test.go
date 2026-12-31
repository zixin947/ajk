package scan

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
	write(t, p, "export PATH=/bin\n"+strings.Repeat("#", 600000))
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

func TestBadHistoryTimeBlocksFallback(t *testing.T) {
	h := sandbox(t)
	root := filepath.Join(h, "code/demo")
	write(t, filepath.Join(root, "package.json"), "{}")
	write(t, filepath.Join(h, ".claude/history.jsonl"), fmt.Sprintf(`{"timestamp":"bad","project":%q}`, root))
	seen, err := claudeHistory(t.Context(), h)
	if err == nil {
		t.Fatal("malformed timestamp accepted")
	}
	old := time.Now().Add(-45 * 24 * time.Hour)
	i := Item{Kind: Dependency, ActivityRoot: root, ProjectActivity: old.Format(time.RFC3339), LastActivity: old, Size: Size{Status: "complete"}, Restore: "locked", Rebuildable: true, DefaultSelected: true}
	// Model the root file's ctime aging beyond the no-record cutoff.
	i.markNoRecord(true, time.Now().Add(31*24*time.Hour))
	picked := func() bool {
		r := Result{Items: []Item{i}}
		r.InteractiveDefaults(nil)
		return r.Items[0].DefaultSelected
	}
	if !picked() {
		t.Fatal("fallback control was not eligible")
	}
	at, ok := seen[root]
	if !ok || !at.IsZero() {
		t.Fatal("project with unknown activity missing")
	}
	veto([]*Item{&i}, at)
	if picked() {
		t.Fatal("bad timestamp allowed fallback")
	}
}

func TestRepeatedRecord(t *testing.T) {
	root := sandbox(t)
	site := "lib/site-packages/"
	rel := site + "demo.dist-info/RECORD"
	file := site + "demo/a.pem"
	write(t, filepath.Join(root, file), "key")
	row := "demo/a.pem," + recordDigest("key") + ",3\n"
	write(t, filepath.Join(root, rel), "demo/a.pem,"+recordDigest("old")+",3\n"+strings.Repeat(row, 4)+"demo.dist-info/RECORD,,\n")
	v := environmentFiles{root: root, candidates: map[string]int64{file: 3}}
	budget := int64(1 << 20)
	v.record(t.Context(), rel, &budget)
	if len(v.candidates) != 0 {
		t.Fatal("matching file rejected")
	}
}

func TestCancelledRecordDigest(t *testing.T) {
	p := filepath.Join(sandbox(t), "large.pem")
	write(t, p, strings.Repeat("x", 512<<10))
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	if recordDigestForFile(&onHistoryRead{Context: ctx, trigger: cancel}, p, 512<<10) != "" {
		t.Fatal("cancelled digest accepted")
	}
}
