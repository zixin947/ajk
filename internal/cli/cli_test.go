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

func TestLoopbackAddress(t *testing.T) {
	testenv.Home(t)
	for _, addr := range []string{"0.0.0.0:8080", "[::]:8080", "192.168.0.100:8080", ":8080", "example.org:8080", "[::ffff:127.0.0.1]:8080"} {
		var output strings.Builder
		if code := run("dev", []string{"web", "--addr", addr}, &output, &output); code != 2 || !strings.Contains(output.String(), "loopback") {
			t.Errorf("%s: %d %s", addr, code, output.String())
		}
	}
	for addr, want := range map[string]string{"localhost:0": "127.0.0.1:0", "127.0.0.1:80": "127.0.0.1:80", "127.1.2.3:80": "127.1.2.3:80", "[::1]:80": "[::1]:80"} {
		if got, err := loopbackAddress(addr); err != nil || got != want {
			t.Errorf("%s: %s %v", addr, got, err)
		}
	}
}
