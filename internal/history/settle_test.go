package history

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/safety/check"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
)

func mustHistory(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func historyJSON(t *testing.T, v any) map[string]any {
	b, e := json.Marshal(v)
	mustHistory(t, e)
	var out map[string]any
	mustHistory(t, json.Unmarshal(b, &out))
	return out
}
func TestResolveIntent(t *testing.T) {
	for _, tc := range []struct{ mode, want string }{
		{"stage", ""}, {"original", "untouched"}, {"gone", "gone"}, {"modified", "untouched"}, {"replacement", "replaced"}, {"missingParent", ""}, {"unreadable", ""}, {"trash", ""}, {"recycle", ""}, {"recycleOriginal", "untouched"}, {"worktree", ""}, {"owner", "cache"}, {"branch", "untouched"}, {"absent", "gone"}, {"unknown", ""},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			h, e := filepath.EvalSymlinks(testenv.Home(t))
			mustHistory(t, e)
			src := filepath.Join(h, "target")
			dst := filepath.Join(h, "stage")
			mustHistory(t, os.Mkdir(src, 0700))
			fp, e := check.Capture(src)
			mustHistory(t, e)
			r := &safety.Result{Mode: scan.Permanent, StagingPath: dst, Error: "待核对"}
			event := Event{Type: "item", ID: "x", Path: src, Pending: true, Result: r, Fingerprint: &fp}
			switch tc.mode {
			case "stage", "trash":
				mustHistory(t, os.Rename(src, dst))
				if tc.mode == "trash" {
					r.Mode = scan.Trash
					r.TrashPath = dst
					r.StagingPath = ""
				}
			case "gone":
				mustHistory(t, os.Remove(src))
			case "modified":
				mustHistory(t, os.WriteFile(filepath.Join(src, "package"), nil, 0600))
				later := fp.Modified.Add(time.Hour)
				mustHistory(t, os.Chtimes(src, later, later))
			case "missingParent":
				event.Path = filepath.Join(h, "offline", "target")
				mustHistory(t, os.Mkdir(filepath.Dir(event.Path), 0700))
				mustHistory(t, os.Rename(src, event.Path))
			case "replacement":
				mustHistory(t, os.Rename(src, src+".old"))
				mustHistory(t, os.Mkdir(src, 0700))
			case "unreadable":
				mustHistory(t, os.Mkdir(dst, 0700))
				mustHistory(t, os.Chmod(dst, 0))
				defer os.Chmod(dst, 0700)
				r.StagingPath = filepath.Join(dst, "item")
				if _, e = os.Lstat(r.StagingPath); !os.IsPermission(e) {
					t.Skip("目录权限未生效")
				}
			case "recycle", "recycleOriginal":
				r.Mode = scan.Trash
				r.StagingPath = ""
				r.TrashPath = "recycle-bin"
				if tc.mode == "recycle" {
					mustHistory(t, os.Remove(src))
				}
			case "worktree":
				r.Mode = scan.GitWorktreeRemove
			case "owner":
				r.Mode = scan.OwnerCommand
				r.StagingPath = ""
			case "branch", "absent", "unknown":
				r.Mode = scan.BranchDelete
				r.StagingPath = ""
				event.Repo = src
				event.Branch = "topic"
				if tc.mode != "unknown" {
					git := func(args ...string) {
						t.Helper()
						cmd := exec.Command("git", append([]string{"-C", src}, args...)...)
						if out, e := cmd.CombinedOutput(); e != nil {
							t.Fatal(e, string(out))
						}
					}
					git("init", "-b", "topic")
					if tc.mode == "branch" {
						git("-c", "user.name=Tester", "-c", "user.email=test@example.org", "commit", "--allow-empty", "-m", "test")
					}
				}
			}
			file := filepath.Join(h, "history.jsonl")
			j, e := Start(file, "run")
			mustHistory(t, e)
			mustHistory(t, j.Write(event))
			if tc.mode == "missingParent" {
				mustHistory(t, os.Rename(filepath.Dir(event.Path), filepath.Join(h, "unmounted")))
			}
			mustHistory(t, j.Close())
			before, e := os.ReadFile(file)
			mustHistory(t, e)
			// These assertions cover settlement, not how quickly the host
			// starts Git. Keep the one-second response budget on a test clock.
			var runs []Summary
			var events []Event
			synctest.Test(t, func(t *testing.T) {
				runs, e = Read(file)
				mustHistory(t, e)
				events, e = Detail(file, "run")
				mustHistory(t, e)
				if tc.mode == "branch" || tc.mode == "absent" {
					ctx, cancel := settlementContext()
					defer cancel()
					<-ctx.Done()
					if got := event.settlement(ctx); got != "" {
						t.Fatalf("expired lookup settled as %q", got)
					}
				}
			})
			if len(runs) != 1 || len(events) != 1 {
				t.Fatal(runs, events)
			}
			entry := historyJSON(t, events[0])
			settled, _ := entry["settled"].(string)
			wantPending := 0
			if tc.want == "" {
				wantPending = 1
			}
			if runs[0].Pending != wantPending || events[0].Pending != (wantPending == 1) || settled != tc.want {
				t.Fatalf("pending=%d, detail=%v, settled=%q want %q", runs[0].Pending, events[0].Pending, settled, tc.want)
			}
			after, e := os.ReadFile(file)
			mustHistory(t, e)
			if !bytes.Equal(before, after) || bytes.Contains(after, []byte("settled")) {
				t.Fatal("历史被改写")
			}
		})
	}
}
func TestSkippedSummary(t *testing.T) {
	f := filepath.Join(testenv.Home(t), "history.jsonl")
	j, e := Start(f, "run")
	mustHistory(t, e)
	mustHistory(t, j.Write(Event{Type: "item", ID: "x", Path: "x", Result: &safety.Result{Skipped: true, Error: "跳过"}}))
	mustHistory(t, j.Write(Event{Type: "run-end"}))
	mustHistory(t, j.Close())
	runs, e := Read(f)
	mustHistory(t, e)
	if historyJSON(t, runs[0])["skipped"] != float64(1) || runs[0].Success != 0 || runs[0].Failed != 0 || historyJSON(t, Summary{})["skipped"] != nil {
		t.Fatal(runs)
	}
}

