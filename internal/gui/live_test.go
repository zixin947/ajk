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
	a.run = object{"status": "running", "items": []object{}}
	for n := range 15 {
		a.run["items"] = append(a.run["items"].([]object), object{"kind": "build", "id": fmt.Sprint(n), "bytes": n, "error": "x", "skipped": n == 14})
	}
	_, p := post(t, a, "/api/progress", nil)
	recent := p["run"].(object)["recent"].([]any)
	if len(recent) != 12 || recent[11].(object)["skipped"] != true || recent[0].(object)["skipped"] != false || recent[0].(object)["seq"] != float64(4) || recent[11].(object)["id"] != "14" || recent[11].(object)["bytes"] != float64(14) || recent[11].(object)["error"] != "x" || recent[11].(object)["kind"] != "build" {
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
