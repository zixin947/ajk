package t3

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/zixin947/ajk/internal/testenv"
)

func TestMissingSQLite(t *testing.T) {
	home := testenv.Home(t)
	dir := filepath.Join(home, ".t3", "userdata")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "statev2.sqlite"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	if _, err := projects(t.Context(), home); err == nil {
		t.Fatal("expected warning")
	}
}
