package safety

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/safety/check"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func fixture(t *testing.T) (Policy, scan.Item) {
	t.Helper()
	home := testenv.Home(t)
	root := filepath.Join(home, "repo")
	path := filepath.Join(root, "dist")
	must(t, os.MkdirAll(path, 0700))
	must(t, os.WriteFile(filepath.Join(root, "package.json"), []byte("{}"), 0600))
	must(t, os.WriteFile(filepath.Join(path, "file"), []byte("abc"), 0600))
	got := scan.Run(home, appdir.Config{}, []string{root})
	if len(got.Items) != 1 {
		t.Fatal(got)
	}
	return Policy{home, []string{root}}, got.Items[0]
}

func reject(t *testing.T, p Policy, item scan.Item, want string) {
	t.Helper()
	r := p.Delete(t.Context(), item)
	if r.Error == "" || !strings.Contains(r.Error, want) || r.Bytes != 0 {
		t.Fatal(r)
	}
	_, err := os.Lstat(item.Path)
	must(t, err)
}

func TestFingerprint(t *testing.T) {
	p, item := fixture(t)
	old := item.Fingerprint
	stamp := time.Now().Add(-24 * time.Hour)
	must(t, os.Chtimes(item.Path, stamp, stamp))
	reject(t, p, item, "扫描后有改动")
	must(t, os.Rename(item.Path, item.Path+"-old"))
	must(t, os.Mkdir(item.Path, 0700))
	must(t, os.Chtimes(item.Path, old.Modified, old.Modified))
	reject(t, p, item, "扫描后有改动")
}

func TestReplacedLink(t *testing.T) {
	p, item := fixture(t)
	must(t, os.Rename(item.Path, item.Path+"-old"))
	if err := os.Symlink(item.Path+"-old", item.Path); err != nil {
		t.Skip(err)
	}
	reject(t, p, item, "")
	_, err := os.Stat(filepath.Join(item.Path+"-old", "file"))
	must(t, err)
}

