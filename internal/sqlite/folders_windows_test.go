package sqlite

import (
	"bufio"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/testenv"
)

const query = "SELECT folder, used FROM sessions"

// files tells what lies next to a database, and when it was written.
func files(t *testing.T, path string) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(filepath.Join(filepath.Dir(path), e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		out[e.Name()] = fmt.Sprintf("%x %s", sha256.Sum256(b), info.ModTime())
	}
	return out
}

func TestFolders(t *testing.T) {
	// The name has what means something in a URI.
	path := filepath.Join(testenv.Home(t), "项目 100% #1", "state.db")
	db := testenv.OpenSQLite(t, path)
	db.Exec("CREATE TABLE sessions(folder, used)",
		`INSERT INTO sessions VALUES('C:\a', 1766400000), ('C:\a', 1766300000), ('C:\毫秒', 1766400000123), ('C:\real', 1766400000.5),
		('C:\never', NULL), ('C:\text', 'soon'), ('C:\inf', 9e999), ('', 1), (NULL, 1)`,
		"INSERT INTO sessions VALUES('"+strings.Repeat("x", 4097)+"', 1)")
	db.Close()
	before := files(t, path)
	got, err := Folders(t.Context(), path, query)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]time.Time{
		`C:\a`: time.Unix(1766400000, 0), `C:\毫秒`: time.UnixMilli(1766400000123), `C:\real`: time.UnixMilli(1766400000500),
		`C:\never`: {}, `C:\text`: {}, `C:\inf`: {},
	}
	if !maps.EqualFunc(got, want, time.Time.Equal) {
		t.Error(got)
	}
	if after := files(t, path); !maps.Equal(before, after) {
		t.Error("changed", before, after)
	}
}

// TestAgent is no test. It stands for an agent that has its database open, as
// SQLite shares more within one process than between two.
func TestAgent(t *testing.T) {
	path := os.Getenv("AJK_TEST_DATABASE")
	if path == "" {
		t.Skip("only for TestFoldersOfRunningAgent")
	}
	db := testenv.OpenSQLite(t, path)
	db.Exec("PRAGMA journal_mode=WAL", "PRAGMA wal_autocheckpoint=0", "CREATE TABLE sessions(folder, used)",
		`INSERT INTO sessions VALUES('C:\old', 1)`, "PRAGMA wal_checkpoint(TRUNCATE)",
		`INSERT INTO sessions VALUES('C:\new', 2)`)
	fmt.Println("ready")
	in := bufio.NewReader(os.Stdin)
	for n := 3; ; n++ {
		if _, err := in.ReadString('\n'); err != nil {
			return
		}
		db.Exec(fmt.Sprintf(`INSERT INTO sessions VALUES('C:\%d', %d)`, n, n))
		fmt.Println("ready")
	}
}

// Agents keep what is new in a file of its own until they stop. A project in
// use right now must not look idle.
func TestFoldersOfRunningAgent(t *testing.T) {
	path := filepath.Join(testenv.Home(t), "state.db")
	agent := exec.Command(os.Args[0], "-test.run=^TestAgent$")
	agent.Env = append(os.Environ(), "AJK_TEST_DATABASE="+path)
	in, err := agent.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := agent.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := agent.Start(); err != nil {
		t.Fatal(err)
	}
	lines := bufio.NewReader(out)
	stopped := false
	stop := func() {
		if !stopped {
			stopped = true
			in.Close()
			_, _ = io.Copy(io.Discard, lines)
			if err := agent.Wait(); err != nil {
				t.Error(err)
			}
		}
	}
	defer stop()
	ready := func() {
		t.Helper()
		if line, err := lines.ReadString('\n'); line != "ready\n" {
			t.Fatal(line, err)
		}
	}
	ready()
	before := files(t, path)
	got, err := Folders(t.Context(), path, query)
	if err != nil || len(got) != 2 {
		t.Error(got, err)
	}
	if after := files(t, path); len(before) != 3 || !maps.Equal(before, after) {
		t.Error("changed", before, after)
	}
	// It goes on as if nobody had looked.
	if _, err := io.WriteString(in, "\n"); err != nil {
		t.Fatal(err)
	}
	ready()

	// One that crashed leaves all of them behind.
	crashed := filepath.Join(t.TempDir(), "state.db")
	for _, end := range []string{"", "-wal", "-shm"} {
		b, err := os.ReadFile(path + end)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(crashed+end, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	before = files(t, crashed)
	got, err = Folders(t.Context(), crashed, query)
	if err != nil || len(got) != 3 {
		t.Error(got, err)
	}
	if after := files(t, crashed); !maps.Equal(before, after) {
		t.Error("changed", before, after)
	}
	stop()

	// It stopped, and took these files along.
	before = files(t, path)
	if len(before) != 1 {
		t.Fatal(before)
	}
	got, err = Folders(t.Context(), path, query)
	if err != nil || len(got) != 3 {
		t.Error(got, err)
	}
	if after := files(t, path); !maps.Equal(before, after) {
		t.Error("changed", before, after)
	}
}

func TestFoldersUnavailable(t *testing.T) {
	home := testenv.Home(t)
	if got, err := Folders(t.Context(), filepath.Join(home, "none.db"), query); !os.IsNotExist(err) || got != nil {
		t.Error("missing", got, err)
	}
	if _, err := Folders(t.Context(), home, query); err == nil || errors.Is(err, ErrFormat) {
		t.Error("folder", err)
	}
	broken := filepath.Join(home, "broken.db")
	if err := os.WriteFile(broken, []byte(strings.Repeat("not a database ", 100)), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Folders(t.Context(), broken, query); err == nil || errors.Is(err, ErrFormat) {
		t.Error("broken", err)
	}
	path := filepath.Join(home, "state.db")
	db := testenv.OpenSQLite(t, path)
	db.Exec("CREATE TABLE sessions(folder)")
	for _, q := range []string{query, "SELECT folder, used FROM others"} {
		if _, err := Folders(t.Context(), path, q); !errors.Is(err, ErrFormat) {
			t.Error("format", err)
		}
	}
}

func TestFoldersLimit(t *testing.T) {
	path := filepath.Join(testenv.Home(t), "state.db")
	db := testenv.OpenSQLite(t, path)
	db.Exec("CREATE TABLE sessions(folder, used)",
		fmt.Sprintf(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i<%d) INSERT INTO sessions SELECT 'C:\'||i, i FROM n`, limit+10))
	got, err := Folders(t.Context(), path, query)
	if err == nil || len(got) != limit {
		t.Error(len(got), err)
	}
	// The latest are the ones to keep.
	if _, ok := got[fmt.Sprintf(`C:\%d`, limit+10)]; !ok {
		t.Error("latest is missing")
	}
	if _, ok := got[`C:\1`]; ok {
		t.Error("oldest is there")
	}
}

func TestFoldersStop(t *testing.T) {
	path := filepath.Join(testenv.Home(t), "state.db")
	testenv.OpenSQLite(t, path).Exec("CREATE TABLE sessions(folder, used)")
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := Folders(ctx, path, `WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n) SELECT 'C:\'||(i%5) AS folder, i AS used FROM n`)
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 5*time.Second {
		t.Error(err, time.Since(start))
	}
}
