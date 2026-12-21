package agent

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/testenv"
)

func TestRecentSessions(t *testing.T) {
	home := testenv.Home(t)
	put := func(path, value string, seq int) {
		t.Helper()
		p := filepath.Join(home, path+".jsonl")
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
		stamp := time.Unix(1700000000+int64(seq)*60, 0)
		if err := os.Chtimes(p, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	decode := func(data []byte) (string, error) { return string(data), nil }
	put("sessions/2025/12/31/rollout-z", "old", 0)
	put("sessions/2026/01/01/rollout-a", "early", 1)
	put("sessions/2026/01/01/rollout-b", "latest", 2)
	got, err := sessions("sessions", "rollout-", 8, 1, decode)(t.Context(), home)
	if !slices.Equal(got, []string{"latest"}) || err == nil || !strings.Contains(err.Error(), "只读取了最近的 1 个会话") {
		t.Errorf("%v %v", got, err)
	}
	put("projects/a/z", "old", 0)
	put("projects/a/b", "second", 2)
	put("projects/a/c", "third", 1)
	put("projects/a/a", "latest", 3)
	put("projects/b/d", "other", 4)
	got, err = sessions("projects", "", 2, 10, decode)(t.Context(), home)
	if !slices.Equal(got, []string{"other", "latest", "second", "third"}) || err == nil || !strings.Contains(err.Error(), "最近的 3 个会话") {
		t.Errorf("%v %v", got, err)
	}
}
