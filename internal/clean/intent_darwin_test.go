package clean

import (
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/zixin947/ajk/internal/history"
	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"github.com/zixin947/ajk/internal/trash"
)

func TestJournalBoundary(t *testing.T) {
	if mode := os.Getenv("AJK_TEST_BOUNDARY"); mode != "" {
		p, paths, policy := fixture(t)
		p.Items[0].DeleteMode = scan.Trash
		println(paths.HistoryFile())
		println(p.Items[0].Path)
		limit := func(n uint64) {
			signal.Ignore(syscall.SIGXFSZ)
			var l syscall.Rlimit
			checked(t, syscall.Getrlimit(syscall.RLIMIT_FSIZE, &l))
			l.Cur = n
			checked(t, syscall.Setrlimit(syscall.RLIMIT_FSIZE, &l))
		}
		if mode == "intent" {
			limit(210)
		}
		err := p.ExecuteLocked(t.Context(), paths, policy, func(c Choice) {
			if c.Result.Error != "" {
				t.Fatal(c.Result)
			}
			if mode == "interrupt" {
				os.Exit(23)
			}
			if mode == "result" {
				limit(0)
			}
		})
		if err == nil {
			t.Fatal("未报告写入失败")
		}
		os.Exit(23)
	}
	for _, mode := range []string{"intent", "result", "interrupt"} {
		t.Run(mode, func(t *testing.T) {
			dir := testenv.Home(t)

			cmd := exec.Command(os.Args[0], "-test.run=^TestJournalBoundary$")
			cmd.Env = append(os.Environ(), "TMPDIR="+dir, "AJK_TEST_BOUNDARY="+mode)
			b, e := cmd.CombinedOutput()
			if e == nil || cmd.ProcessState.ExitCode() != 23 {
				t.Fatalf("%v %s", e, b)
			}
			data := b
			file, path, _ := strings.Cut(strings.TrimSpace(string(data)), "\n")
			events, e := history.Detail(file, "run")
			checked(t, e)
			_, e = os.Stat(path)
			if mode == "intent" {
				if e != nil {
					t.Fatal("意图未落盘却已移动", e)
				}
				return
			}
			if !os.IsNotExist(e) || len(events) != 1 || events[0].Result.Error == "" || events[0].Fingerprint == nil {
				t.Fatal("未找到未完成操作", events, e)
			}
			dest := events[0].Result.TrashPath
			_, e = os.Stat(filepath.Join(dest, ".package-lock.json"))
			checked(t, e)
			if _, e = history.Undo(file, "run"); e == nil {
				t.Fatal("仅凭意图执行了撤销")
			}
			_, e = os.Stat(dest)
			checked(t, e)
		})
	}
}

func TestLegacyUndo(t *testing.T) {
	for _, mode := range []string{"original", "replaced", "noFingerprint", "occupied"} {
		t.Run(mode, func(t *testing.T) {
			p, paths, _ := fixture(t)
			i := p.Items[0]
			dest, e := trash.Move(i.Path)
			checked(t, e)
			j, e := history.Start(paths.HistoryFile(), "old")
			checked(t, e)
			event := history.Event{Type: "item", ID: i.ID, Path: i.Path, Fingerprint: &i.Fingerprint, Result: &safety.Result{Mode: scan.Trash, TrashPath: dest}}
			switch mode {
			case "noFingerprint":
				event.Fingerprint = nil
			case "replaced":
				checked(t, os.Rename(dest, dest+".old"))
				checked(t, os.Mkdir(dest, 0700))
			case "occupied":
				checked(t, os.Mkdir(i.Path, 0700))
			}
			checked(t, j.Write(event))
			checked(t, j.Write(history.Event{Type: "run-end"}))
			checked(t, j.Close())
			runs, e := history.Read(paths.HistoryFile())
			checked(t, e)
			if len(runs) != 1 || !runs[0].Complete || runs[0].Success != 1 {
				t.Fatal(runs)
			}
			_, e = history.Undo(paths.HistoryFile(), "old")
			if mode == "original" {
				checked(t, e)
				_, e = os.Stat(filepath.Join(i.Path, ".package-lock.json"))
				checked(t, e)
				return
			}
			if e == nil {
				t.Fatal("还原了身份未核实的文件或覆盖原路径")
			}
			_, e = os.Stat(dest)
			checked(t, e)
		})
	}
}
