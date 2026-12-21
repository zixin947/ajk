package agent

import (
	"testing"

	"github.com/zixin947/ajk/internal/testenv"
)

func TestDuplicate(t *testing.T) {
	testenv.Home(t)
	original := plugins
	defer func() { plugins = original }()
	Register(Plugin{ID: "test"})
	defer func() {
		if recover() == nil {
			t.Fatal("duplicate accepted")
		}
	}()
	Register(Plugin{ID: "test"})
}
