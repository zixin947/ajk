package safety

import (
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestCacheSelection(t *testing.T) {
	h := testenv.Home(t)
	path := filepath.Join(h, ".npm")
	if runtime.GOOS == "windows" {
		path = filepath.Join(h, "AppData", "Local", "npm-cache")
	}
	path = filepath.Join(path, "_cacache")
	must(t, os.MkdirAll(path, 0700))
	old := time.Now().Add(-60 * 24 * time.Hour)
	must(t, os.Chtimes(path, old, old))
	r := scan.RunWithDiscovery(h, appdir.Config{}, nil, false)
	if len(r.Items) != 1 || r.Items[0].DefaultSelected || r.Items[0].DeleteMode != scan.OwnerCommand {
		t.Fatal(r)
	}
	item := r.Items[0]
	p := Policy{Home: h, Roots: r.Roots}
	item.DeleteMode = scan.Permanent
	if p.Delete(t.Context(), item).Error == "" {
		t.Fatal("allowed recursive deletion")
	}
	item.DeleteMode = scan.OwnerCommand
	item.Path = h
	if p.Delete(t.Context(), item).Error == "" {
		t.Fatal("allowed cache root override")
	}
}
