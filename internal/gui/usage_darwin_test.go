package gui

import (
	"encoding/json"
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"github.com/zixin947/ajk/internal/trend"
	"maps"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func compact(t *testing.T, a *api) object {
	t.Helper()
	code, v := post(t, a, "/api/state?usage=compact", nil)
	result, ok := v["result"].(object)
	if code != 200 || !ok || result["usage"] == nil {
		t.Fatalf("no compact result: %v", code)
	}
	for _, row := range result["items"].([]any) {
		if scan.IsRecord(scan.Item{Kind: scan.Kind(row.(object)["kind"].(string))}) {
			t.Fatal("detail leaked")
		}
	}
	return result["usage"].(object)
}
func TestUsageSnapshot(t *testing.T) {
	h := testenv.Home(t)
	a := scanned(h)
	a.scannedAt = now()
	a.result.Schema = 1
	a.result.Items = []scan.Item{{Kind: scan.AgentSession, Agent: "pi", ID: "only", Path: "/missing", Size: scan.Size{Bytes: 8, Status: "complete"}}}
	u := compact(t, a)
	if u["bytes"] != float64(8) || u["sessionFiles"] != float64(1) {
		t.Fatal(u)
	}
	_, state := post(t, a, "/api/state", nil)
	result := state["result"].(object)
	if result["usage"] != nil || len(result["items"].([]any)) != 1 {
		t.Fatal("legacy")
	}
	_, state = post(t, a, "/api/settings?usage=compact", object{"theme": "light"})
	if state["result"].(object)["usage"].(object)["usageId"] != u["usageId"] {
		t.Fatal("id rotated on theme")
	}
	q := object{"scanId": a.scanID, "usageId": u["usageId"]}
	test := func(path string, fields object, want int, code string) {
		t.Helper()
		b := maps.Clone(q)
		maps.Copy(b, fields)
		status, r := post(t, a, "/api/usage/"+path, b)
		if status != want || code != "" && r["code"] != code {
			t.Fatal(status, r)
		}
	}
	a.scan["status"] = "running"
	rev := a.rev
	test("projects", nil, 200, "")
	test("files", object{"group": "unassigned"}, 200, "")
	test("files", object{"group": "project", "projectId": "invalid"}, 404, "usage_not_found")
	test("locations", object{"agent": "xx"}, 404, "usage_not_found")
	test("locations", object{"agent": "pi", "window": "all"}, 400, "usage_args")
	test("projects", object{"limit": "25"}, 400, "json")
	for _, b := range []object{{"offset": nil}, {"limit": 51}, {"limit": 0}, {"offset": 2147483648}, {"offset": -1}, {"window": "7"}, {"scanId": ""}, {"path": "/"}} {
		test("projects", b, 400, "usage_args")
	}
	test("files", object{"group": "shared", "window": "7d"}, 400, "usage_args")
	test("files", object{"group": "unassigned", "projectId": ""}, 400, "usage_args")
	test("projects", object{"usageId": "stale"}, 409, "usage_expired")
	if a.rev != rev {
		t.Fatal("changed rev")
	}
	a.cleaning.Store(true)
	test("projects", nil, 409, "busy")
	a.cleaning.Store(false)
	p, _ := appdir.Resolve()
	cfg, _ := p.ReadConfig()
	a.save(p, cfg)
	_, b := newHandler(a.opts)
	_, c := newHandler(a.opts)
	if !b.stale || compact(t, b)["usageId"] == compact(t, c)["usageId"] || compact(t, b)["bytes"] != float64(8) {
		t.Fatal("cached")
	}
	body, _ := os.ReadFile(p.LastScan())
	var snap object
	json.Unmarshal(body, &snap)
	snap["Format"] = 2
	body, _ = json.Marshal(snap)
	os.WriteFile(p.LastScan(), body, 0600)
	_, old := newHandler(a.opts)
	if old.result != nil {
		t.Fatal("old format restored")
	}
	next := *a.result
	a.result = &next
	test("projects", nil, 409, "usage_expired")
	if compact(t, a)["usageId"] == u["usageId"] {
		t.Fatal("replacement")
	}
}
func TestUsageStrict(t *testing.T) {
	testenv.Home(t)
	h, a := newHandler(Options{})
	for _, body := range []string{"null", "[]", "{}{}", "{", "{\"x\":\"" + strings.Repeat("x", 1<<20) + "\"}"} {
		r := httptest.NewRequest("POST", "http://localhost/api/usage/projects", strings.NewReader(body))
		r.Header.Set("Origin", "http://localhost")
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-AJK-Token", a.token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 400 || !strings.Contains(w.Body.String(), "\"json\"") {
			t.Fatal(w.Code, w.Body)
		}
	}
}
func TestUsageWindows(t *testing.T) {
	a := scanned(testenv.Home(t))
	now := time.Now().UTC().Truncate(time.Second)
	a.scannedAt = now.Format(time.RFC3339)
	a.result.Items = nil
	for j, d := range []int{0, 7, 30, 31, -1, 99} {
		at := now.Add(-time.Duration(d) * 24 * time.Hour)
		if d == 99 {
			at = time.Time{}
		}
		a.result.Items = append(a.result.Items, scan.Item{Kind: scan.AgentSession, Agent: "pi", ID: string(rune('A' + j)), Path: "/" + string(rune('a'+j)), Project: scan.Project{Root: "/p"}, Size: scan.Size{Bytes: 1, Status: "complete"}, LastActivity: at})
	}
	u := compact(t, a)
	for k, n := range map[string]int{"7d": 2, "30d": 3, "all": 6} {
		q := object{"scanId": a.scanID, "usageId": u["usageId"], "window": k}
		_, page := post(t, a, "/api/usage/projects", q)
		sum := page["summary"].(object)
		if sum["files"] != float64(n) || sum["undatedFiles"] != float64(2) {
			t.Fatal(page)
		}
		q["projectId"] = page["rows"].([]any)[0].(object)["projectId"]
		q["group"] = "project"
		q["limit"] = 1
		_, files := post(t, a, "/api/usage/files", q)
		if files["total"] != float64(n) || files["nextOffset"] != float64(1) {
			t.Fatal(files)
		}
	}
}

