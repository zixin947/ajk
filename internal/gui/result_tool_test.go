package gui

import (
	"encoding/json"
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/clean"
	"github.com/zixin947/ajk/internal/history"
	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"path/filepath"
	"testing"
)

func TestResultTool(t *testing.T) {
	h := testenv.Home(t)
	paths, e := appdir.Resolve()
	if e != nil {
		t.Fatal(e)
	}
	a := &api{run: object{"items": []object{}}}
	p := &clean.Plan{Summary: history.Summary{RunID: "test"}, Items: []clean.Choice{{Selected: true, Item: scan.Item{ID: "demo", Tool: "npx", Kind: scan.ToolCache, Path: filepath.Join(h, "fake"), DeleteMode: scan.OwnerCommand, Protected: "不可用"}}}}
	a.execute(paths, safety.Policy{Home: h}, p)
	rows := a.run["items"].([]object)
	if len(rows) != 1 || rows[0]["tool"] != "npx" || rows[0]["rowId"] != "demo" || rows[0]["deleteMode"] != scan.OwnerCommand || a.run["trashBytes"] != int64(0) {
		t.Error(rows)
	}
	events, e := history.Detail(paths.HistoryFile(), "test")
	if e != nil || len(events) != 1 {
		t.Fatal(events, e)
	}
	data, _ := json.Marshal(events[0])
	var obj object
	json.Unmarshal(data, &obj)
	if obj["tool"] != "npx" {
		t.Error(obj)
	}
	if json.Unmarshal([]byte(`{"type":"item","path":"old"}`), &history.Event{}) != nil {
		t.Fatal("legacy")
	}
}
