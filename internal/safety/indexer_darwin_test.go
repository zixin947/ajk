package safety

import "testing"

func TestSystemReaders(t *testing.T) {
	for _, x := range []struct {
		exe, fd, a, kind string
		ignore           bool
	}{
		{"/System/Library/Storage", "12", "r", "DIR", true}, {"/System/Library/mdworker", "3", "r", "REG", true}, {"/tmp/mdworker", "3", "r", "REG", false}, {"", "3", "r", "DIR", false}, {"/System/Library/mds", "cwd", "r", "DIR", false}, {"/System/Library/mds", "3", "u", "DIR", false}, {"/System/Library/Storage", "5", "r", "REG", false},
	} {
		if systemReader(x.exe, x.fd, x.a, x.kind) != x.ignore {
			t.Fatal(x)
		}
	}
}
