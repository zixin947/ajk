package volume

import "testing"

func TestWindowsDrive(t *testing.T) {
	home := t.TempDir()
	d := Read(home)
	if d == nil || d.Name != Drive(home) || d.Total == 0 || d.Free > d.Total || d.Strain != Strain(d.Free, d.Total) {
		t.Fatal(d)
	}
	if lower := Read("c" + `:\not there`); lower != nil && lower.Name != "C:" {
		t.Fatal(lower)
	}
	for _, path := range []string{"", `\\server\share\x`, `relative\path`, `\\?\C:\x`} {
		if Read(path) != nil || Drive(path) != "" {
			t.Fatal(path)
		}
	}
}
