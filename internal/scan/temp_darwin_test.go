package scan

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/testenv"
)

// Export only to the external test package so real deletion uses the same
// clock as the synthetic discovery, without changing host timestamps.
func TempFixture(t testing.TB) (Item, string) {
	t.Helper()
	base := t.TempDir()
	t.Setenv("TMPDIR", base)
	at := time.Now().Add(-time.Second)
	dir := filepath.Join(base, "example-test.Abcd12")
	mustTemp(t, os.Mkdir(dir, 0700))
	file := filepath.Join(dir, "report.txt")
	mustTemp(t, os.WriteFile(file, []byte("report"), 0600))
	for n := 0; n < 256; n++ {
		mustTemp(t, os.MkdirAll(filepath.Join(dir, "gocache", fmt.Sprintf("%02x", n)), 0700))
	}
	mustTemp(t, os.WriteFile(filepath.Join(dir, "gocache", "README"), []byte(goCacheReadme), 0600))
	mustTemp(t, os.WriteFile(filepath.Join(dir, "gocache", goObject("artifact")), []byte("artifact"), 0600))
	f := filepath.Join(base, "session.jsonl")
	args, _ := json.Marshal(map[string]string{"cmd": "mktemp -d " + dir[:len(dir)-6] + "XXXXXX"})
	var b strings.Builder
	fmt.Fprintf(&b, `{"timestamp":%q,"type":"response_item","payload":{"type":"function_call","name":"exec_command","call_id":"abc","arguments":%q}}`+"\n", at.Format(time.RFC3339Nano), args)
	fmt.Fprintf(&b, `{"timestamp":%q,"type":"response_item","payload":{"type":"function_call_output","call_id":"abc","output":"Process exited with code 0\nOutput:\n%s\n"}}`+"\n", time.Now().Format(time.RFC3339Nano), dir)
	mustTemp(t, os.WriteFile(f, []byte(b.String()), 0600))
	record := Item{Path: f, Agent: "codex"}
	table, _, err := readRecord(t.Context(), record, recordTable{})
	mustTemp(t, err)
	s := &scanner{}
	collectTemps(s, record, table)
	resolveTemps(s)
	if len(s.temps) != 1 {
		t.Fatalf("creations: %+v", table.Creations)
	}
	if len(tempItems(t.Context(), s.temps[0], time.Now, map[string]tempRecord{})) != 0 {
		t.Fatal("recent")
	}
	items := tempItems(t.Context(), s.temps[0], futureTemp, map[string]tempRecord{})
	if len(items) == 0 {
		t.Fatal("no items")
	}
	item := items[0]
	if !item.Rebuildable {
		t.Fatalf("missing candidate %v", item.Notice)
	}
	return item, file
}
func futureTemp() time.Time { return time.Now().Add(10 * 24 * time.Hour) }
func mustTemp(t testing.TB, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func TestTempProtection(t *testing.T) {
	testenv.Home(t)
	for _, mode := range []string{"symlink", "git", "worktree", "overwrite", "unattended", "snapshot", "hardlink"} {
		t.Run(mode, func(t *testing.T) {
			i, file := TempFixture(t)
			mustTemp(t, i.CheckTemp(t.Context(), ""))
			switch mode {
			case "symlink":
				mustTemp(t, os.Symlink(file, file+".link"))
			case "git":
				mustTemp(t, os.Mkdir(filepath.Join(i.Path, ".git"), 0700))
			case "worktree":
				mustTemp(t, os.WriteFile(filepath.Join(i.Path, ".git"), []byte("gitdir: elsewhere"), 0600))
			case "overwrite":
				f, e := os.Stat(file)
				mustTemp(t, e)
				mustTemp(t, os.WriteFile(file, []byte("unique"), 0600))
				mustTemp(t, os.Chtimes(file, f.ModTime(), f.ModTime()))

			case "unattended":
				i.Unattended = true
			case "snapshot":
				i.temp = nil
			case "hardlink":
				mustTemp(t, os.Link(file, file+".copy"))
			}
			if i.CheckTemp(t.Context(), "") == nil {
				t.Fatal("accepted change")
			}
		})
	}
}
func TestTempEvidence(t *testing.T) {
	testenv.Home(t)
	for _, line := range []string{
		`{"timestamp":"2026-01-01T00:00:00Z","type":"assistant","message":{"content":[{"type":"text","text":"mkdir -p /tmp/example.ZZZZZZ"}]}}`,
		`{"timestamp":"2026-01-01T00:00:00Z","type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"a","content":"/tmp/example.ZZZZZZ"}]}}`,
		`{"timestamp":"2026-01-01T00:00:00Z","type":"response_item","payload":{"type":"custom_tool_call","name":"exec","call_id":"a","input":"// tools.exec_command({cmd:'mkdir /tmp/example.ZZZZZZ'})"}}`,
	} {
		var r recordTable
		for _, agent := range []string{"codex", "claudecode"} {
			temporaryCalls(&r, agent, []byte(line))
		}
		if len(r.Creations) != 0 {
			t.Fatal("non-command mention")
		}
	}
}
func BenchmarkTempTree(b *testing.B) {
	testenv.Home(b)
	i, _ := TempFixture(b)
	for n := 0; n < 10000; n++ {
		mustTemp(b, os.WriteFile(filepath.Join(i.Path, fmt.Sprint(n)), nil, 0600))
	}
	b.ResetTimer()
	for range b.N {
		_, err := inspectTemp(context.Background(), i.Path, futureTemp(), false)
		mustTemp(b, err)
	}
}

func TestTempOwnerAndVolume(t *testing.T) {
	testenv.Home(t)
	st := &syscall.Stat_t{Dev: 7, Uid: uint32(os.Getuid())}
	if !tempOwner(st, 7) || tempOwner(st, 8) {
		t.Fatal("volume boundary")
	}
	st.Uid++
	if tempOwner(st, 7) {
		t.Fatal("other owner")
	}
}

func TestTempActiveSession(t *testing.T) {
	s, root, _ := mixedTemp(t, 2)
	s.tempCalls = append(s.tempCalls, tempCall{creation: creation{Path: root, Call: "pending", At: time.Now()}})
	resolveTemps(s)
	if len(s.temps) != 0 {
		t.Fatal("pending command")
	}
}
func TestTempClaude(t *testing.T) {
	testenv.Home(t)
	var r recordTable
	temporaryCalls(&r, "claudecode", []byte(`{"timestamp":"2026-01-01T00:00:00Z","type":"assistant","message":{"content":[{"type":"tool_use","id":"a","name":"Bash","input":{"command":"mkdir /tmp/example.ZZZZZZ"}}]}}`))
	temporaryCalls(&r, "claudecode", []byte(`{"timestamp":"2026-01-01T00:00:01Z","type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"a","content":""}]}}`))
	var s scanner
	collectTemps(&s, Item{Agent: "claudecode"}, r)
	if len(s.tempCalls) != 1 || !s.tempCalls[0].Mention || s.tempCalls[0].Template {
		t.Fatal("mkdir granted creation evidence")
	}
}

func TestTempCacheWithReport(t *testing.T) {
	testenv.Home(t)
	i, _ := TempFixture(t)
	mustTemp(t, os.WriteFile(filepath.Join(i.Path, "report.png"), []byte("unique"), 0600))
	tree, err := inspectTemp(t.Context(), i.ActivityRoot, futureTemp(), false)
	mustTemp(t, err)
	if len(tree.blocks) != 0 {
		t.Fatal("unexpected file in default selection")
	}
}

func TestTempEvidenceRetry(t *testing.T) {
	testenv.Home(t)
	item, _ := TempFixture(t)
	r := Item{Path: item.TempSession(), Agent: "codex"}
	b, e := os.ReadFile(r.Path)
	mustTemp(t, e)
	first, _, _ := strings.Cut(string(b), "\n")
	mustTemp(t, os.WriteFile(r.Path, []byte("{}\n"+first), 0600))
	old, _, e := readRecord(t.Context(), r, recordTable{})
	mustTemp(t, e)
	mustTemp(t, os.WriteFile(r.Path, append([]byte("{}\n"), b...), 0600))
	next, _, e := readRecord(t.Context(), r, old)
	mustTemp(t, e)
	if len(next.Creations) != 1 {
		t.Fatal(len(next.Creations))
	}
	next.DeferredTemp = true
	table := writeTable{Records: map[string]recordTable{r.Path: next}}
	mustTemp(t, os.Remove(r.Path))
	table.update(t.Context(), []Item{r})
	if !table.Records[r.Path].DeferredTemp || table.Records[r.Path].Read != next.Read {
		t.Fatal("lost deferred evidence")
	}
}
func TestTempAgentData(t *testing.T) {
	s, root, _ := mixedTemp(t, 1)
	resolveTemps(s)
	node := filepath.Join(root, "home/code/node_modules")
	write(t, filepath.Join(node, ".claude/projects/session.jsonl"), "keep")
	write(t, filepath.Join(root, ".codex/sessions/example.jsonl"), "keep")
	file := filepath.Join(root, "notes/report.png")
	mustTemp(t, os.Truncate(file, 110<<20))
	for _, i := range tempItems(t.Context(), s.temps[0], futureTemp, map[string]tempRecord{}) {
		if i.TempRemainder() || i.Path == node {
			t.Fatal("agent data offered")
		}
	}
}
