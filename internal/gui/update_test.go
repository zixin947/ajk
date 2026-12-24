package gui

import (
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/testenv"
	"github.com/zixin947/ajk/internal/update"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestUpdateAPI(t *testing.T) {
	testenv.Home(t)
	_, a := newHandler(Options{Version: "v1.0.0"})
	call := func(path, body string, status int) string {
		method := "GET"
		if body != "" {
			method = "POST"
		}
		w := httptest.NewRecorder()
		a.serve(w, httptest.NewRequest(method, path, strings.NewReader(body)))
		if w.Code != status {
			t.Errorf("%s %d %s", path, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	if !strings.Contains(call("/api/state", "", 200), `"update":null`) {
		t.Fatal("web")
	}
	p, _ := appdir.Resolve()
	os.MkdirAll(p.Config, 0700)
	os.WriteFile(p.ConfigFile(), []byte(`{"preferences":{"updates":{"future":true}}}`), 0600)
	c, e := p.ReadConfig()
	if e != nil || !c.Preferences.Updates.Auto {
		t.Fatal(e)
	}
	var requests atomic.Int32
	block := make(chan struct{})
	started := make(chan struct{})
	a.up = &updater{updateState: updateState{Status: "idle"}, check: func(string) (string, error) { requests.Add(1); return "v2.0.0", nil }, prepare: func(_ string, cb update.Progress) error { cb(5, 10); close(started); <-block; return nil }}
	call("/api/settings", `{"updates":{}}`, 200)
	if c, e = p.ReadConfig(); e != nil || !c.Preferences.Updates.Auto {
		t.Fatal("an empty change turned it off", e)
	}
	call("/api/settings", `{"updates":{"auto":false}}`, 200)
	data, _ := os.ReadFile(p.ConfigFile())
	if !strings.Contains(string(data), "future") {
		t.Fatal("unknown key")
	}
	a.checkDue()
	if requests.Load() != 0 || a.up.Status != "idle" {
		t.Fatal("auto")
	}
	const install = `{"action":"install"}`
	call("/api/update", install, 409)
	call("/api/update", `{"action":"check"}`, 200)
	wait := func(status string) {
		for i := 0; i < 200; i++ {
			a.mu.Lock()
			ok := a.up.Status == status
			a.mu.Unlock()
			if ok {
				return
			}
			time.Sleep(time.Millisecond * 10)
		}
		t.Fatal(status)
	}
	wait("idle")
	call("/api/update", install, 200)
	<-started
	call("/api/update", install, 200)
	for _, path := range []string{"/api/state", "/api/progress"} {
		if !strings.Contains(call(path, "", 200), `"done":5`) {
			t.Error(path)
		}
	}
	close(block)
	wait("ready")
}

func TestAutomaticRetry(t *testing.T) {
	testenv.Home(t)
	_, a := newHandler(Options{Version: "v1.0.0"})
	a.up = &updater{updateState: updateState{Status: "idle"}, check: func(string) (string, error) { return "", os.ErrDeadlineExceeded }}
	a.checkDue()
	for range 200 {
		a.mu.Lock()
		idle := a.up.Status == "idle"
		next := a.up.next
		code := a.up.Error
		a.mu.Unlock()
		if idle {
			if code != "" || time.Until(next) < 5*time.Hour || time.Until(next) > 6*time.Hour {
				t.Fatal(code, next)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("check did not finish")
}
