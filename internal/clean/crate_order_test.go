package clean

import (
	"github.com/zixin947/ajk/internal/scan"
	"testing"
)

func TestCargoOrder(t *testing.T) {
	p := Plan{Items: []Choice{{Item: scan.Item{Tool: "cargo-registry-cache"}, Selected: true}, {Item: scan.Item{Tool: "cargo-registry-src"}, Selected: true}}}
	p.orderOutputs()
	if p.Items[0].Tool != "cargo-registry-src" {
		t.Fatal("must preserve archive until source verified")
	}
}
