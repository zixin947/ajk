package gui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/dupes"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
)

// desk is the app with a scan that is done.
type desk struct {
	t   *testing.T
	ask func(method, path, body string) (code int, v map[string]any)
	a   *api
}

func newDesk(t *testing.T) *desk {
	t.Helper()
	testenv.Left(t, testenv.Home(t))
	h, a := newHandler(Options{Version: "test"})
	d := &desk{t: t, a: a, ask: func(method, path, body string) (int, map[string]any) {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Host = "localhost"
		r.Header.Set("Origin", "http://localhost")
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-AJK-Token", a.token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		var v map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
			t.Error(path, err)
		}
		return w.Code, v
	}}
	d.ask("POST", "/api/scan", "{}")
	d.until("a scan", func() bool {
		_, v := d.ask("GET", "/api/progress", "")
		s, _ := v["scan"].(map[string]any)
		return s["status"] == "done"
	})
	return d
}

func (d *desk) until(what string, so func() bool) {
	d.t.Helper()
	for range 400 {
		if so() {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	d.t.Fatal("never came to ", what)
}

func (d *desk) left() map[string]any {
	_, v := d.ask("GET", "/api/left", "")
	return v
}

// reader reads until it is told to stop, and takes a while to put things away.
type reader struct {
	begun, open atomic.Int32
	free        chan struct{}
}

func (r *reader) read(ctx context.Context) error {
	r.begun.Add(1)
	r.open.Add(1)
	defer r.open.Add(-1)
	select {
	case <-ctx.Done():
		time.Sleep(100 * time.Millisecond)
		return ctx.Err()
	case <-r.free:
		return nil
	}
}

func stub(t *testing.T) (look, check *reader) {
	look, check = &reader{free: make(chan struct{})}, &reader{free: make(chan struct{})}
	b, c := behind, compare
	t.Cleanup(func() { behind, compare = b, c })
	behind = func(ctx context.Context, _ dupes.Options, _ []string, _ []scan.Item) (*dupes.Report, error) {
		if err := look.read(ctx); err != nil {
			return nil, err
		}
		return dupes.Join(), nil
	}
	compare = func(ctx context.Context, path string, _ dupes.Options) (*dupes.Report, error) {
		if err := check.read(ctx); err != nil {
			return nil, err
		}
		r := dupes.Join()
		r.Root = path
		return r, nil
	}
	return look, check
}

// A clean-up cannot move a folder while the look that follows a scan reads in
// it. The look makes room, and begins again afterwards.
func TestACleanUpDoesNotWaitForTheLook(t *testing.T) {
	look, _ := stub(t)
	d := newDesk(t)
	if v := d.left(); v["status"] != "reading" {
		t.Fatal(v)
	}
	d.until("a look", func() bool { return look.open.Load() == 1 })
	id := d.left()["id"]
	if code, v := d.ask("POST", "/api/clean", `{"planId":"old"}`); code != 409 || v["code"] != "plan_expired" {
		t.Fatal(code, v)
	}
	if n := look.open.Load(); n != 0 {
		t.Fatal("still reading:", n)
	}
	// The page goes on asking, as it was told that something is being read.
	d.a.cleaning.Store(true)
	for range 3 {
		if v := d.left(); v["status"] != "reading" || v["id"] != id {
			t.Fatal(v)
		}
	}
	if n := look.begun.Load(); n != 1 {
		t.Fatal("it read during a clean-up:", n)
	}
	if code, _ := d.ask("POST", "/api/deep/start", `{"path":`+quoted(t.TempDir())+`}`); code != 409 {
		t.Error("a deep check during a clean-up:", code)
	}
	d.a.cleaning.Store(false)
	d.left()
	d.until("another look", func() bool { return look.begun.Load() == 2 })
	close(look.free)
	d.until("a list", func() bool { return d.left()["status"] == "done" })
	if n := look.begun.Load(); n != 2 {
		t.Error("looks:", n)
	}
}

// A deep check is what the user waits for, so the clean-up has to.
func TestACleanUpWaitsForADeepCheck(t *testing.T) {
	look, check := stub(t)
	close(look.free)
	d := newDesk(t)
	d.until("a list", func() bool { return d.left()["status"] == "done" })
	root := quoted(t.TempDir())
	if code, v := d.ask("POST", "/api/deep/start", `{"path":`+root+`}`); code != 200 {
		t.Fatal(code, v)
	}
	d.until("a check", func() bool { return check.open.Load() == 1 })
	if code, v := d.ask("POST", "/api/clean", `{"planId":"old"}`); code != 409 || v["code"] != "deep" {
		t.Fatal(code, v)
	}
	if code, v := d.ask("POST", "/api/left/clean", `{"id":`+quoted(d.left()["id"].(string))+`,"picks":[{"id":"x","side":"path"}]}`); code != 409 || v["code"] != "busy" {
		t.Fatal(code, v)
	}
	if check.open.Load() != 1 {
		t.Fatal("the check was stopped")
	}
	// Once it is cancelled, what it had open is waited for.
	d.ask("POST", "/api/deep/cancel", "{}")
	if code, v := d.ask("POST", "/api/clean", `{"planId":"old"}`); code != 409 || v["code"] != "plan_expired" || check.open.Load() != 0 {
		t.Fatal(code, v, check.open.Load())
	}
}

// What goes wrong is told on the page, and the app goes on. The user may ask for
// another look.
func TestAMistakeIsToldOnThePage(t *testing.T) {
	stub(t)
	d := newDesk(t)
	behind = func(ctx context.Context, o dupes.Options, roots []string, items []scan.Item) (*dupes.Report, error) {
		return nil, errors.New("读不出会话，什么也没有列出: x")
	}
	d.left()
	d.until("an error", func() bool { return d.left()["status"] == "error" })
	if v := d.left(); v["error"] != "读不出会话，什么也没有列出: x" {
		t.Error(v)
	}
	d.ask("GET", "/api/left?again", "")
	d.until("the same error", func() bool { return d.left()["status"] == "error" })
	if err := empty(nil, dupes.Options{}, nil, nil); err == nil || !strings.Contains(err.Error(), "内部错误") {
		t.Error(err)
	}
}

// A look takes about a minute. The list from the last one stays in sight that
// long, to look at only, and nothing of it is mixed with the new one.
func TestTheLastListStaysUntilTheNext(t *testing.T) {
	d := newDesk(t)
	unit := func(id string, days int) *dupes.Unit {
		return &dupes.Unit{ID: id, Path: `C:\p\temp\` + id, Root: `C:\p`, Why: dupes.Left, Days: days}
	}
	next, free := dupes.Join(), make(chan error)
	old := behind
	t.Cleanup(func() { behind = old })
	behind = func(context.Context, dupes.Options, []string, []scan.Item) (*dupes.Report, error) {
		if err := <-free; err != nil {
			return nil, err
		}
		return next, nil
	}
	rescan := func() map[string]any {
		t.Helper()
		d.ask("POST", "/api/scan", "{}")
		d.until("a scan", func() bool {
			_, v := d.ask("GET", "/api/progress", "")
			s, _ := v["scan"].(map[string]any)
			return s["status"] == "done"
		})
		return d.left()
	}
	names := func(v map[string]any) string {
		t.Helper()
		var out []string
		for _, u := range v["units"].([]any) {
			u := u.(map[string]any)
			out = append(out, fmt.Sprint(u["id"], u["days"]))
		}
		return fmt.Sprint(v["status"], out)
	}
	over := func(err error) string {
		t.Helper()
		free <- err
		d.until("the end of a look", func() bool { return d.left()["status"] != "reading" })
		return names(d.left())
	}
	next.Units = []*dupes.Unit{unit("a", 1), unit("b", 2)}
	if v := names(d.left()); v != "reading[]" {
		t.Error("before any:", v)
	}
	if v := over(nil); v != "done[a1 b2]" {
		t.Error("the first:", v)
	}
	next = dupes.Join()
	next.Units = []*dupes.Unit{unit("a", 5), unit("c", 0)}
	v := rescan()
	if got := names(v); got != "reading[a1 b2]" {
		t.Error("meanwhile:", got)
	}
	if code, _ := d.ask("POST", "/api/left/clean", `{"id":`+quoted(v["id"].(string))+`,"picks":[{"id":"a","side":"path"}]}`); code != 409 {
		t.Error("cleaned by a list that is old:", code)
	}
	if v := over(nil); v != "done[a5 c0]" {
		t.Error("the second:", v)
	}
	if v := names(rescan()); v != "reading[a5 c0]" {
		t.Error("before a failure:", v)
	}
	if v := over(errors.New("no")); v != "error[]" {
		t.Error("a failure:", v)
	}
}
