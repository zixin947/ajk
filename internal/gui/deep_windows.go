package gui

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/zixin947/ajk/internal/clean"
	"github.com/zixin947/ajk/internal/dupes"
	"github.com/zixin947/ajk/internal/leftover"
	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/scan"
)

func init() {
	platformAPI = func(a *api) http.HandlerFunc {
		d, l := lists(a)
		return func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.URL.Path == "/api/clean":
				for _, p := range []partner{d, l} {
					resume, ok := p.yield()
					if !ok {
						problem(w, 409, "deep", "正在检查，请等它完成")
						return
					}
					defer resume()
				}
				a.serve(w, r)
			case strings.HasPrefix(r.URL.Path, "/api/left"):
				l.serve(w, r)
			default:
				d.serve(w, r)
			}
		}
	}
}

// partner is the other one of two lists.
type partner interface {
	forget(went, stays []string)
	yield() (resume func(), ok bool)
}

// lists makes the two lists of things that may go. Each tells the other.
func lists(a *api) (*deep, *left) {
	d := &deep{a: a, view: deepView{Status: "idle"}}
	l := &left{deep: deep{a: a, view: deepView{Status: "idle"}}}
	d.other, l.other = l, d
	return d, l
}

// deep compares everything in one folder by content. It only runs when asked
// to, apart from the scans, and nothing it finds is chosen beforehand.
type deep struct {
	a      *api
	mu     sync.Mutex
	view   deepView
	report *dupes.Report
	cancel context.CancelFunc
	over   chan struct{} // closed when the last one to read is done
	serial int
	held   int // clean-ups that are about to begin

	other      partner
	went, kept []string // told by the other one
}

// yield makes room for a clean-up, which cannot move a folder while something in
// it is being read. It says no while the user waits for a check. Nothing new is
// read before resume is called, which is once the clean-up has begun.
func (d *deep) yield() (resume func(), ok bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.view.Status == "reading" || d.view.Status == "cleaning" {
		return nil, false
	}
	return d.rest()
}

// rest waits until nothing is read any more. Call it locked. It lets go of the
// lock meanwhile.
func (d *deep) rest() (resume func(), ok bool) {
	d.held++
	resume = func() {
		d.mu.Lock()
		defer d.mu.Unlock()
		d.held--
	}
	if d.over == nil {
		return resume, true
	}
	over := d.over
	d.mu.Unlock()
	defer d.mu.Lock()
	select {
	case <-over:
		return resume, true
	case <-time.After(20 * time.Second):
		resume()
		return nil, false
	}
}

// begin gives the next one to read its turn, after the last one. Call it locked,
// and done when there is nothing more to read.
func (d *deep) begin() (ctx context.Context, wait, done func()) {
	last, over := d.over, make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	d.serial++
	d.cancel, d.over = cancel, over
	return ctx, func() {
			if last != nil {
				<-last
			}
		}, func() {
			cancel()
			close(over)
		}
}

// tidying says that something is being cleaned.
func (a *api) tidying() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.run["status"] == "running" || a.cleaning.Load()
}

// forget takes from the list what the other one has dealt with, and what it said
// would stay. The next look finds out by itself.
func (d *deep) forget(went, stays []string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.went, d.kept = append(d.went, went...), append(d.kept, stays...)
	if d.report != nil {
		d.show(d.report)
	}
}

// show puts a report on the page, without what was dealt with elsewhere.
func (d *deep) show(r *dupes.Report) {
	touched := func(u *dupes.Unit) bool {
		return slices.ContainsFunc(append(d.went[:len(d.went):len(d.went)], d.kept...), func(p string) bool {
			return overlap(p, u.Path) || u.Keep != "" && overlap(p, u.Keep) && slices.Contains(d.went, p)
		})
	}
	r.Units = slices.DeleteFunc(r.Units, touched)
	d.view.Review = slices.DeleteFunc(slices.Clone(r.Review), func(v leftover.Review) bool {
		return slices.ContainsFunc(d.went, func(p string) bool {
			return overlap(p, v.Path) || v.Script != "" && overlap(p, v.Script) || v.Peer != "" && overlap(p, v.Peer)
		})
	})
	before := d.view.Units
	d.report, d.view.Units = r, nil
	for _, u := range r.Units {
		v := deepUnit{Unit: u}
		if i := slices.IndexFunc(before, func(b deepUnit) bool { return b.ID == u.ID }); i >= 0 {
			v = before[i]
		}
		d.view.Units = append(d.view.Units, v)
	}
}

