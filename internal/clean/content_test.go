package clean

import (
	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/scan"
	"testing"
)

func TestPartialCache(t *testing.T) {
	c := Choice{Item: scan.Item{Kind: scan.ToolCache, Size: scan.Size{Bytes: 10e9}}}
	if contentBytes(c, safety.Result{Bytes: 1e9}) != 1e9 {
		t.Fatal("counted retained cache")
	}
}
