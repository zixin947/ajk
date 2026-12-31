package cli

import (
	"github.com/zixin947/ajk/internal/scan"
	"strings"
	"testing"
)

func TestTempConfirmModes(t *testing.T) {
	p := plan{Items: []choice{{Selected: true, Item: scan.Item{Kind: scan.Build, StorageKind: "agent-temp", TempKind: "remainder", Notice: "含应用或浏览器资料", DeleteMode: scan.Trash, Size: scan.Size{Bytes: 60}}}, {Selected: true, Item: scan.Item{Kind: scan.Build, DeleteMode: scan.Permanent, Size: scan.Size{Bytes: 70}}}}}
	var out strings.Builder
	if !confirm(&p, strings.NewReader("\nyes\n"), &out, true) {
		t.Fatal(out.String())
	}
	for _, s := range []string{"含应用或浏览器资料", "永久删除 " + formatSize(70), "移入废纸篓 " + formatSize(60)} {
		if !strings.Contains(out.String(), s) {
			t.Fatal(out.String())
		}
	}
}
