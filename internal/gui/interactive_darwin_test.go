package gui

import (
	"github.com/zixin947/ajk/internal/scan"
	"testing"
)

func TestReminderEstimateSeparatesInteractive(t *testing.T) {
	r := scan.Result{ReclaimableBytes: 600}
	for _, kind := range []scan.Kind{scan.Dependency, scan.Build, scan.Worktree, scan.AgentCache, scan.ToolCache, scan.TestOutput} {
		r.Items = append(r.Items, scan.Item{Kind: kind, Size: scan.Size{Bytes: 100, Status: "complete"}, DefaultSelected: true, NoRecord: kind == scan.Build})
	}
	if safeEstimate(r) != 200 {
		t.Fatal(safeEstimate(r))
	}
}
