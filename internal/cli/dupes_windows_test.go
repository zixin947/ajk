package cli

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zixin947/ajk/internal/history"
	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"github.com/zixin947/ajk/internal/trash"
)

// What is gone for good is neither a success nor still there.
func TestBecame(t *testing.T) {
	for _, c := range []struct {
		res  safety.Result
		want string
	}{
		{safety.Result{Mode: scan.Trash, Bytes: 3 << 20}, "成功 " + formatSize(3<<20)},
		{safety.Result{Mode: scan.Trash, Error: "检查后有改动"}, "没有清理 检查后有改动"},
		{safety.Result{Mode: scan.Permanent, Bytes: 3 << 20, Error: trash.ErrDestroyed.Error()}, trash.ErrDestroyed.Error()},
		{safety.Result{Mode: "unknown", Bytes: 3 << 20, Error: trash.ErrUnsure.Error()}, trash.ErrUnsure.Error()},
	} {
		if got := became(c.res); got != c.want {
			t.Errorf("%q, want %q", got, c.want)
		}
	}
}

// Neither what was deleted for good nor what nobody can find is passed over.
func TestSummed(t *testing.T) {
	for _, c := range []struct {
		destroyed, unsure int64
		words             []string
	}{
		{0, 0, nil},
		{3 << 20, 0, []string{"直接删除"}},
		{0, 5 << 20, []string{"无法确认去向，请检查原路径"}},
		{3 << 20, 5 << 20, []string{"直接删除", "无法确认去向，请检查原路径"}},
	} {
		var out bytes.Buffer
		summed(&out, history.Summary{Success: 1, Failed: 2, Bytes: 7 << 20}, c.destroyed, c.unsure)
		lines := strings.Split(strings.TrimSpace(out.String()), "\n")
		if len(lines) != 1+len(c.words) || !strings.Contains(lines[0], formatSize(7<<20)) {
			t.Fatalf("%+v: %q", c, lines)
		}
		for i, w := range c.words {
			if !strings.Contains(lines[i+1], w) {
				t.Errorf("%+v: %q", c, lines)
			}
		}
	}
}

func TestDupes(t *testing.T) {
	testenv.Home(t)
	root := filepath.Join(t.TempDir(), "p")
	content := make([]byte, 11<<20)
	rand.Read(content)
	for _, name := range []string{"original/a.mp4", "a.mp4"} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, content, 0600); err != nil {
			t.Fatal(err)
		}
	}
	call := func(want int, in string, terminal bool, args ...string) string {
		t.Helper()
		var out, errs bytes.Buffer
		if got := runDupes(args, strings.NewReader(in), terminal, &out, &errs); got != want {
			t.Fatalf("%q: %d, want %d\n%s%s", args, got, want, &out, &errs)
		}
		return out.String()
	}
	call(2, "", false)
	call(2, "", false, "--root", root, "--yes")
	call(2, "", false, "--root", root, "--id", "x:other", "--yes")
	call(1, "", false, "--root", filepath.Join(root, "missing"))

	var report struct {
		Schema int
		Units  []struct {
			ID, Path, Keep string
			Choice, Alt    bool
		}
	}
	if err := json.Unmarshal([]byte(call(0, "", false, "--root", root, "--json")), &report); err != nil || report.Schema != 1 || len(report.Units) != 1 {
		t.Fatal(report, err)
	}
	// They came at the same moment, so nobody can tell which one is the copy.
	u := report.Units[0]
	if !u.Choice || !u.Alt || u.ID == "" {
		t.Fatal(u)
	}
	if text := call(0, "", false, "--root", root); !strings.Contains(text, u.ID+":keep") || !strings.Contains(text, u.Path) {
		t.Fatal(text)
	}
	// Nothing goes without an ID from this folder and a clear yes.
	call(1, "", false, "--root", root, "--id", "0000", "--yes")
	call(2, "", false, "--root", root, "--id", u.ID)
	for _, answer := range []string{"", "\n", "y\n"} {
		if text := call(0, answer, true, "--root", root, "--id", u.ID); !strings.Contains(text, "已取消") {
			t.Fatal(text)
		}
	}
	for _, path := range []string{u.Path, u.Keep} {
		if b, err := os.ReadFile(path); err != nil || !bytes.Equal(b, content) {
			t.Fatal("changed", path, err)
		}
	}
	var out bytes.Buffer
	if run("dev", []string{"help"}, &out, &out) != 0 || !strings.Contains(out.String(), "dupes") {
		t.Fatal(out.String())
	}
	if run("dev", []string{"dupes"}, &out, &out) != 2 {
		t.Fatal(out.String())
	}
}
