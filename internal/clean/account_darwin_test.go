package clean

import (
	"github.com/zixin947/ajk/internal/history"
	"testing"
)

func TestAccountHistory(t *testing.T) {
	p, paths, policy := fixture(t)
	before := p.Items[0].Size.Estimate()
	checked(t, p.ExecuteLocked(t.Context(), paths, policy, func(Choice) {}))
	events, err := history.Detail(paths.HistoryFile(), "run")
	checked(t, err)
	if len(events) != 1 || events[0].PlannedBytes == nil || *events[0].PlannedBytes != before || events[0].Unestimated || events[0].Result == nil || events[0].Result.Error != "" || events[0].Result.Bytes != p.Bytes {
		t.Fatal(events)
	}
}
