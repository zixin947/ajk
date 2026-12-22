package scan

import (
	"github.com/zixin947/ajk/internal/agent"
	"github.com/zixin947/ajk/internal/appdir"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func init() { agent.Register(agent.Plugin{ID: "test", BranchPrefix: "test/"}) }
func TestSquashBranch(t *testing.T) {
	h, _ := filepath.EvalSymlinks(sandbox(t))
	g := func(args ...string) string {
		cmd := exec.Command("git", append([]string{"-C", h, "-c", "user.name=Test", "-c", "user.email=test@example.org"}, args...)...)
		for _, v := range os.Environ() {
			if !strings.HasPrefix(strings.ToUpper(v), "GIT_") {
				cmd.Env = append(cmd.Env, v)
			}
		}
		cmd.Env = append(cmd.Env, "GIT_AUTHOR_DATE=2001-01-01T00:00:00Z", "GIT_COMMITTER_DATE=2001-01-01T00:00:00Z", "GIT_CONFIG_GLOBAL="+os.DevNull)
		b, e := cmd.CombinedOutput()
		if e != nil {
			t.Fatal(e, string(b))
		}
		return strings.TrimSpace(string(b))
	}
	g("init", "-b", "main")
	g("commit", "--allow-empty", "-m", "base")
	g("switch", "-c", "test/topic")
	for _, n := range []string{"a", "b"} {
		write(t, filepath.Join(h, n), n)
		g("add", n)
		g("commit", "-m", n)
	}
	g("switch", "main")
	if m, _ := merged(t.Context(), h, g("rev-parse", "test/topic")); m != "no" {
		t.Error(m)
	}
	g("merge", "--squash", "test/topic")
	write(t, filepath.Join(h, "other"), "other")
	g("add", "other")
	g("commit", "-m", "merged")
	raw := strings.Replace(g("cat-file", "commit", "HEAD"), "\n\n", "\ngpgsig -----BEGIN PGP SIGNATURE-----\n Zm9v\n -----END PGP SIGNATURE-----\n\n", 1)
	write(t, filepath.Join(h, "signed"), raw+"\n")
	g("update-ref", "refs/heads/main", g("hash-object", "-w", "-t", "commit", "signed"))
	write(t, filepath.Join(h, "probe"), "#!/bin/sh\ntouch invoked\n")
	if err := os.Chmod(filepath.Join(h, "probe"), 0700); err != nil {
		t.Fatal(err)
	}
	g("config", "log.showSignature", "true")
	g("config", "gpg.program", "./probe")
	t.Cleanup(func() {
		if _, e := os.Stat(filepath.Join(h, "invoked")); !os.IsNotExist(e) {
			t.Error("external verifier invoked")
		}
	})
	s := newScanner()
	s.plugins = []agent.Plugin{{ID: "test", BranchPrefix: "test/"}}
	got := s.oldBranches(t.Context(), h, appdir.Config{})
	if len(got) != 1 || got[0].Merged != "yes" {
		t.Fatal(got)
	}
	b := got[0]
	g("branch", "-f", b.Name, "main")
	if b.Delete(t.Context(), appdir.Config{}) == nil {
		t.Fatal("changed")
	}
	g("branch", "-f", b.Name, b.Head)
	if e := b.Delete(t.Context(), appdir.Config{}); e != nil {
		t.Fatal(e)
	}
	if e := RestoreBranch(h, b.Name, b.Head); e != nil {
		t.Fatal(e)
	}
	if RestoreBranch(h, b.Name, b.Head) == nil {
		t.Fatal("overwritten")
	}
}
