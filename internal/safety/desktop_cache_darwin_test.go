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

func TestDirectToolProcesses(t *testing.T) {
	for _, line := range []string{"/bin/cargo", "rustc", "rust-analyzer", "cargo-fmt"} {
		if !matchesProcess(line, "Cargo") {
			t.Fatal(line)
		}
	}
	for _, line := range []string{"Xcode", "xcodebuild", "XCBBuildService"} {
		if !matchesProcess(line, "Xcode") {
			t.Fatal(line)
		}
	}
}
