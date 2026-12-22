package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zixin947/ajk/internal/agent"
	"github.com/zixin947/ajk/internal/history"
	"github.com/zixin947/ajk/internal/scan"
)

func init() { agent.Register(agent.Plugin{ID: "fixture", HomeRelative: ".fixture/worktrees"}) }
func TestWorktreeSelection(t *testing.T) {
	f := setupClean(t)
	main, e := filepath.EvalSymlinks(f.root)
	mustClean(t, e)
	f.root = filepath.Join(filepath.Dir(main), ".fixture", "worktrees")
	wt := filepath.Join(f.root, "topic")
	git := func(args ...string) {
		cmd := exec.Command("git", append([]string{"-C", main, "-c", "user.name=Tester", "-c", "user.email=test@example.org"}, args...)...)
		for _, v := range os.Environ() {
			if !strings.HasPrefix(strings.ToUpper(v), "GIT_") {
				cmd.Env = append(cmd.Env, v)
			}
		}
		cmd.Env = append(cmd.Env, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull)
		if b, e := cmd.CombinedOutput(); e != nil {
			t.Fatalf("%v %s", e, b)
		}
	}
	git("init", "-b", "main")
	mustClean(t, os.WriteFile(filepath.Join(main, ".gitignore"), []byte("dist/\n"), 0600))
	git("add", ".")
	git("commit", "-m", "base")
	git("worktree", "add", "-b", "topic", wt)
	f.add(filepath.Join("topic", "dist"), "file", false)
	for _, flags := range [][]string{{"--safe", "--yes"}, {"--yes"}} {
		f.clean(0, "", flags...)
		f.exists(wt, true)
		f.exists(f.paths.HistoryFile(), false)
	}
	var p plan
	mustClean(t, json.Unmarshal([]byte(f.clean(0, "", "--dry-run", "--json")), &p))
	if len(p.Protected) > 0 && p.Protected[0].Protected == "占用状态未知" {
		t.Skip("strict process check unavailable")
	}
	if len(p.Items) != 2 || p.Items[0].Kind != scan.Worktree || p.Planned != 0 {
		t.Fatal(p)
	}
	var result plan
	mustClean(t, json.Unmarshal([]byte(f.clean(0, "", "--yes", "--json", "--id", p.Items[1].ID, "--id", p.Items[0].ID)), &result))
	if result.Planned != 1 || result.Success != 1 || result.Bytes != p.Items[0].Size.Bytes || result.Items[1].Included != "随 worktree 一起删除" {
		t.Fatal(result)
	}
	f.exists(wt, false)
	data, e := os.ReadFile(f.paths.HistoryFile())
	mustClean(t, e)
	var event history.Event
	mustClean(t, json.Unmarshal(bytes.Split(data, []byte("\n"))[1], &event))
	if event.Main != main || event.Branch != "topic" || event.Head != p.Items[0].Head {
		t.Fatal(event)
	}
}
