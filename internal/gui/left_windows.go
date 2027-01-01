package gui

import (
	"crypto/rand"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/zixin947/ajk/internal/dupes"
	"github.com/zixin947/ajk/internal/scan"
)

// left follows every scan with a look at the projects it found: what agents
// left behind there, and what looks like a copy. It has the page and the way to
// clean of a deep check. The scan is over by then and does not wait for it.
type left struct {
	deep
	scan string // the one the view belongs to. "" while a look waits for its turn
}

// yield stops a look on its way. follow starts another one afterwards.
func (l *left) yield() (resume func(), ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.view.Status == "cleaning" {
		return nil, false
	}
	if l.view.Status == "reading" {
		l.stopLook()
		l.scan = ""
	}
	return l.rest()
}

// still is what the last look found and is there yet. A look takes a while, and
// until it is over the page shows these, to look at only. Call it locked.
func (l *left) still() (out []deepUnit) {
	for _, u := range l.view.Units {
		if u.Gone == "" {
			out = append(out, deepUnit{Unit: u.Unit})
		}
	}
	return out
}

// stopLook ends a look. What still comes from it is not wanted. Call it locked.
func (l *left) stopLook() {
	if l.cancel != nil {
		l.cancel()
	}
	l.serial++
}

func (l *left) serve(w http.ResponseWriter, r *http.Request) {
	switch r.Method + " " + r.URL.Path {
	case "GET /api/left":
		l.follow(r.URL.Query().Has("again"))
	case "POST /api/left/clean":
		var q struct {
			ID    string
			Picks []dupes.Pick
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
		if dec.Decode(&q) != nil || dec.Decode(new(any)) != io.EOF {
			problem(w, 400, "json", "请求格式错误")
			return
		}
		if status, code, msg := l.clean(q.ID, q.Picks); status != 0 {
			problem(w, status, code, strings.Replace(msg, "重新检查", "重新扫描", 1))
			return
		}
	case "POST /api/left/reveal":
		var q struct{ Path string }
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
		if dec.Decode(&q) != nil || dec.Decode(new(any)) != io.EOF {
			problem(w, 400, "json", "请求格式错误")
			return
		}
		if status, code, msg := l.reveal(q.Path); status != 0 {
			problem(w, status, code, strings.Replace(msg, "重新检查", "重新扫描", 1))
			return
		}
	default:
		problem(w, 404, "missing", "接口不存在")
		return
	}
	l.mu.Lock()
	v := l.snapshot()
	l.mu.Unlock()
	v.Units = unprotected(v.Units)
	reply(w, 200, v)
}

// unprotected leaves out what the user said since must never go. What went
// already stays, as the page counts it.
func unprotected(units []deepUnit) []deepUnit {
	o, err := dupes.Settings()
	if err != nil || len(o.Config.Protect.Paths)+len(o.Config.Protect.Projects) == 0 {
		return units // nothing is cleaned without the settings
	}
	return slices.DeleteFunc(units, func(u deepUnit) bool {
		return u.Gone == "" && scan.Protected(o.Config.Protect, scan.Item{Path: u.Path})
	})
}

// follow starts a look when there is a scan it has not been to yet, or when the
// user asks for another one after an error. While something is being cleaned it
// waits, and the page asks again.
func (l *left) follow(again bool) {
	a := l.a
	a.mu.Lock()
	if a.result == nil || a.stale || a.scanning != nil || a.scan["status"] == "running" {
		a.mu.Unlock()
		return
	}
	id, items, worked := a.scanID, slices.Clone(a.result.Items), dupes.Worked(a.found)
	var roots []string
	for _, r := range a.found {
		roots = append(roots, r.Path)
	}
	a.mu.Unlock()
	if len(roots) == 0 {
		roots = a.others()
	}
	tidying := a.tidying()
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.view.Status == "cleaning" || l.scan == id && !(again && l.view.Status == "error") {
		return
	}
	l.stopLook()
	if l.scan != "" || l.view.Status != "reading" {
		l.scan, l.view = "", deepView{Status: "reading", ID: rand.Text(), Phase: "walk", Units: l.still()}
	}
	if tidying || l.held > 0 {
		return
	}
	ctx, wait, done := l.begin()
	serial := l.serial
	l.scan, l.report, l.went, l.kept = id, nil, nil, nil // what is to stay is on disk by now
	go func() {
		defer done()
		wait()
		o, err := dupes.Settings()
		var r *dupes.Report
		if err == nil {
			o.Worked = worked
			r, err = behind(ctx, o, roots, items)
		}
		l.mu.Lock()
		defer l.mu.Unlock()
		if l.serial != serial {
			return
		}
		l.view.Units = nil
		if err != nil {
			l.view.Status, l.view.Error = "error", err.Error()
			return
		}
		l.view.Status, l.view.Warnings, l.view.Bytes, l.view.Files = "done", r.Warnings, r.Bytes, r.Files
		l.show(r)
	}()
}