// overlap says that one path is the other, or in it.
func overlap(a, b string) bool {
	a, b = strings.ToLower(a)+`\`, strings.ToLower(b)+`\`
	return strings.HasPrefix(a, b) || strings.HasPrefix(b, a)
}

type deepUnit struct {
	*dupes.Unit
	Gone    string `json:"gone"`
	Error   string `json:"error"`
	Warning string `json:"warning"`
	Unsure  bool   `json:"unsure"` // it may be in the bin, or deleted for good
}

// note writes down how it went with one, and says whether it is gone. What was
// deleted for good is, but it is not in the recycle bin, or nobody can tell.
func (u *deepUnit) note(run *deepRun, side string, res safety.Result) bool {
	run.Done++
	u.Error = res.Error
	switch {
	case dupes.Destroyed(res):
		run.Failed++
		u.Gone, u.Error, u.Warning, u.Unsure = side, "", res.Error, dupes.Unsure(res)
	case res.Error != "":
		run.Failed++
	default:
		run.Bytes += res.Bytes
		u.Gone, u.Warning = side, ""
	}
	return u.Gone != ""
}

type deepRun struct {
	Done    int    `json:"done"`
	Total   int    `json:"total"`
	Bytes   int64  `json:"bytes"`
	Current string `json:"current"`
	Failed  int    `json:"failed"`
}

type deepView struct {
	Status   string            `json:"status"`
	ID       string            `json:"id"`
	Root     string            `json:"root"`
	Name     string            `json:"name"`
	Phase    string            `json:"phase"`
	Done     int64             `json:"done"`
	Total    int64             `json:"total"`
	Error    string            `json:"error"`
	Bytes    int64             `json:"bytes"`
	Files    int               `json:"files"`
	Units    []deepUnit        `json:"units"`
	Review   []leftover.Review `json:"review,omitempty"`
	Places   []dupes.Place     `json:"places"`
	Warnings []string          `json:"warnings"`
	Run      *deepRun          `json:"run"`
}

// snapshot copies what may change, so that it is written without the lock.
func (d *deep) snapshot() deepView {
	v := d.view
	v.Units = append([]deepUnit{}, v.Units...)
	v.Review = slices.Clone(v.Review)
	v.Places = append([]dupes.Place{}, v.Places...)
	v.Warnings = append([]string{}, v.Warnings...)
	if v.Run != nil {
		run := *v.Run
		v.Run = &run
	}
	return v
}

func (d *deep) serve(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Path, ID string
		Picks    []dupes.Pick
	}
	route := r.Method + " " + r.URL.Path
	if r.Method == "POST" {
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
		if dec.Decode(&q) != nil || dec.Decode(new(any)) != io.EOF {
			problem(w, 400, "json", "请求格式错误")
			return
		}
	}
	var status int
	var code, msg string
	switch route {
	case "GET /api/deep":
	case "POST /api/deep/start":
		status, code, msg = d.start(q.Path)
	case "POST /api/deep/cancel":
		d.stop()
	case "POST /api/deep/clean":
		status, code, msg = d.clean(q.ID, q.Picks)
	case "POST /api/deep/reveal":
		status, code, msg = d.reveal(q.Path)
	default:
		status, code, msg = 404, "missing", "接口不存在"
	}
	if status != 0 {
		problem(w, status, code, msg)
		return
	}
	d.mu.Lock()
	v := d.snapshot()
	d.mu.Unlock()
	reply(w, 200, v)
}

// others are the folders of the last scan.
func (a *api) others() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	roots := []string{}
	if a.result != nil {
		for _, i := range a.result.Items {
			if i.Project.Root != "" && !slices.Contains(roots, i.Project.Root) {
				roots = append(roots, i.Project.Root)
			}
		}
	}
	for _, r := range a.found {
		if !slices.Contains(roots, r.Path) {
			roots = append(roots, r.Path)
		}
	}
	return roots
}

func (d *deep) start(path string) (int, string, string) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return 400, "root", "请填写完整的文件夹路径"
	}
	o, err := dupes.Settings()
	if err != nil {
		return 500, "config", "配置不可读"
	}
	o.Others = d.a.others()
	tidying := d.a.tidying()
	d.mu.Lock()
	defer d.mu.Unlock()
	if tidying || d.held > 0 || d.view.Status == "reading" || d.view.Status == "cleaning" {
		return 409, "busy", "正在检查或清理"
	}
	ctx, wait, done := d.begin()
	serial := d.serial
	d.report, d.went, d.kept = nil, nil, nil
	d.view = deepView{Status: "reading", ID: rand.Text(), Root: path, Name: filepath.Base(path), Phase: "walk"}
	// current runs do for this check, unless the user has gone on to another.
	current := func(do func()) {
		d.mu.Lock()
		defer d.mu.Unlock()
		if d.serial == serial {
			do()
		}
	}
	o.Progress = func(phase string, done, total int64) {
		current(func() {
			if phase == d.view.Phase && done < d.view.Done {
				return // several readers report, not always in order
			}
			d.view.Phase, d.view.Done, d.view.Total = phase, done, total
		})
	}
	go func() {
		defer done()
		wait()
		r, err := compare(ctx, path, o)
		current(func() {
			switch {
			case errors.Is(err, context.Canceled):
				d.view = deepView{Status: "idle"}
			case err != nil:
				d.view.Status, d.view.Error = "error", err.Error()
			default:
				d.view.Status, d.view.Root, d.view.Name = "done", r.Root, filepath.Base(r.Root)
				d.view.Bytes, d.view.Files, d.view.Places, d.view.Warnings = r.Bytes, r.Files, r.Places, r.Warnings
				d.show(r)
			}
		})
	}()
	return 0, "", ""
}

// compare and behind do the reading. A mistake in there is an error like others.
var (
	compare = func(ctx context.Context, path string, o dupes.Options) (_ *dupes.Report, err error) {
		defer leftover.Caught(&err)
		return dupes.Find(ctx, path, o)
	}
	behind = func(ctx context.Context, o dupes.Options, roots []string, items []scan.Item) (_ *dupes.Report, err error) {
		defer leftover.Caught(&err)
		return dupes.Behind(ctx, o, roots, items)
	}
)

// reveal shows one of the places on the list, and no other. For one that is gone
// Explorer would open some folder that has nothing to do with it.
func (d *deep) reveal(path string) (int, string, string) {
	d.mu.Lock()
	listed := slices.ContainsFunc(d.view.Units, func(u deepUnit) bool { return path != "" && (u.Path == path || u.Keep == path) }) ||
		slices.ContainsFunc(d.view.Review, func(v leftover.Review) bool { return path != "" && v.Path == path }) ||
		slices.ContainsFunc(d.view.Places, func(p dupes.Place) bool { return p.Path == path })
	d.mu.Unlock()
	if !listed {
		return 409, "gone", "请重新检查"
	}
	if _, err := os.Lstat(path); err != nil {
		return 404, "absent", "已经不在了"
	}
	if showFile(path) != nil {
		return 500, "reveal", "无法打开资源管理器"
	}
	return 0, "", ""
}

func (d *deep) stop() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.view.Status == "reading" {
		d.cancel()
		d.serial++ // what still comes from it is not wanted
		d.view = deepView{Status: "idle"}
	}
}

func (d *deep) clean(id string, picks []dupes.Pick) (int, string, string) {
	o, err := dupes.Settings()
	if err != nil {
		return 500, "config", "配置不可读"
	}
	resume, ok := d.other.yield()
	if !ok {
		return 409, "busy", "正在检查，请等它完成"
	}
	defer resume()
	a := d.a
	a.mu.Lock()
	defer a.mu.Unlock()
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.view.Status != "done" || a.check != nil || a.scanning != nil || a.scan["status"] == "running" || a.run["status"] == "running" || a.up != nil && (a.up.switching.Load() || a.up.exiting) {
		return 409, "busy", "正在扫描或清理，请等它完成"
	}
	if id != d.view.ID || d.report == nil {
		return 409, "gone", "请重新检查"
	}
	if len(picks) == 0 {
		return 400, "empty", "没有选中任何一项"
	}
	if err := d.report.Check(picks); err != nil {
		return 409, "gone", err.Error()
	}
	for _, p := range picks {
		if slices.ContainsFunc(d.view.Units, func(u deepUnit) bool { return u.ID == p.ID && u.Gone != "" }) {
			return 409, "gone", "已经清理过了"
		}
	}
	release, err := clean.Lock(o.Paths)
	if err != nil {
		return 409, "busy", "正在扫描或清理，请等它完成"
	}
	d.view.Status, d.view.Run = "cleaning", &deepRun{Total: len(picks)}
	a.cleaning.Store(true)
	report := d.report
	go func() {
		// The lock goes last: the next clean-up sets the flag again.
		defer release()
		defer a.cleaning.Store(false)
		var went, stays []string
		err := empty(report, o, picks, func(u *dupes.Unit, side string, res *safety.Result) {
			d.mu.Lock()
			defer d.mu.Unlock()
			path := u.Path
			if side == "keep" {
				path = u.Keep
			}
			d.view.Run.Current = path
			if res == nil {
				return
			}
			i := slices.IndexFunc(d.view.Units, func(v deepUnit) bool { return v.ID == u.ID })
			if d.view.Units[i].note(d.view.Run, side, *res) {
				if went = append(went, path); side == "keep" {
					stays = append(stays, u.Path)
				} else if u.Keep != "" {
					stays = append(stays, u.Keep)
				}
			}
		})
		// The history on the page has a new entry.
		a.mu.Lock()
		a.rev++
		a.mu.Unlock()
		if len(went) > 0 {
			d.other.forget(went, stays)
		}
		d.mu.Lock()
		defer d.mu.Unlock()
		d.view.Status, d.view.Run.Current = "done", ""
		if err != nil {
			d.view.Status, d.view.Error = "error", "清理中途停止: "+err.Error()
		}
	}()
	return 0, "", ""
}

// empty moves what was picked to the recycle bin.
func empty(r *dupes.Report, o dupes.Options, picks []dupes.Pick, step func(*dupes.Unit, string, *safety.Result)) (err error) {
	defer leftover.Caught(&err)
	_, err = r.Clean(context.Background(), rand.Text(), o, picks, step)
	return err
}
