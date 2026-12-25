package gui

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/testenv"
)

func fakeStar(t *testing.T, script string) (*api, string) {
	t.Helper()
	h := testenv.Home(t)
	t.Setenv("PATH", h)
	if script != "" {
		if e := os.WriteFile(filepath.Join(h, "gh"), []byte("#!/bin/sh\n"+script), 0700); e != nil {
			t.Fatal(e)
		}
	}
	return &api{starClient: &starClient{timeout: 15 * time.Second, open: func(string) error { t.Fatal("unexpected browser"); return nil }}}, h
}
func TestStarActions(t *testing.T) {
	for _, action := range []string{"star", "dismiss", "open", "missing", "failed", "invalid", "broken"} {
		t.Run(action, func(t *testing.T) {
			script := `echo call >> "$HOME/calls"
 [ "$*" = "api --hostname github.com -X PUT user/starred/zixin947/ajk" ] || exit 1
 [ "$GH_PROMPT_DISABLED:$GH_NO_UPDATE_NOTIFIER:$GH_NO_EXTENSION_UPDATE_NOTIFIER" = "1:1:1" ] || exit 2
 if read line; then exit 3; fi
 echo private-message >&2
 exit 0`
			if action == "missing" {
				script = ""
			}
			if action == "failed" {
				script = "echo private-message >&2; exit 4"
			}
			a, h := fakeStar(t, script)
			paths, _ := appdir.Resolve()
			if e := os.MkdirAll(paths.Config, 0700); e != nil {
				t.Fatal(e)
			}
			old := `{"preferences":{"theme":"dark"},"unknown":1}`
			if action == "broken" {
				old = `{"star":{"starred":"oops"}}`
			}
			if e := os.WriteFile(paths.ConfigFile(), []byte(old), 0600); e != nil {
				t.Fatal(e)
			}
			_, state := post(t, a, "/api/state", nil)
			if action == "broken" {
				if _, ok := state["star"]; ok {
					t.Fatal(state)
				}
				return
			}
			if state["star"].(object)["starred"] != false {
				t.Fatal(state)
			}
			if _, e := os.Stat(filepath.Join(h, "calls")); !os.IsNotExist(e) {
				t.Fatal("preflight")
			}
			opened := false
			a.starClient.open = func(url string) error { opened = url == "https://github.com/zixin947/ajk"; return nil }
			act := action
			if action == "missing" || action == "failed" {
				act = "star"
			}
			code, r := post(t, a, "/api/star", object{"action": act, "path": "https://other.invalid"})
			j, _ := json.Marshal(r)
			t.Logf("%d %s", code, j)
			if action == "invalid" {
				if code != 400 {
					t.Fatal(code)
				}
				return
			}
			success := action != "missing" && action != "failed"
			if code != 200 || r["ok"] != success || r["starred"] != (action == "star") || r["dismissed"] != (action == "dismiss" || action == "open") || opened != (action == "open") {
				t.Fatal(code, r)
			}
			b, _ := json.Marshal(r)
			if strings.Contains(string(b), "private-message") {
				t.Fatal("diagnostics leaked")
			}
			if action == "star" {
				post(t, a, "/api/star", object{"action": "star"})
				b, _ = os.ReadFile(filepath.Join(h, "calls"))
				if string(b) != "call\n" {
					t.Fatal("repeat")
				}
			}
			b, _ = os.ReadFile(paths.ConfigFile())
			if !success && string(b) != old {
				t.Fatal("saved failure")
			}
			if !strings.Contains(string(b), "unknown") {
				t.Fatal("lost settings")
			}
			_, next := post(t, &api{}, "/api/state", nil)
			s := next["star"].(object)
			if s["starred"] != r["starred"] || s["dismissed"] != r["dismissed"] {
				t.Fatal(s)
			}
		})
	}
}

func TestStarStop(t *testing.T) {
	for _, mode := range []string{"timeout", "cancel", "window"} {
		t.Run(mode, func(t *testing.T) {
			a, h := fakeStar(t, `echo call >> "$HOME/calls"
 /bin/sleep 25 &
 echo $! > "$HOME/pid"
 wait`)
			if mode == "timeout" {
				a.starClient.timeout = 2 * time.Second
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			done := make(chan string, 2)
			run := func() {
				w := httptest.NewRecorder()
				a.serve(w, httptest.NewRequestWithContext(ctx, "POST", "/api/star", strings.NewReader(`{"action":"star"}`)))
				done <- w.Body.String()
			}
			go run()
			var pid int
			end := time.Now().Add(5 * time.Second)
			for time.Now().Before(end) {
				b, _ := os.ReadFile(filepath.Join(h, "pid"))
				pid, _ = strconv.Atoi(strings.TrimSpace(string(b)))
				if pid > 0 {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			if pid <= 0 {
				t.Fatal("missing child")
			}
			go run()
			time.Sleep(75 * time.Millisecond)
			if mode == "cancel" {
				cancel()
			} else if mode == "window" {
				a.stopStar()
			}
			for range 2 {
				select {
				case b := <-done:
					if !strings.Contains(b, `"ok":false`) {
						t.Fatal(b)
					}
				case <-time.After(6 * time.Second):
					t.Fatal("still running")
				}
			}
			for range 100 {
				if syscall.Kill(pid, 0) == syscall.ESRCH {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			if syscall.Kill(pid, 0) != syscall.ESRCH {
				t.Fatal("child survived")
			}
			b, _ := os.ReadFile(filepath.Join(h, "calls"))
			if string(b) != "call\n" {
				t.Fatal("duplicate invocation")
			}
		})
	}
}

func TestStarFallback(t *testing.T) {
	a, h := fakeStar(t, "exit 0")
	a.starClient.fallback = []string{h}
	t.Setenv("PATH", t.TempDir())
	a.starClient.open = func(string) error { return os.ErrPermission }
	if code, v := post(t, a, "/api/star", object{"action": "open"}); code != 200 || v["ok"] != false || v["dismissed"] != false {
		t.Fatal(code, v)
	}
	t.Setenv("PATH", t.TempDir())
	if code, v := post(t, a, "/api/star", object{"action": "star"}); code != 200 || v["ok"] != true {
		t.Fatal(code, v)
	}
}

func TestStarInvalidConfig(t *testing.T) {
	a, _ := fakeStar(t, "")
	p, _ := appdir.Resolve()
	if e := os.MkdirAll(p.Config, 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(p.ConfigFile(), []byte("{"), 0600); e != nil {
		t.Fatal(e)
	}
	if code, v := post(t, a, "/api/state", nil); code != 500 || v["star"] != nil {
		t.Fatal(code, v)
	}
}
