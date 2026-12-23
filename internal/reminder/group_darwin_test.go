package reminder

import (
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLooseAuto(t *testing.T) {
	h := testenv.Home(t)
	d := filepath.Join(h, "code/demo")
	old := time.Now().Add(-720 * time.Hour)
	for _, n := range []string{"web/node_modules", "web/package.json", "README", "api/main.py"} {
		p := filepath.Join(d, n)
		if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
			t.Fatal(e)
		}
		if n == "web/node_modules" {
			if e := os.Mkdir(p, 0700); e != nil {
				t.Fatal(e)
			}
		} else if e := os.WriteFile(p, nil, 0600); e != nil {
			t.Fatal(e)
		}
		if n != "api/main.py" {
			if e := os.Chtimes(p, old, old); e != nil {
				t.Fatal(e)
			}
		}
	}
	r := scan.Run(h, appdir.Config{}, nil)
	if len(r.Items) != 1 || eligible(r.Items[0], time.Now(), 14) || r.Items[0].DefaultSelected {
		t.Fatal(r.Items)
	}
}
