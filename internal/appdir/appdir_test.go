package appdir

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/zixin947/ajk/internal/testenv"
)

func TestPaths(t *testing.T) {
	home := testenv.Home(t)
	dir := t.TempDir()
	check := func(base, config, cache, state string) {
		t.Helper()
		got, err := resolve(dir)
		want := Paths{filepath.Join(base, config), filepath.Join(base, cache), filepath.Join(base, state)}
		if err != nil || got != want {
			t.Fatalf("got %+v, %v; want %+v", got, err, want)
		}
	}
	check(home, "config/ajk", "cache/ajk", "state/ajk")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("XDG_CACHE_HOME", "relative")
	check(home, ".config/ajk", ".cache/ajk", ".local/state/ajk")
	if err := os.Mkdir(filepath.Join(dir, "data"), 0700); err != nil {
		t.Fatal(err)
	}
	check(dir, "data/config", "data/cache", "data/state")
}

func TestPortableMarker(t *testing.T) {
	testenv.Home(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".portable"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	got, err := resolve(dir)
	if err != nil || got != (Paths{filepath.Join(dir, "data", "config"), filepath.Join(dir, "data", "cache"), filepath.Join(dir, "data", "state")}) {
		t.Fatal(got, err)
	}
}

func TestPortableDataFile(t *testing.T) {
	testenv.Home(t)
	dir := t.TempDir()
	for _, name := range []string{"data", ".portable"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := resolve(dir); err == nil {
		t.Fatalf("accepted data file: %+v", got)
	}
}
