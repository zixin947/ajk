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

func TestTempNodeBeforeArchives(t *testing.T) {
	p := Plan{Items: []Choice{
		{Selected: true, Item: scan.Item{Tool: "npm"}},
		{Selected: true, Item: scan.Item{TempKind: "npm-content", StorageKind: "agent-temp"}},
		{Selected: true, Item: scan.Item{TempKind: "node", StorageKind: "agent-temp", DeleteMode: scan.Permanent}},
	}}
	p.orderOutputs()
	if p.Items[0].TempKind != "node" || p.Items[1].Tool != "npm" || p.Items[2].TempKind != "npm-content" {
		t.Fatal("archive evidence would be lost")
	}
}
