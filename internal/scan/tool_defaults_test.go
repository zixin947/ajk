package scan

import "testing"

func TestToolDefaults(t *testing.T) {
	for _, os := range []string{"darwin", "linux", "windows"} {
		for _, tool := range []string{"bun", "npm", "npx", "pnpm-v10", "yarn", "pip", "go", "go-mod", "uv", "cargo-checkouts", "cargo-registry-src", "cargo-registry-cache", "xcode-derived"} {
			i := Item{Kind: ToolCache, Tool: tool, Rebuildable: true, DeleteMode: OwnerCommand, Size: Size{Status: "complete"}}
			if i.DirectCleanup() {
				i.DeleteMode = Permanent
			}
			if i.interactiveCache(os) != (os == "darwin") {
				t.Error(os, tool)
			}
			if i.interactiveCache(os) && (Item{Tool: "bun", BunLinked: true, Kind: ToolCache, Rebuildable: true, Size: i.Size, DeleteMode: OwnerCommand}).interactiveCache(os) {
				t.Fatal("a linked Bun cache needs explicit confirmation")
			}
			for _, reason := range []string{"找不到所属工具", "正在运行", "最近七天仍有使用或时间未知"} {
				blocked := i
				blocked.Protected = reason
				if blocked.interactiveCache(os) {
					t.Error(os, tool, reason)
				}
			}
			i.Size.Status = "partial"
			if i.interactiveCache(os) {
				t.Error(os, tool, "partial")
			}
		}
		for _, tool := range []string{"brew", "gradle", "playwright"} {
			i := Item{Kind: ToolCache, Tool: tool, Rebuildable: true, DeleteMode: ReportOnly, Size: Size{Status: "complete"}}
			if i.interactiveCache(os) {
				t.Error(os, tool)
			}
		}
	}
}