func TestBlobStaleCannotAuthorize(t *testing.T) {
	home := testenv.Home(t)
	p, _ := appdir.Resolve()
	cfg, _ := p.ReadConfig()
	a := scanned(home)
	a.result.Schema = 1
	a.scannedAt = now()
	a.result.Items = []scan.Item{{ID: "x", Kind: scan.AgentCache, Agent: "cursor", StorageKind: "blob", BlobState: "ready", Path: home + "/example", DeleteMode: scan.Permanent, Rebuildable: true, Size: scan.Size{Status: "complete", Bytes: 1}}}
	a.save(p, cfg)
	_, b := newHandler(a.opts)
	i := b.result.Items[0]
	if i.DeleteMode != scan.ReportOnly || i.BlobState != "unknown" || i.Rebuildable {
		t.Fatal("cached authority")
	}
	if status, _ := post(t, b, "/api/plan", object{"scanId": "cached", "ids": []string{"x"}}); status == 200 {
		t.Fatal("authorized")
	}
	a.settled("/api/protect", request{Action: "add"}, appdir.Config{Protect: appdir.Protection{Paths: []string{home}}})
	if i := a.result.Items[0]; i.BlobState != "protected" || i.DeleteMode != scan.ReportOnly {
		t.Fatal(i)
	}
}

func TestBlobRemaining(t *testing.T) {
	a := scanned(testenv.Home(t))
	a.scannedAt = now()
	old := scan.Item{Kind: scan.AgentCache, Agent: "cursor", StorageKind: "blob", ID: "id", Path: "/root/blob_storage", BlobState: "ready", Size: scan.Size{Status: "complete", Bytes: 20}}
	a.result.Items = []scan.Item{old}
	u := compact(t, a)
	if u["bytes"] != float64(20) {
		t.Fatal(u)
	}
	var remaining scan.Result
	old.Size.Bytes = 11
	remaining.Items = []scan.Item{old}
	a.replaceCursorBlob(remaining)
	after := compact(t, a)
	if after["usageId"] == u["usageId"] || after["bytes"] != float64(11) || a.result.TotalBytes != 11 {
		t.Fatal(after)
	}
	a.replaceCursorBlob(scan.Result{})
	if compact(t, a)["bytes"] != float64(0) || a.result.TotalBytes != 0 {
		t.Fatal("double debit")
	}
}

func TestUsageCachedBaselineIsNotNewGrowth(t *testing.T) {
	home := testenv.Home(t)
	paths, e := appdir.Resolve()
	if e != nil {
		t.Fatal(e)
	}
	cfg, _ := paths.ReadConfig()
	a := scanned(home)
	a.scannedAt = now()
	a.result.Schema = 1
	a.result.Items = []scan.Item{{Kind: scan.AgentSession, ID: "s", Path: home + "/file", Agent: "pi", Size: scan.Size{Bytes: 5, Status: "complete"}}}
	a.trend = trend.Record(paths, *a.result, time.Now().Add(-time.Hour), true)
	a.save(paths, cfg)
	_, b := newHandler(a.opts)
	if b.trend != nil && len(b.trend.Agents) != 0 {
		t.Fatal("invented growth", b.trend.Agents)
	}
}

func TestLargestAfterRestart(t *testing.T) {
	h := testenv.Home(t)
	a := scanned(h)
	a.scannedAt = now()
	r := &scan.Result{Schema: 1}
	for n, name := range []string{"a", "b", "c", "d"} {
		path := h + "/logs/" + name
		r.Items = append(r.Items, scan.Item{Agent: "pi", Kind: scan.AgentLog, ID: name, Path: path, Size: scan.Size{Status: "complete", Bytes: 9}, Largest: scan.Largest{{Path: path, Bytes: int64(n + 1), RevealID: "old"}}})
	}
	a.result = r
	p, err := appdir.Resolve()
	mustV(t, err)
	cfg, err := p.ReadConfig()
	mustV(t, err)
	a.save(p, cfg)
	_, b := newHandler(a.opts)
	if !b.stale || len(b.result.Items[0].Largest) != 0 {
		t.Fatal("unbounded snapshot")
	}
	x := b.usageIndex()
	files := x.Summary.Agents[0].Kinds[0].Largest
	if len(files) != 3 || files[0].Path != h+"/logs/d" || files[0].RevealID == "old" || x.RevealFolder(files[0].RevealID) != files[0].Path {
		t.Fatal(files)
	}
	// A saved row can never add a reveal target outside its measured path.
	r.Items[3].Largest[0].Path = h + "/other"
	a.save(p, cfg)
	_, b = newHandler(a.opts)
	if len(b.result.Items[3].Largest) != 0 {
		t.Fatal("accepted forged location")
	}
}