func TestTracked(t *testing.T) {
	p, item := fixture(t)
	for _, args := range [][]string{{"init", "-q"}, {"add", "--", "dist/file"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = p.Roots[0]
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	}
	reject(t, p, item, "Git 跟踪")
}

func TestUnknownGit(t *testing.T) {
	p, item := fixture(t)
	must(t, os.Mkdir(filepath.Join(p.Roots[0], ".git"), 0700))
	reject(t, p, item, "Git 状态未知")
}

func TestContent(t *testing.T) {
	for _, name := range []string{".git", ".env", ".env.local", "a.pem", "b.KEY", "id_rsa.pub", "id_ed25519", "id_ecdsa", "a.p12", "b.pfx", "c.keystore", "d.jks", "credentials.json", "Dropbox"} {
		t.Run(name, func(t *testing.T) {
			p, item := fixture(t)
			must(t, os.Mkdir(filepath.Join(item.Path, name), 0700))
			got := scan.Run(p.Home, appdir.Config{}, p.Roots).Items[0]
			reason := check.Entry(name, true)
			if reason == "" || got.Protected == "" || got.DefaultSelected {
				t.Fatal(got)
			}
			reject(t, p, got, reason)
			if name != ".git" && name != "Dropbox" && check.Entry(name, false) != "" {
				t.Fatal("dependency certificate rejected")
			}
		})
	}
}

func TestFinalInspection(t *testing.T) {
	p, item := fixture(t)
	must(t, os.Mkdir(filepath.Join(item.Path, "sub"), 0700))
	item = scan.Run(p.Home, appdir.Config{}, p.Roots).Items[0]
	must(t, os.WriteFile(filepath.Join(item.Path, "sub", ".env"), nil, 0600))
	reject(t, p, item, "密钥")
}

func TestBusy(t *testing.T) {
	p, item := fixture(t)
	if runtime.GOOS == "windows" {
		t.Skip("sharing checked on rename")
	}
	cmd := exec.Command("sleep", "30")
	cmd.Dir = item.Path
	must(t, cmd.Start())
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	reject(t, p, item, "正被占用")
}

func TestUnknownUsage(t *testing.T) {
	p, item := fixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	inspector := NewInspector(ctx, p)
	if reason := inspector.Inspect(t.Context(), item); reason != "占用状态未知" {
		t.Fatal("未完成的进程快照不能授权清理", reason)
	}
	if reason := inspector.Inspect(ctx, item); reason != "占用状态未知" {
		t.Fatal(reason)
	}
}

func TestPermanent(t *testing.T) {
	p, item := fixture(t)
	r := p.Delete(t.Context(), item)
	if r.Error != "" || item.Size.Bytes != 3 || r.Bytes != item.Size.Estimate() || r.Mode != scan.Permanent {
		t.Fatal(r)
	}
	if _, err := os.Lstat(item.Path); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

func TestPartial(t *testing.T) {
	p, item := fixture(t)
	must(t, os.WriteFile(filepath.Join(item.Path, "remaining"), nil, 0600))
	item = scan.Run(p.Home, appdir.Config{}, p.Roots).Items[0]
	r := p.apply(t.Context(), item, func(root *os.Root, stage string) error {
		if err := root.Remove(filepath.Join(stage, "file")); err != nil {
			t.Fatal(err)
		}
		return errors.New("injected failure")
	})
	if !strings.Contains(r.Error, "injected failure") || r.Bytes != 0 || !strings.HasPrefix(r.StagingPath, filepath.Join(filepath.Dir(item.Path), ".dist.ajk-deleting-")) {
		t.Fatal(r)
	}
	_, err := os.Stat(filepath.Join(r.StagingPath, "remaining"))
	must(t, err)
}

func TestTrash(t *testing.T) {
	p, item := fixture(t)
	if runtime.GOOS == "windows" {
		t.Skip("covered by isolated Windows CI test")
	}
	item.DeleteMode = scan.Trash
	r := p.Delete(t.Context(), item)
	if runtime.GOOS == "linux" && r.Warning != "" && r.Error == "占用状态未知" {
		_, err := os.Stat(item.Path)
		must(t, err)
		if r.Bytes != 0 || r.TrashPath != "" {
			t.Fatal(r)
		}
		return
	}
	if r.Error != "" || item.Size.Bytes != 3 || r.Bytes != item.Size.Estimate() || r.TrashPath == "" {
		t.Fatal(r)
	}
	b, err := os.ReadFile(filepath.Join(r.TrashPath, "file"))
	must(t, err)
	if string(b) != "abc" {
		t.Fatal("wrong contents")
	}
}

func TestDependencyCertificate(t *testing.T) {
	home := testenv.Home(t)
	root := filepath.Join(home, "project")
	dir := filepath.Join(root, "node_modules")
	must(t, os.MkdirAll(filepath.Join(dir, "example"), 0700))
	must(t, os.WriteFile(filepath.Join(root, "package.json"), []byte("{}"), 0600))
	must(t, os.WriteFile(filepath.Join(dir, "example", "package.json"), []byte(`{"name":"example","version":"1.0.0"}`), 0600))
	must(t, os.WriteFile(filepath.Join(dir, "example", "test.pem"), nil, 0600))
	got := scan.Run(home, appdir.Config{}, []string{root})
	if len(got.Items) != 1 || got.Items[0].Protected != "" {
		t.Fatal(got)
	}
	must(t, os.WriteFile(filepath.Join(dir, "test.pem"), nil, 0600))
	got = scan.Run(home, appdir.Config{}, []string{root})
	if len(got.Items) != 1 || got.Items[0].Protected != "密钥或环境文件" || got.Items[0].DefaultSelected {
		t.Fatal(got)
	}
}

func TestFailClosed(t *testing.T) {
	p, item := fixture(t)
	item.DeleteMode = scan.ReportOnly
	reject(t, p, item, "不支持")
	item.DeleteMode = scan.Permanent
	item.Size.Status = "unknown"
	reject(t, p, item, "未知")
	item.Size.Status = "complete"
	item.Fingerprint = check.Fingerprint{}
	reject(t, p, item, "扫描后有改动")
}

func TestGitTimeout(t *testing.T) {
	p, item := fixture(t)
	must(t, os.Mkdir(filepath.Join(p.Roots[0], ".git"), 0700))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if gitStatus(ctx, item.Path) != "Git 状态未知" {
		t.Fatal("cancelled git accepted")
	}
}

func TestTrackedPlaywright(t *testing.T) {
	p, _ := fixture(t)
	root := p.Roots[0]
	dir := filepath.Join(root, "playwright-report")
	must(t, os.Mkdir(dir, 0700))
	must(t, os.WriteFile(filepath.Join(root, "playwright.config.ts"), nil, 0600))
	must(t, os.WriteFile(filepath.Join(dir, "index.html"), []byte("report"), 0600))
	for _, args := range [][]string{{"init", "-q"}, {"add", "--", "playwright-report/index.html"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, e := cmd.CombinedOutput(); e != nil {
			t.Fatal(e, string(out))
		}
	}
	for _, i := range scan.Run(p.Home, appdir.Config{}, []string{root}).Items {
		if i.Kind == scan.TestOutput {
			reject(t, p, i, "Git 跟踪")
			return
		}
	}
	t.Fatal("no report")
}

func TestBinAfterScan(t *testing.T) {
	h, e := filepath.EvalSymlinks(testenv.Home(t))
	must(t, e)
	root := filepath.Join(h, "project")
	dir := filepath.Join(root, "bin/Debug/net9.0")
	put := func(name, data string) {
		p := filepath.Join(root, name)
		must(t, os.MkdirAll(filepath.Dir(p), 0700))
		must(t, os.WriteFile(p, []byte(data), 0600))
	}
	put("App.csproj", "")
	put(".gitignore", "bin/\nobj/\n")
	put("bin/Debug/net9.0/App.deps.json", "{}")
	put("obj/App.csproj.FileListAbsolute.txt", filepath.Join(dir, "App.deps.json"))
	must(t, exec.Command("git", "init", root).Run())
	r := scan.Run(h, appdir.Config{}, []string{root})
	// Windows lists obj as well. The items are sorted by path.
	if len(r.Items) == 0 || filepath.Base(r.Items[0].Path) != "bin" || r.Items[0].Protected != "" {
		t.Fatal(r.Items)
	}
	put("bin/Debug/net9.0/orders.db", "keep")
	reject(t, Policy{h, []string{root}}, r.Items[0], "orders.db")
}

func TestLostIgnoreBeforeDelete(t *testing.T) {
	p, item := fixture(t)
	root := filepath.Dir(item.Path)
	must(t, exec.Command("git", "init", root).Run())
	file := filepath.Join(root, ".gitignore")
	must(t, os.WriteFile(file, []byte("dist/\n"), 0600))
	if n, b := item.Ownership(t.Context()); n+b != "" {
		t.Fatal(n, b)
	}
	item.DefaultSelected = true
	must(t, os.WriteFile(file, nil, 0600))
	reject(t, p, item, "没有被 Git 忽略，可能有你自己放的文件")
}

func TestReportOnlyToolReasons(t *testing.T) {
	ins := &Inspector{}
	for _, tool := range []string{"xcode-derived", "brew", "gradle", "playwright", "npm", "npx"} {
		for _, reason := range []string{"无法核实 Xcode 工作区路径", "最近七天仍有使用或时间未知", ""} {
			item := scan.Item{Kind: scan.ToolCache, Tool: tool, DeleteMode: scan.ReportOnly, Protected: reason}
			want := reason
			if want == "" {
				want = "仅报告项不可删除"
			}
			if got := ins.InspectAll(context.Background(), []scan.Item{item})[0]; got != want {
				t.Errorf("%s: got %q, want %q", tool, got, want)
			}
		}
	}
}