func TestPendingRefresh(t *testing.T) {
	home, e := filepath.EvalSymlinks(testenv.Home(t))
	mustHistory(t, e)
	src := filepath.Join(home, "dep")
	dst := filepath.Join(home, "moved")
	file := filepath.Join(home, "history.jsonl")
	mustHistory(t, os.Mkdir(src, 0700))
	fp, e := check.Capture(src)
	mustHistory(t, e)
	mustHistory(t, os.Rename(src, dst))
	j, e := Start(file, "run")
	mustHistory(t, e)
	mustHistory(t, j.Write(Event{Type: "item", ID: "a", Path: src, Pending: true, Fingerprint: &fp, Result: &safety.Result{Mode: scan.Trash, TrashPath: dst, Error: "未完成"}}))
	mustHistory(t, j.Close())
	verify := func(want string) {
		t.Helper()
		list, e := Detail(file, "run")
		mustHistory(t, e)
		got, _ := historyJSON(t, list[0])["settled"].(string)
		if got != want || list[0].Pending != (want == "") {
			t.Fatal(got, want)
		}
	}
	verify("")
	mustHistory(t, os.Rename(dst, src))
	verify("untouched")
	mustHistory(t, os.Rename(src, dst))
	verify("")
	mustHistory(t, os.Remove(dst))
	verify("gone")
	if e = os.Symlink("missing", src); e == nil {
		verify("replaced")
	}
}

