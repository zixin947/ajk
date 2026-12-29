package scan

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestUsageAcrossSiblingFolders(t *testing.T) {
	root := t.TempDir()
	var blocks, bytes int64
	for n := 1; n <= 32; n++ {
		dir := filepath.Join(root, fmt.Sprint(n))
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(dir, "demo")
		if err := os.WriteFile(p, make([]byte, n), 0600); err != nil {
			t.Fatal(err)
		}
		nblocks, err := allocatedSize(p)
		if err != nil {
			t.Fatal(err)
		}
		blocks += nblocks
		bytes += int64(n)
	}
	r := Result{Items: []Item{{Path: root, Kind: AgentStorage, StorageKind: "output", Agent: "opencode"}}}
	measure(&r, func(int) {})
	item := r.Items[0]
	if item.Allocated == nil || *item.Allocated != blocks || item.Size.Bytes != bytes || len(item.Largest) != 3 || item.Largest[0].Bytes != 32 || item.Largest[2].Bytes != 30 {
		t.Fatal(item)
	}
}
