package scan

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
	"github.com/zixin947/ajk/internal/agent"
	"github.com/zixin947/ajk/internal/appdir"
)

var morning = time.Date(2026, 1, 1, 8, 0, 0, 0, time.UTC)

func TestWindowsClaudeEditTargets(t *testing.T) {
	var record recordTable
	for _, tc := range []struct{ tool, field, name string }{
		{"Write", "file_path", "new.py"},
		{"Edit", "file_path", "edited.py"},
		{"MultiEdit", "file_path", "multi.txt"},
		{"NotebookEdit", "notebook_path", "notes.ipynb"},
		{"NotebookEdit", "file_path", "wrong-field.txt"},
		{"Read", "file_path", "input.py"},
	} {
		b := map[string]any{"type": "tool_use", "name": tc.tool, "input": map[string]string{tc.field: tc.name}}
		record.parse("claudecode", []byte(jsonLine(t, map[string]any{"timestamp": morning, "message": map[string]any{"content": []any{b}}})))
	}
	want := []agentWrite{{"new.py", morning}, {"edited.py", morning}, {"multi.txt", morning}, {"notes.ipynb", morning}}
	if !slices.Equal(record.Files, want) {
		t.Fatal(record.Files)
	}
}

func jsonLine(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b) + "\n"
}
func added(t *testing.T, hour int, names ...string) string {
	return jsonLine(t, map[string]any{"timestamp": morning.Add(time.Duration(hour) * time.Hour), "payload": map[string]string{"type": "custom_tool_call", "name": "apply_patch", "input": "*** Add File: " + strings.Join(names, "\n*** Add File: ")}})
}
func meta(t *testing.T, cwd string) string {
	return jsonLine(t, map[string]any{"type": "session_meta", "payload": map[string]string{"cwd": cwd}})
}
func session(home string, n int) string {
	return filepath.Join(home, ".codex", "sessions", "2026", "01", "01", fmt.Sprintf("rollout-2026-01-01T01-01-01-00000000-0000-0000-0000-%012d.jsonl", n))
}
func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatal(args, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

// withAgents gives the scan the record layout of the real plugin, which this
// package cannot import.
func withAgents(t *testing.T) {
	t.Helper()
	if slices.ContainsFunc(agent.All(), func(p agent.Plugin) bool { return p.ID == "codex" }) {
		return
	}
	agent.Register(agent.Plugin{ID: "codex", Records: []agent.Record{{Dir: ".codex/sessions", Pattern: `rollout-.*\.jsonl(\.zst)?$`, Cwd: func(line []byte) (string, error) {
		var r struct{ Payload struct{ Cwd string } }
		err := json.Unmarshal(line, &r)
		return r.Payload.Cwd, err
	}}}})
}

// written lists the reported files with everything a user is told about them.
func written(t *testing.T, home string, roots ...string) []string {
	t.Helper()
	out := []string{}
	for _, i := range RunWithDiscovery(home, appdir.Config{Roots: roots}, nil, false).Items {
		if i.Kind == AgentFile {
			out = append(out, fmt.Sprint(filepath.Base(i.Path), " ", i.CreatedAt.Sub(morning).Hours(), " ", i.Agent, " ", i.Session, " ", i.Project.Root, " ", i.DeleteMode, " ", i.Protected))
		}
	}
	slices.Sort(out)
	return out
}
func names(lines []string) string {
	var out []string
	for _, l := range lines {
		name, _, _ := strings.Cut(l, " ")
		out = append(out, name)
	}
	return strings.Join(out, ",")
}

// The table must report what reading everything again reports.
func TestTableMatchesTheSharedReader(t *testing.T) {
	// The temporary folder may be given by its short name, as on GitHub. Only
	// the table resolves it.
	home, err := filepath.EvalSymlinks(sandbox(t))
	if err != nil {
		t.Fatal(err)
	}
	withAgents(t)
	repo, loose := filepath.Join(home, "repo"), filepath.Join(home, "loose")
	for _, dir := range []string{repo, filepath.Join(repo, "inner")} {
		mkdir(t, dir)
		runGit(t, dir, "init", "-q")
	}
	write(t, filepath.Join(repo, ".gitignore"), "ignored\n")
	for _, f := range []string{"one", "two", "中文 名.txt", "sub/three", "ignored", "tracked", "inner/nested"} {
		write(t, filepath.Join(repo, f), "x")
	}
	runGit(t, repo, "add", "tracked")
	write(t, filepath.Join(loose, "alone"), "x")
	write(t, session(home, 1), meta(t, repo)+added(t, 5, "one", "ignored", "tracked", "gone", "inner/nested")+added(t, 6, "two", "../loose/alone"))
	write(t, session(home, 2), meta(t, repo)+added(t, 3, "one", "sub/three")+added(t, 9, filepath.Join(repo, "two"), "中文 名.txt"))
	write(t, session(home, 3), meta(t, filepath.Join(repo, "sub"))+added(t, 1, "three"))
	write(t, session(home, 4), meta(t, loose)+added(t, 1, "alone"))
	first := written(t, home, repo, loose)
	second := written(t, home, repo, loose)
	mine := platformWrites
	platformWrites = nil
	defer func() { platformWrites = mine }()
	want := written(t, home, repo, loose)
	if names(want) != "one,three,two,中文" {
		t.Fatal(want)
	}
	if !slices.Equal(first, want) || !slices.Equal(second, want) {
		t.Fatalf("first %q\nsecond %q\nwant %q", first, second, want)
	}
}

// The shared reader stops at 4 MiB of a record and at a line of 1 MiB.
func TestTableReadsWholeRecords(t *testing.T) {
	home := sandbox(t)
	withAgents(t)
	repo := filepath.Join(home, "repo")
	mkdir(t, repo)
	runGit(t, repo, "init", "-q")
	for _, f := range []string{"early", "after-line", "late", "packed"} {
		write(t, filepath.Join(repo, f), "x")
	}
	long := jsonLine(t, map[string]string{"text": strings.Repeat("y", 2<<20)})
	filler := strings.Repeat(jsonLine(t, map[string]string{"text": strings.Repeat("z", 1000)}), 5000)
	write(t, session(home, 1), meta(t, repo)+added(t, 1, "early")+long+added(t, 2, "after-line")+filler+added(t, 3, "late"))
	enc, err := zstd.NewWriter(nil)
	if err != nil {
		t.Fatal(err)
	}
	write(t, session(home, 2)+".zst", string(enc.EncodeAll([]byte(meta(t, repo)+filler+added(t, 4, "packed")), nil)))
	for range 2 {
		if got := names(written(t, home, repo)); got != "after-line,early,late,packed" {
			t.Fatal(got)
		}
	}
}

// Whatever changed since the last scan shows in the next one.
func TestTableNeverAnswersForTheDisk(t *testing.T) {
	home := sandbox(t)
	withAgents(t)
	repo, later := filepath.Join(home, "repo"), filepath.Join(home, "later")
	mkdir(t, repo)
	runGit(t, repo, "init", "-q")
	for _, f := range []string{"a", "b", "c"} {
		write(t, filepath.Join(repo, f), "x")
	}
	write(t, filepath.Join(later, "d"), "x")
	write(t, session(home, 1), meta(t, repo)+added(t, 1, "a", "b", "c", "e"))
	write(t, session(home, 2), meta(t, later)+added(t, 1, "d"))
	check := func(want string) {
		t.Helper()
		if got := names(written(t, home, repo, later)); got != want {
			t.Fatalf("got %s, want %s", got, want)
		}
	}
	check("a,b,c")
	if err := os.Remove(filepath.Join(repo, "a")); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "add", "b")
	check("c")
	write(t, filepath.Join(repo, "e"), "made after the scan")
	check("c,e")
	write(t, filepath.Join(repo, ".gitignore"), "c\n")
	check("e")
	runGit(t, later, "init", "-q")
	check("d,e")
	f, err := os.OpenFile(session(home, 2), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(later, "new"), "x")
	f.WriteString(added(t, 2, "new"))
	f.Close()
	check("d,e,new")
	if err := os.Remove(session(home, 1)); err != nil {
		t.Fatal(err)
	}
	check("d,new")
	for _, damage := range []string{"", "{", "null", `{"format":1,"program":"other","records":{}}`} {
		paths, err := appdir.Resolve()
		if err != nil {
			t.Fatal(err)
		}
		write(t, tableFile(paths), damage)
		check("d,new")
	}
}

