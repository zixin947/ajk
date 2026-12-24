package scan

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestMacEnvironments(t *testing.T) {
	for _, name := range []string{"venv", "env", "virtualenv", ".venv-py3", "venv310", ".venv"} {
		h := sandbox(t)
		d := filepath.Join(h, name)
		write(t, filepath.Join(d, "pyvenv.cfg"), "")
		if len(scanRoot(h).Items) != 0 {
			t.Error("incomplete", name)
		}
		for _, n := range []string{"bin/activate", "bin/python", "src/mine"} {
			write(t, filepath.Join(d, n), "")
		}
		r := scanRoot(h)
		if len(r.Items) != 1 || !strings.Contains(r.Items[0].Protected, "src") {
			t.Error(name)
		}
	}
}
