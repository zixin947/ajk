package history

import (
	"github.com/zixin947/ajk/internal/testenv"
	"os"
	"path/filepath"
	"testing"
)

func TestTruncatedHistory(t *testing.T) {
	path := filepath.Join(testenv.Home(t), "history.jsonl")
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	j, err := Start(path, "one")
	check(err)
	check(j.Close())
	appendLine := func(s string) {
		f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0600)
		check(err)
		_, err = f.WriteString(s)
		check(err)
		check(f.Close())
	}
	appendLine(`{"type":"run-en`)
	runs, err := Read(path)
	check(err)
	if len(runs) != 1 || runs[0].Complete {
		t.Fatal(runs)
	}
	j, err = Start(path, "two")
	check(err)
	check(j.Write(Event{Type: "run-end"}))
	check(j.Close())
	runs, err = Read(path)
	check(err)
	if len(runs) != 2 || !runs[0].Complete || runs[1].Complete {
		t.Fatal(runs)
	}
	appendLine("broken\n")
	j, err = Start(path, "three")
	check(err)
	check(j.Close())
	if _, err := Read(path); err == nil {
		t.Fatal("accepted corrupt middle line")
	}
}