func TestTableReadsOnlyWhatIsNew(t *testing.T) {
	home := sandbox(t)
	path := session(home, 1)
	records := []Item{{Path: path, Agent: "codex"}}
	table := writeTable{Records: map[string]recordTable{}}
	stamp := morning
	step := func(body string, wantRead int, want string) {
		t.Helper()
		write(t, path, body)
		stamp = stamp.Add(time.Second)
		if err := os.Chtimes(path, stamp, stamp); err != nil {
			t.Fatal(err)
		}
		read, waiting := table.update(t.Context(), records)
		var got []string
		for _, w := range table.Records[path].Files {
			got = append(got, w.Name)
		}
		if int(read) != wantRead || waiting != 0 || strings.Join(got, ",") != want {
			t.Fatalf("read %d, want %d; got %v, want %s", read, wantRead, got, want)
		}
		if again, _ := table.update(t.Context(), records); again != 0 {
			t.Fatal("read an unchanged record again", again)
		}
	}
	a, b, c := added(t, 1, "a"), added(t, 2, "b"), added(t, 3, "c")
	step(a, len(a), "a")
	step(a+b, len(b), "a,b")
	// A line still being written is read again once it is whole.
	step(a+b+c[:20], 20, "a,b")
	step(a+b+c, len(c), "a,b,c")
	// Shorter, or the same length with other text: start over.
	step(a+c, len(a+c), "a,c")
	step(b+c, len(b+c), "b,c")

	limit := readLimit
	defer func() { readLimit = limit }()
	readLimit = 0
	write(t, path, b+c+a)
	if read, waiting := table.update(t.Context(), records); read != 0 || waiting != 1 || len(table.Records[path].Files) != 2 {
		t.Fatal(read, waiting, table.Records[path])
	}
	readLimit = limit
	if read, waiting := table.update(t.Context(), records); int(read) != len(a) || waiting != 0 || len(table.Records[path].Files) != 3 {
		t.Fatal(read, waiting, table.Records[path])
	}
}

