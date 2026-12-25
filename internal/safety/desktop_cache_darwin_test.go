package safety

import "testing"

func TestDesktopOwners(t *testing.T) {
	for _, app := range []string{"Claude", "Codex", "Cursor"} {
		for _, line := range []string{app, app + " Helper (GPU)", "/Applications/" + app + ".app/Contents/MacOS/" + app} {
			if !matchesProcess(line, app) {
				t.Fatal(line)
			}
		}
		if matchesProcess("unrelated", app) {
			t.Fatal(app)
		}
	}
}
