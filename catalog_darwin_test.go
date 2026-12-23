package main

import (
	"encoding/json"
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrivateCatalog(t *testing.T) {
	h, e := filepath.EvalSymlinks(testenv.Home(t))
	if e != nil {
		t.Fatal(e)
	}
	put := func(n, s string) {
		p := filepath.Join(h, n)
		if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(p, []byte(s), 0600); e != nil {
			t.Fatal(e)
		}
	}
	for _, d := range []string{".hermes", ".openclaw", ".dsh", "external"} {
		put(d+"/package.json", "{}")
		put(d+"/node_modules/x", "x")
		put(".cursor/chats/test/"+d+"/meta.json", `{"cwd":"`+filepath.Join(h, d)+`","message":"never-persist"}`)
	}
	r := scan.Run(h, appdir.Config{}, nil)
	seen := 0
	for _, i := range r.Items {
		if scan.IsRecord(i) {
			if i.DeleteMode != scan.ReportOnly || i.DefaultSelected {
				t.Fatal(i)
			}
			continue
		}
		if i.Path != filepath.Join(h, "external/node_modules") {
			t.Fatal(i)
		}
		seen++
	}
	b, _ := json.Marshal(r)
	if seen != 1 || strings.Contains(string(b), "never-persist") {
		t.Fatal("discovery or privacy failure")
	}
}