func TestParentIdentity(t *testing.T) {
	for _, mode := range []string{"swapped", "legacy"} {
		t.Run(mode, func(t *testing.T) {
			h, e := filepath.EvalSymlinks(testenv.Home(t))
			mustHistory(t, e)
			parent := filepath.Join(h, "project")
			path := filepath.Join(parent, "node_modules")
			stage := filepath.Join(parent, ".stage")
			mustHistory(t, os.MkdirAll(path, 0700))
			fp, e := check.Capture(path)
			mustHistory(t, e)
			mustHistory(t, os.Rename(path, stage))
			file := filepath.Join(h, "history.jsonl")
			j, e := Start(file, "run")
			mustHistory(t, e)
			event := Event{Type: "item", ID: "x", Pending: true, Path: path, Fingerprint: &fp, Result: &safety.Result{Mode: scan.Permanent, StagingPath: stage, Error: "待核对"}}
			if mode == "swapped" {
				mustHistory(t, j.Write(event))
				mustHistory(t, os.Rename(parent, filepath.Join(h, "previous")))
				mustHistory(t, os.Mkdir(parent, 0700))
			} else {
				event.RunID = "run"
				event.Time = time.Now()
				mustHistory(t, json.NewEncoder(j.f).Encode(event))
				mustHistory(t, os.Remove(stage))
			}
			mustHistory(t, j.Close())
			runs, e := Read(file)
			mustHistory(t, e)
			events, e := Detail(file, "run")
			mustHistory(t, e)
			if runs[0].Pending != 1 || !events[0].Pending || historyJSON(t, events[0])["settled"] != nil {
				t.Fatal("错误取消待核对", runs, events)
			}
		})
	}
}

func TestBranchReceiptRetry(t *testing.T) {
	h, err := filepath.EvalSymlinks(testenv.Home(t))
	mustHistory(t, err)
	git := func(args ...string) string {
		t.Helper()
		b, e := exec.Command("git", append([]string{"-C", h, "-c", "user.name=Tester", "-c", "user.email=test@example.invalid"}, args...)...).CombinedOutput()
		if e != nil {
			t.Fatal(e, string(b))
		}
		return string(bytes.TrimSpace(b))
	}
	git("init", "-b", "main")
	git("commit", "--allow-empty", "-m", "first")
	head := git("rev-parse", "HEAD")
	git("commit", "--allow-empty", "-m", "second")
	other := git("rev-parse", "HEAD")
	path := filepath.Join(h, "journal")
	j, e := Start(path, "run")
	mustHistory(t, e)
	mustHistory(t, j.Write(Event{Type: "item", ID: "ref", Path: h, Repo: h, Branch: "topic", Head: head, Result: &safety.Result{Mode: scan.BranchDelete}}))
	mustHistory(t, j.Write(Event{Type: "run-end"}))
	mustHistory(t, j.Close())
	git("symbolic-ref", "refs/heads/topic", "refs/heads/missing")
	if _, err := Undo(path, "run"); err == nil || git("symbolic-ref", "--no-recurse", "refs/heads/topic") != "refs/heads/missing" {
		t.Fatal("dangling symbolic ref overwritten")
	}
	git("symbolic-ref", "--delete", "refs/heads/topic")
	injected := errors.New("receipt write failed")
	lines, e := undoWithRecorder(path, "run", func(receipts, string, Event) error { return injected })
	if !errors.Is(e, injected) {
		t.Fatalf("did not reach receipt write: %v, %v", lines, e)
	}
	if git("rev-parse", "topic") != head {
		t.Fatal("expected restored branch without receipt")
	}
	git("update-ref", "refs/heads/topic", other)
	if _, e = Undo(path, "run"); e == nil || git("rev-parse", "topic") != other {
		t.Fatal("changed branch accepted")
	}
	git("update-ref", "refs/heads/topic", head)
	before, err := Detail(path, "run")
	mustHistory(t, err)
	marker := pendingUnlock(path, before[0])
	object := filepath.Join(h, ".git", "objects", head[:2], head[2:])
	saved := filepath.Join(h, "saved-object")
	git("replace", head, other)
	mustHistory(t, os.Rename(object, saved))
	if _, err = Undo(path, "run"); err == nil {
		t.Fatal("missing object accepted")
	}
	pending, err := Detail(path, "run")
	mustHistory(t, err)
	if pending[0].Undone {
		t.Fatal("broken ref marked restored")
	}
	if _, err = os.Stat(marker); err != nil {
		t.Fatal("lost retry marker", err)
	}
	mustHistory(t, os.Rename(saved, object))
	git("replace", "-d", head)
	_, e = Undo(path, "run")
	mustHistory(t, e)
	items, e := Detail(path, "run")
	mustHistory(t, e)
	if len(items) != 1 || !items[0].Undone {
		t.Fatal("receipt missing")
	}
}
