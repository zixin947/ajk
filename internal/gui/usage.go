package gui

import (
	"io"
	"maps"
	"net/http"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/usage"
)

// The caller holds a.mu. Only a result replacement invalidates the index.
// No folder or record is opened while building or paging through this view.
func (a *api) usageIndex() *usage.Index {
	if a.result == nil {
		return nil
	}
	if a.indexOf != a.result {
		t, err := time.Parse(time.RFC3339, a.scannedAt)
		if err != nil {
			return nil
		}
		a.index = usage.New(a.result, a.scanID, t, true)
		a.indexOf = a.result
	}
	return a.index
}
func (a *api) compactResult(result object) {
	x := a.usageIndex()
	if x == nil {
		return
	}
	items := []*scan.Item{}
	rows, _ := scan.TempRows(a.result.Items)
	for n := range rows {
		i := &rows[n]
		if !scan.IsRecord(*i) {
			items = append(items, i)
		}
	}
	result["usage"] = x.Summary
	result["items"] = items
}

func (a *api) usagePage(w http.ResponseWriter, r *http.Request) {
	route := strings.TrimPrefix(r.URL.Path, "/api/usage/")
	if runtime.GOOS != "darwin" || route != "locations" && route != "projects" && route != "files" {
		problem(w, 404, "missing", "接口不存在")
		return
	}
	if r.Method != "POST" {
		problem(w, 405, "method", "请用 POST")
		return
	}
	b, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	q, code := usage.Parse(route, b)
	if e != nil || code == "json" {
		problem(w, 400, "json", "请求格式错误")
		return
	}
	if code != "" {
		problem(w, 400, code, "查询选项无效。")
		return
	}
	paths, e := appdir.Resolve()
	if e != nil {
		problem(w, 500, "paths", "目录不可用")
		return
	}
	cfg, e := paths.ReadConfig()
	if e != nil {
		problem(w, 500, "config", "配置不可读")
		return
	}
	a.mu.Lock()
	busy := a.cleaning.Load()
	expired := a.result == nil || a.scanID != q.ScanID || a.scopeKey != "" && scope(cfg) != a.scopeKey
	var x *usage.Index
	if !busy && !expired {
		x = a.usageIndex()
	}
	a.mu.Unlock()
	switch {
	case busy:
		problem(w, 409, "busy", "正在清理，请稍后再试。")
	case expired:
		problem(w, 409, usage.Expired, "扫描结果已更新，请重新展开。")
	case x == nil:
		problem(w, 500, "usage", "占用索引不可用。")
	default:
		if r.Context().Err() != nil {
			return
		}
		page, err := x.Read(route, q)
		switch err {
		case usage.Expired:
			problem(w, 409, err, "扫描结果已更新，请重新展开。")
		case usage.Missing:
			problem(w, 404, err, "找不到该项目或 Agent。")
		case "":
			reply(w, 200, page)
		default:
			problem(w, 400, usage.Args, "查询选项无效。")
		}
	}
}

// Called after the filesystem work finishes, under a.mu. Never mutate the
// meter backing a published result (queries can still be encoding pages).
func (a *api) replaceCursorBlob(r scan.Result) {
	next := *a.result
	isBlob := func(i scan.Item) bool { return i.Agent == "cursor" && i.StorageKind == "blob" }
	isGap := func(g scan.Gap) bool { return g.Agent == "cursor" && g.Kind == "blob" }
	next.Items = slices.DeleteFunc(slices.Clone(next.Items), isBlob)
	next.Meter.Gaps = slices.DeleteFunc(slices.Clone(next.Meter.Gaps), isGap)
	next.Meter.Sources = maps.Clone(next.Meter.Sources)
	if next.Meter.Sources == nil {
		next.Meter.Sources = map[string]scan.Source{}
	}
	for _, i := range r.Items {
		if isBlob(i) {
			next.Items = append(next.Items, i)
			if src, ok := r.Meter.Sources[i.ID]; ok {
				next.Meter.Sources[i.ID] = src
			}
		}
	}
	for _, g := range r.Meter.Gaps {
		if isGap(g) {
			next.Meter.Gaps = append(next.Meter.Gaps, g)
		}
	}
	next.Recount()
	a.result = &next
}
