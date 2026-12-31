package gui

import (
	"fmt"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"testing"
)

func TestLiveProgress(t *testing.T) {
	h := testenv.Home(t)
	a := scanned(h)
	a.projects = []scan.LiveProject{{Items: 1}}
	a.scan["status"] = "running"
	a.run = object{"status": "running", "trashBytes": int64(42), "items": []object{}}
	for n := range 15 {
		a.run["items"] = append(a.run["items"].([]object), object{"kind": "build", "id": fmt.Sprint(n), "rowId": "group", "deleteMode": scan.Trash, "bytes": n, "error": "x", "skipped": n == 14})
	}
	_, p := post(t, a, "/api/progress", nil)
	recent := p["run"].(object)["recent"].([]any)
	if p["run"].(object)["trashBytes"] != float64(42) || len(recent) != 12 || recent[0].(object)["rowId"] != "group" || recent[0].(object)["deleteMode"] != "trash" || recent[11].(object)["skipped"] != true || recent[0].(object)["skipped"] != false || recent[0].(object)["seq"] != float64(4) || recent[11].(object)["id"] != "14" || recent[11].(object)["bytes"] != float64(14) || recent[11].(object)["error"] != "x" || recent[11].(object)["kind"] != "build" {
		t.Fatal(recent)
	}
	_, s := post(t, a, "/api/state", nil)
	if s["scan"].(object)["projects"] != nil || s["run"].(object)["recent"] != nil {
		t.Fatal(s)
	}
	if len(p["scan"].(object)["projects"].([]any)) != 1 {
		t.Fatal(p)
	}
}

func TestProgressRows(t *testing.T) {
	a := scan.Item{ID: "a", Path: "/tmp/demo/archive/a", TempKind: "uv-wheel", StorageKind: "agent-temp", DeleteMode: scan.Permanent}
	b := a
	b.ID = "b"
	b.Path = "/tmp/demo/archive/b"
	r := &scan.Result{Items: []scan.Item{a, b}}
	rows, _ := scan.TempRows(r.Items)
	ids := progressRows(r)
	if len(rows) != 1 || ids["a"] != rows[0].ID || ids["b"] != rows[0].ID {
		t.Fatal(ids)
	}
}
