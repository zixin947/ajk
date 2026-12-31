package gui

import (
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"os"
	"path/filepath"
	"testing"
)

func TestSessionFolderOnlyReveals(t *testing.T) {
	h := testenv.Home(t)
	path := filepath.Join(h, ".pi/agent/sessions")
	if e := os.MkdirAll(path, 0700); e != nil {
		t.Fatal(e)
	}
	a := scanned(h)
	a.scannedAt = now()
	a.result.Items = []scan.Item{{ID: "record", Kind: scan.AgentSession, Agent: "pi", Path: filepath.Join(path, "demo/event.jsonl"), Size: scan.Size{Bytes: 3, Status: "complete"}, DeleteMode: scan.ReportOnly}}
	a.result.Meter.Sources = map[string]scan.Source{"record": {Bytes: 3, Files: 1, File: true, Location: path}}
	u := compact(t, a)
	status, p := post(t, a, "/api/usage/locations", object{"scanId": a.scanID, "usageId": u["usageId"], "agent": "pi"})
	if status != 200 {
		t.Fatal(p)
	}
	row := p["rows"].([]any)[0].(object)
	id, ok := row["revealId"].(string)
	if !ok || id == "" || id == "record" || row["cacheItemId"] != nil {
		t.Fatal(row)
	}
	before := showFile
	defer func() { showFile = before }()
	got := ""
	showFile = func(p string) error { got = p; return nil }
	status, _ = post(t, a, "/api/reveal", object{"id": id})
	if status != 200 || got != path {
		t.Fatal(status, got)
	}
	if status, v := post(t, a, "/api/plan", object{"scanId": a.scanID, "ids": []string{id}}); status == 200 && v["planned"] != float64(0) {
		t.Fatal("authorized location", v)
	}
	got = ""
	if status, _ := post(t, a, "/api/reveal", object{"id": path}); status != 404 || got != "" {
		t.Fatal("path injection", status, got)
	}
}
