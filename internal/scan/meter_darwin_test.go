package scan

import (
	"os"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/testenv"
)

func TestMeasurementFailureClass(t *testing.T) {
	h := testenv.Home(t)
	original, limit := readFolder, measureLimit
	defer func() { readFolder, measureLimit = original, limit }()
	for _, code := range []string{"denied", "limit"} {
		readFolder = func(string) ([]os.DirEntry, error) { return nil, os.ErrPermission }
		if code == "limit" {
			measureLimit = -time.Second
		}
		r := Result{Items: []Item{{ID: "i", Kind: AgentStorage, Agent: "codex", StorageKind: "other", Path: h}}}
		r.Meter.put("i", Source{Location: h})
		measure(&r, func(int) {})
		found := false
		for v := range r.Occupancy {
			found = true
			if v.Status != "unknown" || v.Code != code || v.Files != 0 || v.Bytes != 0 {
				t.Errorf("want %s: %+v", code, v)
			}
		}
		if !found {
			t.Fatal("missing affected source")
		}
	}
}

func TestRecordBeforeDirectory(t *testing.T) {
	h := testenv.Home(t)
	path := h + "/event"
	if err := os.WriteFile(path, []byte("abc"), 0600); err != nil {
		t.Fatal(err)
	}
	r := Result{Items: []Item{{Agent: "a", Path: path, Kind: AgentSession, ID: "file"}, {Agent: "a", Path: h, Kind: AgentStorage, StorageKind: "other", ID: "parent"}}}
	r.Meter.put("file", Source{File: true, Location: h})
	r.Meter.put("parent", Source{Location: h})
	measure(&r, func(int) {})
	var n int64
	for c := range r.Occupancy {
		n += c.Bytes
	}
	if n != 3 || r.TotalBytes != 3 || r.Items[1].Size.Bytes != 3 {
		t.Fatalf("listed %d, total %d", n, r.TotalBytes)
	}
}
