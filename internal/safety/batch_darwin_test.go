package safety

import (
	"testing"
	"time"
)

func TestDeletionSnapshotAge(t *testing.T) {
	p, item := fixture(t)
	b := p.NewBatch()
	stale := &Inspector{Policy: p, paths: map[string]bool{item.Path: true}}
	b.inspector = stale
	b.unchanged = func() bool { return true }
	b.started = time.Now()
	if got := b.occupancy(t.Context(), p); got != stale {
		t.Fatal("fresh snapshot discarded")
	}
	b.started = b.started.Add(-2 * time.Second)
	if got := b.occupancy(t.Context(), p); got == stale {
		t.Fatal("expired snapshot reused")
	}
}
