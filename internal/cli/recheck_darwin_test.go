package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInteractiveRecheckBeforeYes(t *testing.T) {
	f := setupClean(t)
	dir := f.add(".turbo", "app", true)
	var out bytes.Buffer
	input := beforeConfirm(func() {
		mustClean(t, os.WriteFile(filepath.Join(f.root, "package.json"), []byte("{}"), 0600))
	})
	if code := runClean([]string{"--root", f.root}, input, true, &out, &out); code != 0 || !strings.Contains(out.String(), "[x]") || !strings.Contains(out.String(), "项目有新活动") || strings.Contains(out.String(), "输入 yes") {
		t.Fatal(code, out.String())
	}
	f.exists(dir, true)
	f.exists(f.paths.HistoryFile(), false)
}
