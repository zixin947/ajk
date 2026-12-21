package cli

import (
	"strings"
	"testing"

	"github.com/zixin947/ajk/internal/testenv"
)

func TestRun(t *testing.T) {
	testenv.Home(t)
	for _, tc := range []struct {
		args []string
		code int
		text string
	}{
		{nil, 0, "Usage:"},
		{[]string{"help"}, 0, "web"},
		{[]string{"version"}, 0, "v123"},
		{[]string{"web", "--help"}, 0, "-addr"},
		{[]string{"unknown"}, 2, "unknown command"},
	} {
		var output strings.Builder
		code := run("v123", tc.args, &output, &output)
		if code != tc.code || !strings.Contains(output.String(), tc.text) {
			t.Errorf("%v: %d %q", tc.args, code, output.String())
		}
	}
}
