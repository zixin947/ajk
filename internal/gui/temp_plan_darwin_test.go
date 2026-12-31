package gui

import (
	"crypto/sha512"
	"fmt"
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	_ "unsafe"
)

// Use the scanner's test clock without exposing an aging override to clients.
//
//go:linkname tempClock github.com/zixin947/ajk/internal/scan.tempNow
var tempClock func() time.Time

func TestRemainderAPI(t *testing.T) {
	old := tempClock
	tempClock = func() time.Time { return time.Now().Add(48 * time.Hour) }
	defer func() { tempClock = old }()
	for _, mode := range []string{"whole", "both", "failure", "cache", "forged", "path", "request", "changed", "busy", "missing", "defaults"} {
		t.Run(mode, func(t *testing.T) {
			home := testenv.Home(t)
			base := t.TempDir()
			t.Setenv("TMPDIR", base)
			root := filepath.Join(base, "example-test")
			payload := []byte("x")
			if mode == "failure" {
				payload = make([]byte, 5<<20)
			}
			sum := fmt.Sprintf("%x", sha512.Sum512(payload))
			cache := filepath.Join(root, "npm/_cacache/content-v2")
			file := filepath.Join(cache, "sha512", sum[:2], sum[2:4], sum[4:])
			mustV(t, os.MkdirAll(filepath.Dir(file), 0700))
			mustV(t, os.WriteFile(file, payload, 0600))
			if mode == "failure" {
				parent := filepath.Dir(cache)
				mustV(t, os.Chmod(parent, 0555))
				t.Cleanup(func() {
					os.Chmod(parent, 0700)
					dirs, _ := filepath.Glob(filepath.Join(home, ".Trash", "*", "npm", "_cacache"))
					for _, d := range dirs {
						os.Chmod(d, 0700)
					}
				})
			}
			note := filepath.Join(root, "package.json")
			mustV(t, os.WriteFile(note, nil, 0600))
			mustV(t, os.Truncate(note, 110<<20))
			if mode == "defaults" {
				_, app := newHandler(Options{})
				for step := range 3 {
					if step == 2 {
						_, app = newHandler(Options{})
					} else {
						if c, b := post(t, app, "/api/scan", object{}); c != 200 {
							t.Fatal(c, b)
						}
						for end := time.Now().Add(time.Minute); ; time.Sleep(20 * time.Millisecond) {
							_, b := post(t, app, "/api/progress", nil)
							status := b["scan"].(object)["status"]
							if status == "done" {
								break
							}
							if status == "error" || time.Now().After(end) {
								t.Fatal(status)
							}
						}
					}
					_, b := post(t, app, "/api/state", nil)
					rows := b["result"].(object)["items"].([]any)
					found := false
					for _, raw := range rows {
						v := raw.(object)
						if v["tempKind"] == "npm-content" {
							found = true
							if v["defaultSelected"] != true {
								t.Error("not selected", step, v["protected"])
							}
						}
					}
					if !found {
						t.Fatal("missing cache", step)
					}
				}
				return
			}
			r := scan.RunPhased(t.Context(), home, appdir.Config{}, nil, nil, func(scan.Result) {})
			a := &api{scopeKey: scope(appdir.Config{Preferences: appdir.Defaults()}), scannedAt: now(), result: &r, scanID: "S", scan: object{"status": "done"}}
			var ids []string
			for j, v := range r.Items {
				if !v.Temporary() || mode == "whole" && !v.TempRemainder() || mode == "cache" && v.TempRemainder() {
					continue
				}
				if mode == "path" {
					r.Items[j].Path += "fake"
				}
				ids = append(ids, v.ID)
			}
			if len(ids) == 0 {
				t.Fatal("no rows")
			}
			if mode == "forged" {
				ids[0] = "fake"
			}
			q := object{"scanId": "S", "ids": ids}
			if mode == "request" {
				q["path"] = root + "other"
			}
			switch mode {
			case "changed":
				mustV(t, os.WriteFile(note+".new", []byte("late"), 0600))
			case "missing":
				mustV(t, os.Rename(root, root+"-gone"))
			case "busy":
				f, e := os.Open(note)
				mustV(t, e)
				defer f.Close()
			}
			code, p := post(t, a, "/api/plan", q)
			if mode == "changed" || mode == "busy" || mode == "missing" {
				if code != 200 {
					t.Fatal(code, p)
				}
				for _, raw := range p["protected"].([]any) {
					v := raw.(object)
					if v["tempKind"] == "remainder" && v["protected"] != "" {
						why := v["protected"].(string)
						if mode == "changed" && !strings.Contains(why, "变化") || mode == "missing" && !strings.Contains(why, "无法") || mode == "busy" && !strings.Contains(why, "打开") {
							t.Fatal(why)
						}
						return
					}
				}
				t.Fatal("missing protected remainder", mode)
			}
			if mode == "forged" || mode == "path" || mode == "request" {
				if code == 200 {
					t.Fatal("forgery accepted")
				}
				return
			}
			if code != 200 || p["planned"] != float64(len(ids)) {
				t.Fatal(code, p)
			}
			total, trash := float64(110<<20)+float64(len(payload)), float64(110<<20)
			if mode == "whole" {
				trash++
			}
			if mode == "cache" {
				total = 1
				trash = 0
			}
			if p["plannedBytes"] != total || p["trashBytes"] != trash {
				t.Error("plan", p["plannedBytes"], p["trashBytes"])
			}
			if code, b := post(t, a, "/api/clean", object{"planId": p["planId"]}); code != 200 {
				t.Fatal(code, b)
			}
			if mode == "failure" {
				trash = total
			}
			for end := time.Now().Add(time.Minute); ; time.Sleep(20 * time.Millisecond) {
				_, b := post(t, a, "/api/progress", nil)
				run := b["run"].(object)
				if run["status"] == "done" {
					if run["bytes"] != total || run["trashBytes"] != trash {
						t.Error("run", run["bytes"], run["trashBytes"])
					}
					_, state := post(t, a, "/api/state", nil)
					hist := state["history"].([]any)[0].(object)
					if hist["bytes"] != total || hist["trashBytes"] != trash {
						t.Error("history", hist)
					}
					if mode == "whole" {
						_, again := newHandler(Options{})
						for _, app := range []*api{a, again} {
							if app.result == nil || len(app.result.Items) != 0 || len(app.result.Inventory) != 0 {
								t.Error("stale children")
							}
						}
					}
					if mode == "failure" {
						if run["success"] != float64(1) || run["failed"] != float64(1) {
							t.Fatal(run)
						}
						_, detail := post(t, a, "/api/history/detail", object{"runId": run["runId"]})
						events := detail["items"].([]any)
						moved := events[1].(object)["result"].(object)["trashPath"].(string)
						rel, _ := filepath.Rel(root, file)
						st, e := os.Stat(filepath.Join(moved, rel))
						mustV(t, e)
						if st.Size() != int64(len(payload)) {
							t.Fatal(st.Size())
						}
						for _, item := range []object{state["run"].(object)["items"].([]any)[0].(object), events[0].(object)["result"].(object)} {
							if !strings.Contains(fmt.Sprint(item["error"]), "随整个文件夹") {
								t.Error("missing move explanation")
							}
						}
					} else if run["success"] != float64(len(ids)) {
						t.Fatal(run)
					}
					if c, _ := post(t, a, "/api/history/detail", object{"runId": run["runId"]}); c != 200 {
						t.Fatal(c)
					}
					break
				}
				if time.Now().After(end) || run["status"] == "error" {
					t.Fatal(run)
				}
			}
			if _, e := os.Stat(root); os.IsNotExist(e) != (mode != "cache") {
				t.Fatal(e)
			}
			if _, e := os.Stat(file); !os.IsNotExist(e) {
				t.Fatal(e)
			}
		})
	}
}
