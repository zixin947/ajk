package clean

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/history"
	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
)

func checked(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func fixture(t *testing.T) (*Plan, appdir.Paths, safety.Policy) {
	h, e := filepath.EvalSymlinks(testenv.Home(t))
	checked(t, e)
	paths, e := appdir.Resolve()
	checked(t, e)
	root := filepath.Join(h, "code")
	d := filepath.Join(root, "project")
	checked(t, os.MkdirAll(filepath.Join(d, "node_modules"), 0700))
	for _, n := range []string{"package.json", "package-lock.json", "node_modules/.package-lock.json"} {
		checked(t, os.WriteFile(filepath.Join(d, n), []byte("{}"), 0600))
	}
	r := scan.RunWithDiscovery(h, appdir.Config{}, []string{root}, false)
	if len(r.Items) != 1 {
		t.Fatal(r)
	}
	p := &Plan{Summary: history.Summary{RunID: "run"}}
	checked(t, p.Prepare(t.Context(), paths, h, r, map[string]bool{r.Items[0].ID: true}, false))
	if p.Planned != 1 {
		t.Fatal(p)
	}
	return p, paths, safety.Policy{Home: h, Roots: r.Roots}
}
func TestCaseFoldedLock(t *testing.T) {
	p, _, _ := fixture(t)
	i := p.Items[0].Item
	lock := filepath.Join(filepath.Dir(i.Path), "package-lock.json")
	upper := filepath.Join(filepath.Dir(i.Path), "PACKAGE-LOCK.JSON")
	checked(t, os.Rename(lock, upper))
	if _, e := os.Stat(lock); os.IsNotExist(e) {
		t.Skip("卷区分大小写")
	}
	proof := i.RecoveryProof()
	checked(t, os.WriteFile(upper, []byte("changed"), 0600))
	if proof != "" && i.RecoveryProof() == proof {
		t.Fatal("未检测到锁文件内容变化")
	}
}

func TestRestoreEvidence(t *testing.T) {
	for _, what := range []string{"manifest", "lock", "edit", "unreadable", "same", "auto"} {
		t.Run(what, func(t *testing.T) {
			p, paths, policy := fixture(t)
			target := p.Items[0].Path
			manifest := filepath.Join(filepath.Dir(target), "package.json")
			switch what {
			case "manifest":
				checked(t, os.Remove(manifest))
			case "lock":
				checked(t, os.Remove(filepath.Join(filepath.Dir(target), "package-lock.json")))
			case "edit", "auto":
				checked(t, os.WriteFile(manifest, []byte(`{"name":"new"}`), 0600))
			case "unreadable":
				checked(t, os.Chmod(manifest, 0))
				if _, e := os.ReadFile(manifest); e == nil {
					t.Skip("权限可绕过")
				}
			}
			var out bytes.Buffer
			if what == "auto" {
				cfg, e := paths.ReadConfig()
				checked(t, e)
				cfg.Preferences.AutoClean.Enabled = true
				checked(t, paths.SaveConfig(cfg))
				p.Items[0].DefaultSelected = true
				checked(t, p.ExecuteAutoLocked(t.Context(), paths, policy, cfg.Scope()))
			} else {
				checked(t, p.Execute(t.Context(), paths, policy, &out, nil))
			}
			_, e := os.Stat(target)
			if what == "same" {
				if !os.IsNotExist(e) || p.Success != 1 {
					t.Fatal(e, p.Items[0].Result)
				}
				return
			}
			if e != nil || p.Skipped != 1 || p.Failed != 0 || !strings.Contains(p.Items[0].Result.Error, "重新确认") {
				t.Fatalf("目标 %v，跳过 %d，结果 %+v", e, p.Skipped, p.Items[0].Result)
			}
		})
	}
}

func TestStageOutput(t *testing.T) {
	p, paths, policy := fixture(t)
	target := p.Items[0].Path
	checked(t, os.Chmod(target, 0500))
	defer func() {
		if r := p.Items[0].Result; r != nil && r.StagingPath != "" {
			checked(t, os.Chmod(r.StagingPath, 0700))
		}
	}()
	var out bytes.Buffer
	checked(t, p.Execute(t.Context(), paths, policy, &out, nil))
	r := p.Items[0].Result
	if r.Error == "" || r.StagingPath == "" {
		t.Fatal("没有触发暂存失败", r)
	}
	if !strings.Contains(out.String(), "暂存路径 "+strconv.Quote(r.StagingPath)) {
		t.Fatal("缺少独立暂存路径", out.String())
	}
	events, e := history.Detail(paths.HistoryFile(), "run")
	checked(t, e)
	if len(events) != 1 || events[0].Pending || events[0].Result.StagingPath != r.StagingPath {
		t.Fatal(events)
	}
}

func TestManualVenv(t *testing.T) {
	home, e := filepath.EvalSymlinks(testenv.Home(t))
	checked(t, e)
	paths, e := appdir.Resolve()
	checked(t, e)
	root := filepath.Join(home, "code")
	v := filepath.Join(root, "demo", ".venv")
	checked(t, os.MkdirAll(filepath.Join(v, "bin"), 0700))
	for _, n := range []string{"pyvenv.cfg", "bin/activate", "bin/python"} {
		checked(t, os.WriteFile(filepath.Join(v, n), nil, 0600))
	}
	r := scan.RunWithDiscovery(home, appdir.Config{}, []string{root}, false)
	if len(r.Items) != 1 || r.Items[0].Restore != "none" || r.Items[0].DefaultSelected {
		t.Fatal(r)
	}
	var auto Plan
	checked(t, auto.Prepare(t.Context(), paths, home, r, nil, true))
	if len(auto.Items) != 0 || auto.Planned != 0 {
		t.Fatal(auto)
	}
	p := Plan{Summary: history.Summary{RunID: "manual"}}
	checked(t, p.Prepare(t.Context(), paths, home, r, map[string]bool{r.Items[0].ID: true}, false))
	checked(t, p.ExecuteLocked(t.Context(), paths, safety.Policy{Home: home, Roots: r.Roots}, nil))
	if _, e = os.Stat(v); !os.IsNotExist(e) || p.Success != 1 {
		t.Fatal("手动确认未生效", e, p)
	}
}

func TestAutoDependencyDatabase(t *testing.T) {
	p, paths, policy := fixture(t)
	i := &p.Items[0]
	i.DefaultSelected = true
	f := filepath.Join(i.Path, "user.db")
	checked(t, os.WriteFile(f, []byte("keep"), 0600))
	checked(t, os.Chtimes(i.Path, i.Fingerprint.Modified, i.Fingerprint.Modified))
	cfg, e := paths.ReadConfig()
	checked(t, e)
	cfg.Preferences.AutoClean.Enabled = true
	checked(t, paths.SaveConfig(cfg))
	checked(t, p.ExecuteAutoLocked(t.Context(), paths, policy, cfg.Scope()))
	if _, e := os.Stat(f); e != nil || p.Success != 0 || !strings.Contains(i.Result.Error, "数据库") {
		t.Fatal(e, i.Result)
	}
}

func TestAutoBuildDatabase(t *testing.T) {
	h, e := filepath.EvalSymlinks(testenv.Home(t))
	checked(t, e)
	paths, e := appdir.Resolve()
	checked(t, e)
	cfg, e := paths.ReadConfig()
	checked(t, e)
	cfg.Preferences.AutoClean.Enabled = true
	checked(t, paths.SaveConfig(cfg))
	root := filepath.Join(h, "code")
	dir := filepath.Join(root, "demo", ".next")
	checked(t, os.MkdirAll(dir, 0700))
	checked(t, os.WriteFile(filepath.Join(filepath.Dir(dir), "package.json"), []byte("{}"), 0600))
	r := scan.RunWithDiscovery(h, cfg, []string{root}, false)
	i := r.Items[0]
	i.DefaultSelected = true
	p := Plan{Summary: history.Summary{RunID: "build"}, Items: []Choice{{Item: i, Selected: true}}}
	f := filepath.Join(dir, "user.db")
	checked(t, os.WriteFile(f, []byte("keep"), 0600))
	checked(t, os.Chtimes(dir, i.Fingerprint.Modified, i.Fingerprint.Modified))
	checked(t, p.ExecuteAutoLocked(t.Context(), paths, safety.Policy{Home: h, Roots: r.Roots}, cfg.Scope()))
	if _, e := os.Stat(f); e != nil || p.Success != 0 || !strings.Contains(p.Items[0].Result.Error, "数据库") {
		t.Fatal(e, p.Items[0].Result)
	}
}

func TestLatePublicCertificate(t *testing.T) {
	for _, when := range []string{"before", "staged"} {
		t.Run(when, func(t *testing.T) {
			plan, paths, policy := fixture(t)
			item := plan.Items[0].Item
			file := filepath.Join(item.Path, "roots.pem")
			normal, _ := testenv.Certificates(t)
			replace := func() error {
				if err := os.WriteFile(file, normal, 0600); err != nil {
					return err
				}
				return os.Chtimes(item.Path, item.Fingerprint.Modified, item.Fingerprint.Modified)
			}
			r := scan.RunWithDiscovery(policy.Home, appdir.Config{}, policy.Roots, false)
			if len(r.Items) != 1 || r.Items[0].Protected != "" || r.Items[0].InteractiveOnly {
				t.Fatal(r.Items)
			}
			// Supply the eligibility established separately by TestCertificateDefaults.
			r.Items[0].DefaultSelected = true
			r.Items[0].NoRecord = false
			var safe Plan
			checked(t, safe.Prepare(t.Context(), paths, policy.Home, r, nil, true))
			if safe.Planned != 1 {
				t.Fatal(safe.Items)
			}
			if when == "before" {
				checked(t, replace())
			}
			got := policy.NewBatch().DeleteRecorded(t.Context(), safe.Items[0].Item, func(safety.Result) error {
				if when == "staged" {
					return replace()
				}
				return nil
			})
			if !strings.Contains(got.Error, "手动确认") || got.Bytes != 0 || got.StagingPath != "" {
				t.Fatal(got)
			}
			data, err := os.ReadFile(file)
			checked(t, err)
			if !bytes.Equal(data, normal) {
				t.Fatal("replacement was lost")
			}
		})
	}
}
