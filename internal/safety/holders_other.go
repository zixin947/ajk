//go:build !darwin

package safety

import (
	"context"
	"github.com/zixin947/ajk/internal/scan"
)

func snapshotPaths(ctx context.Context, _ map[string][]int, _ map[int]string) (map[string]bool, int, error) {
	return openPaths(ctx)
}
func (*Inspector) Attach(*scan.Item)    {}
func (*Inspector) Occupied(string) bool { return false }

type holderCache struct{}
