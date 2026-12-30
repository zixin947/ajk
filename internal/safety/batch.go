package safety

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/zixin947/ajk/internal/scan"
)

// Batch belongs to one serial execution. Never seed it with a planning inspector.
type Batch struct {
	afterRemoval map[string]time.Time
	rename       func(*os.Root, string, string) error
	read         func(context.Context, Policy) *Inspector
	policy       Policy
	inspector    *Inspector
	started      time.Time
	supplement   func(context.Context, *Inspector) bool
}

func (p Policy) NewBatch() *Batch { return &Batch{policy: p, read: NewInspector} }

func (b *Batch) Delete(ctx context.Context, item scan.Item) Result {
	return b.DeleteRecorded(ctx, item, func(Result) error { return nil })
}

// DeleteRecorded stops before the first mutation if the journal cannot sync.
func (b *Batch) DeleteRecorded(ctx context.Context, item scan.Item, before func(Result) error) Result {
	if runtime.GOOS != "darwin" || item.DeleteMode != scan.Permanent || !item.Rebuildable || (!item.Kind.BuildLike() && item.Kind != scan.Dependency) {
		return b.policy.applyBatch(ctx, item, (*os.Root).RemoveAll, nil, before)
	}
	result := b.policy.applyBatch(ctx, item, (*os.Root).RemoveAll, b, before)
	if result.Error == "" && !result.Skipped {
		parent := filepath.Dir(item.Path)
		if f, e := os.Lstat(parent); e == nil && f.IsDir() {
			if b.afterRemoval == nil {
				b.afterRemoval = map[string]time.Time{}
			}
			b.afterRemoval[parent] = f.ModTime()
		}
	}
	return result
}

func (b *Batch) expired() bool {
	return b != nil && time.Since(b.started) >= 2*time.Second
}

func (b *Batch) occupancy(ctx context.Context, p Policy) (*Inspector, bool) {
	if b == nil {
		return NewInspector(ctx, p), false
	}
	if b.inspector == nil || b.inspector.Incomplete() || b.expired() || !b.supplement(ctx, b.inspector) {
		b.supplement = processGuard()
		b.started = time.Now()
		b.inspector = b.read(ctx, p)
		return b.inspector, false
	}
	return b.inspector, true
}
