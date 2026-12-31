package gui

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/history"
	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/safety/check"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"github.com/zixin947/ajk/internal/trash"
)

func TestWorktreeDisplayMatchesPlan(t *testing.T) {
	h, e := filepath.EvalSymlinks(testenv.Home(t))
	mustV(t, e)
	paths, e := appdir.Resolve()
	mustV(t, e)
	base := filepath.Join(h, "workspace")
	repo := filepath.Join(base, "repo")
	mustV(t, os.MkdirAll(repo, 0700))
	repoGit(t, repo, "init", "-b", "main")
	repoGit(t, repo, "commit", "--allow-empty", "-m", "base")
	outside := filepath.Join(h, "elsewhere", "nested", "deep", "external")
	explicit := filepath.Join(h, "selected")
	for _, wt := range []string{outside, explicit, filepath.Join(base, "local")} {
		repoGit(t, repo, "worktree", "add", "-b", filepath.Base(wt), wt)
	}
	c := appdir.Config{Roots: []string{base, explicit}}
	a := &api{}
	a.mu.Lock()
	a.beginScan(paths, c, h, false)
	job := a.scanning
	a.mu.Unlock()
	<-job.done
	r := *a.result
	var ids []string
	outsideID := ""
	for _, i := range r.Items {
		if i.Kind != scan.Worktree {
			continue
		}
		if i.Path == outside {
			outsideID = i.ID
			if i.Protected != "不在 AJK 扫描的文件夹里" {
				t.Errorf("external protected=%q", i.Protected)
			}
		}
		if i.Protected == "" {
			ids = append(ids, i.ID)
		}
	}
	if outsideID == "" || len(ids) != 2 {
		t.Errorf("external found=%v, selectable=%d", outsideID != "", len(ids))
	}
	blocked, code := review(t.Context(), paths, c, h, r, request{IDs: []string{outsideID}}, true, time.Now(), func(int, int) {})
	if code != "" || len(blocked.plan.Protected) != 1 || blocked.plan.Protected[0].Protected != "不在 AJK 扫描的文件夹里" {
		t.Fatal("external plan", code)
	}
	checked, code := review(t.Context(), paths, c, h, r, request{IDs: ids}, true, time.Now(), func(int, int) {})
	if code != "" || len(checked.plan.Items) != len(ids) {
		t.Fatal("selectable worktree rejected", code)
	}
}

func TestHistoryPartialUndoAPI(t *testing.T) {
	h, e := filepath.EvalSymlinks(testenv.Home(t))
	mustV(t, e)
	p, e := appdir.Resolve()
	mustV(t, e)
	j, e := history.Start(p.HistoryFile(), "sample")
	mustV(t, e)
	for _, name := range []string{"one", "two"} {
		path := filepath.Join(h, name)
		mustV(t, os.Mkdir(path, 0700))
		fp, e := check.Capture(path)
		mustV(t, e)
		dest, e := trash.Move(path)
		mustV(t, e)
		mustV(t, j.Write(history.Event{Type: "item", ID: name, Path: path, Fingerprint: &fp, Result: &safety.Result{Mode: scan.Trash, TrashPath: dest, Bytes: 10}}))
	}
	mustV(t, j.Write(history.Event{Type: "run-end"}))
	mustV(t, j.Close())
	conflict := filepath.Join(h, "two")
	mustV(t, os.Mkdir(conflict, 0700))
	for step := 1; step <= 2; step++ {
		_, a := newHandler(Options{})
		code, _ := post(t, a, "/api/undo", object{"runId": "sample"})
		if step == 1 && code != 409 || step == 2 && code != 200 {
			t.Fatal(code)
		}
		_, a = newHandler(Options{})
		_, b := post(t, a, "/api/history/detail", object{"runId": "sample"})
		rows := b["items"].([]any)
		if len(rows) != 2 || rows[0].(object)["undone"] != true || (rows[1].(object)["undone"] == true) != (step == 2) {
			t.Error("undo status", step)
		}
		_, state := post(t, a, "/api/state", nil)
		summary := state["history"].([]any)[0].(object)
		if summary["undoneTrashBytes"] != float64(step*10) || summary["trashBytes"] != float64(20) || summary["undoable"] != (step == 1) {
			t.Error("undo totals", summary)
		}
		if step == 1 {
			mustV(t, os.Remove(conflict))
		}
	}
}
