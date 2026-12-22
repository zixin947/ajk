package safety

import (
	"github.com/zixin947/ajk/internal/scan"
	"path/filepath"
	"testing"
)

func TestTempInspectionReasons(t *testing.T) {
	home := t.TempDir()
	item := scan.Item{Kind: scan.AgentTemp, Agent: "claudecode", Path: filepath.Join(home, "project", "session"), Protected: "嵌套 Git 仓库"}
	i := Inspector{Policy: Policy{Home: home}, paths: map[string]bool{filepath.Join(home, ".claude", "projects", "project", "session.jsonl"): true}}
	if got := i.Inspect(t.Context(), item); got != item.Protected {
		t.Error(got)
	}
	item.Protected = ""
	if got := i.Inspect(t.Context(), item); got != "会话记录正被占用" {
		t.Error(got)
	}
}
