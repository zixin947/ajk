package clean

import (
	"github.com/zixin947/ajk/internal/scan"
	"path/filepath"
	"testing"
)

func TestBinBeforeObj(t *testing.T) {
	p := Plan{}
	for _, name := range []string{"a/obj", "b/obj", "a/bin"} {
		p.Items = append(p.Items, Choice{Item: scan.Item{Kind: scan.Build, Path: filepath.FromSlash(name)}})
	}
	p.orderOutputs()
	for n, name := range []string{"a/bin", "b/obj", "a/obj"} {
		if p.Items[n].Path != filepath.FromSlash(name) {
			t.Fatal(p.Items)
		}
	}
}
