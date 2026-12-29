package safety

import (
	"bufio"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/zixin947/ajk/internal/scan"
)

func TestProjectArgument(t *testing.T) {
	home, e := filepath.EvalSymlinks(t.TempDir())
	must(t, e)
	root := filepath.Join(home, "My App")
	for _, arg := range []string{"node " + root + "/server.js", "serve --dir=" + root + "/dist", root + "/.venv/bin/python -m server", "open \"" + root + "\""} {
		if !mentionsMacPath(arg, root) {
			t.Error(arg)
		}
	}
	for _, arg := range []string{"node " + root + "-old/server.js", "node /archive" + root + "/server.js", "open https://example.test" + root, "gopls serve"} {
		if mentionsMacPath(arg, root) {
			t.Error(arg)
		}
	}
	runArgument(t, root+"/src/index.js")
	i := scan.Item{ActivityRoot: root, Kind: scan.Dependency}
	j := scan.Item{ActivityRoot: root + "-copy", Kind: scan.Build}
	ins := NewProjectInspector(t.Context(), Policy{Home: home}, []scan.Item{i, j})
	if !ins.ProjectBusy(i) || ins.ProjectBusy(j) {
		t.Fatal("missed path or matched neighbor")
	}
}

func runArgument(t *testing.T, path string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "/bin/sh", "-c", "echo ready; read -r line", path)
	cmd.Dir = "/"
	in, e := cmd.StdinPipe()
	must(t, e)
	out, e := cmd.StdoutPipe()
	must(t, e)
	must(t, cmd.Start())
	t.Cleanup(func() { in.Close(); cmd.Wait() })
	if !bufio.NewScanner(out).Scan() {
		t.Fatal("fixture stopped")
	}
}

func TestPnpmDlxAfterPlan(t *testing.T) {
	h, items := toolFixture(t, "pnpm", `
case "$*" in
 "store path") echo "$HOME/Library/pnpm/store/v10";;
 *) echo unsafe > "$HOME/ran";;
esac`, map[string]int{"Library/pnpm/store/v10": 900})
	i := items["pnpm-v10"]
	runArgument(t, filepath.Join(scan.PnpmCache(h), "dlx/job/node_modules/tool/run.js"))
	if _, e := owner(t.Context(), h, i); e != errToolBusy {
		t.Fatal(e)
	}
}

func TestRelativeService(t *testing.T) {
	home, e := filepath.EvalSymlinks(t.TempDir())
	must(t, e)
	cmd := exec.CommandContext(t.Context(), "/bin/sh", "-c", "echo ready; read -r line", "code/app/server.js")
	cmd.Dir = home
	in, e := cmd.StdinPipe()
	must(t, e)
	out, e := cmd.StdoutPipe()
	must(t, e)
	must(t, cmd.Start())
	defer func() { in.Close(); cmd.Wait() }()
	if !bufio.NewScanner(out).Scan() {
		t.Fatal("fixture stopped")
	}
	i := scan.Item{ActivityRoot: filepath.Join(home, "code/app"), Kind: scan.Dependency}
	j := scan.Item{ActivityRoot: i.ActivityRoot + "2", Kind: scan.Build}
	ins := NewProjectInspector(t.Context(), Policy{Home: home}, []scan.Item{i, j})
	if !ins.ProjectBusy(i) || ins.ProjectBusy(j) {
		t.Fatal("relative argument")
	}
}
func TestUnrelatedMissingRoot(t *testing.T) {
	p, i := fixture(t)
	p.Roots = append([]string{filepath.Join(p.Home, "gone")}, p.Roots...)
	must(t, p.Validate(i.Path))
	p.Roots = append(p.Roots, filepath.Join(i.Path, "missing"))
	if p.Validate(i.Path) == nil {
		t.Fatal("ignored nested registration")
	}
}
