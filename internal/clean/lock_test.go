package clean

import (
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/testenv"
	"os"
	"os/exec"
	"testing"
)

func TestCrossProcessLock(t *testing.T) {
	if p := os.Getenv("AJK_TEST_LOCK"); p != "" {
		if unlock, e := Lock(appdir.Paths{State: p}); e == nil {
			unlock()
			t.Fatal("overlap")
		}
		return
	}
	h := testenv.Home(t)
	p := appdir.Paths{State: h}
	unlock, e := Lock(p)
	if e != nil {
		t.Fatal(e)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestCrossProcessLock$")
	cmd.Env = append(os.Environ(), "AJK_TEST_LOCK="+h)
	b, e := cmd.CombinedOutput()
	unlock()
	if e != nil {
		t.Fatal(e, string(b))
	}
	unlock, e = Lock(p)
	if e != nil {
		t.Fatal(e)
	}
	unlock()
}
