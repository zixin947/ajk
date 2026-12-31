package safety

import (
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
)

func TestLinkedOutside(t *testing.T) {
	h, e := filepath.EvalSymlinks(testenv.Home(t))
	must(t, e)
	repo := filepath.Join(h, "code")
	tree := filepath.Join(h, "else", "wt")
	git := func(args ...string) {
		cmd := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=test", "-c", "user.email=test@example.com"}, args...)...)
		must(t, cmd.Run())
	}
	must(t, os.Mkdir(repo, 0700))
	git("init", "-b", "main")
	must(t, os.WriteFile(filepath.Join(repo, "package.json"), []byte("{}"), 0600))
	git("add", ".")
	git("commit", "-m", "base")
	git("worktree", "add", "--detach", tree)
	must(t, os.Mkdir(filepath.Join(tree, "dist"), 0700))
	run := func() scan.Result { return scan.Run(h, appdir.Config{}, []string{repo}) }
	r := run()
	if len(r.Items) != 2 || r.Items[0].Kind != scan.Worktree || r.Items[0].DefaultSelected {
		t.Fatal(r)
	}
	roots := make([]string, len(r.Roots), len(r.Roots)+1)
	copy(roots, r.Roots)
	policy := Policy{h, roots}
	var wg sync.WaitGroup
	for n := range 40 {
		wg.Go(func() {
			if err := policy.validateItem(r.Items[n%2]); (err != nil) != (r.Items[n%2].Kind == scan.Worktree) {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if roots[:cap(roots)][len(roots)] != "" {
		t.Fatal("shared backing array changed")
	}
	for _, v := range r.Items {
		if v.Kind == scan.Worktree {
			if e := policy.validateItem(v); e == nil || e.Error() != "不在 AJK 扫描的文件夹里" {
				t.Fatal(e)
			}
		} else {
			must(t, policy.validateItem(v))
		}
	}
	must(t, os.WriteFile(filepath.Join(repo, ".git/worktrees/wt/gitdir"), []byte(repo+"/.git"), 0600))
	if len(run().Items) != 0 || policy.validateItem(r.Items[1]) == nil {
		t.Fatal("accepted broken registration")
	}
}
