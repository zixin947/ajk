package safety

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestHolderPrivacy(t *testing.T) {
	for _, tc := range []struct{ exe, script, why string }{
		{"/bin/zsh", "", "terminal"}, {"/usr/libexec/foo", "", "system"}, {"/Applications/Visual Studio Code.app/Contents/Frameworks/Code Helper.app/Contents/MacOS/helper", "", "editor"}, {"/bin/node", "/cli/codex", "agent"}, {"/bin/codex-atelier", "", ""}, {"/bin/claude-notes", "", ""}, {"/bin/node", "/bin/vite", ""},
	} {
		h := describe(tc.exe, []string{tc.script, "--token=SECRET"}, "/bin")
		b, _ := json.Marshal(h)
		if h.Why != tc.why || strings.Contains(string(b), "SECRET") {
			t.Fatal(tc, h)
		}
	}
	if h := holder(os.Getpid(), "/"); h.Why != "self" || h.Started == "" {
		t.Fatal(h)
	}
}
func TestCurrentCommand(t *testing.T) {
	if commandInfo(os.Getpid(), "/").Name == "" {
		t.Fatal("unreadable")
	}
}

func TestNoArgumentDisclosure(t *testing.T) {
	for _, args := range [][]string{{"--token", "FAKE_SECRET"}, {"-e", "FAKE_SECRET"}, {"/tmp/vite.js", "--api-key=FAKE_SECRET"}, {"https://localhost/FAKE_SECRET"}} {
		b, _ := json.Marshal(describe("/bin/node", args, "/tmp"))
		if strings.Contains(string(b), "FAKE_SECRET") {
			t.Fatal("argument leak")
		}
	}
}
