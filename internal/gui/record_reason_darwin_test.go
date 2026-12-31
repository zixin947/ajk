package gui

import (
	"github.com/zixin947/ajk/internal/scan"
	"testing"
)

func TestRecordLossReason(t *testing.T) {
	before := scan.Item{Kind: scan.Dependency, DefaultSelected: true, Restore: "locked", ProjectActivity: "2026-01-01T00:00:00Z"}
	now := before
	now.DefaultSelected = false
	now.NoRecord = true
	if got := reason(before, now); got != "没有 Agent 使用记录了" {
		t.Error(got)
	}
}