// Many names take several calls, and one bad name must not hide the others.
// A scan that was called off leaves nothing behind, and reads no sessions.
func TestCancelledScanReadsNothing(t *testing.T) {
	home := sandbox(t)
	withAgents(t)
	project := filepath.Join(home, "project")
	mkdir(t, project)
	write(t, session(home, 1), meta(t, project))
	paths, err := appdir.Resolve()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if r := RunContext(ctx, home, appdir.Config{}, nil, nil); len(r.Items) != 0 || len(r.Found) != 0 {
		t.Fatal(r)
	}
	if _, err := os.Stat(tableFile(paths)); !os.IsNotExist(err) {
		t.Fatal("sessions were read", err)
	}
	if r := RunContext(t.Context(), home, appdir.Config{}, nil, nil); len(r.Found) != 1 {
		t.Fatal(r.Found)
	}
	if _, err := os.Stat(tableFile(paths)); err != nil {
		t.Fatal(err)
	}
}

func TestUntrackedInBatches(t *testing.T) {
	repo := filepath.Join(sandbox(t), "repo")
	mkdir(t, repo)
	runGit(t, repo, "init", "-q")
	runGit(t, repo, "update-index", "--add", "--cacheinfo", "160000,"+strings.Repeat("1", 40)+",module")
	files := []string{"module/inside", "tracked"}
	for n := range 500 {
		files = append(files, fmt.Sprintf("%s-%03d", strings.Repeat("n", 70), n))
	}
	for _, f := range files {
		write(t, filepath.Join(repo, f), "x")
	}
	runGit(t, repo, "add", "tracked")
	got := untracked(t.Context(), repo, files)
	if len(got) != 500 || got["tracked"] || got["module/inside"] {
		t.Fatal(len(got), got["tracked"], got["module/inside"])
	}
}

func TestNoRepo(t *testing.T) {
	root := sandbox(t)
	repo, plain := filepath.Join(root, "repo"), filepath.Join(root, "plain", "deep")
	mkdir(t, filepath.Join(repo, "src"))
	mkdir(t, plain)
	runGit(t, repo, "init", "-q")
	write(t, filepath.Join(root, "broken", ".git"), "nonsense")
	junction := filepath.Join(root, "junction")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", junction, filepath.Join(repo, "src")).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	for dir, want := range map[string]bool{plain: true, repo: false, filepath.Join(repo, "src"): false, junction: false, filepath.Join(root, "broken"): false, filepath.Join(root, "missing"): false} {
		if got := noRepo(dir); got != want {
			t.Errorf("%s: %v, want %v", dir, got, want)
		}
	}
}
