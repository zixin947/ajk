package safety

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/safety/check"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
)

func TestLatePersonalFiles(t *testing.T) {
	for _, tc := range []struct{ name, file, reason string }{
		{"node_modules", "profile/Default/Login Data", "浏览器"},
		{"node_modules", "auth.json", "登录"},
		{"coverage", "sub/merge.py", "源码"},
		{"coverage", "sub/Screenshot 2026-12-01.png", "影音"},
		{"target", "debug/local.sqlite3", "数据库"},
		{"target", "debug/scripts/record.wav", "影音"},
		{".next", "server/film.webm", "影音"},
		{"node_modules", "backup.sh", "脚本"},
		{"node_modules", "extra/loose.pdf", "影音"},
		{".venv", "lib/cast.mp4", "影音"},
		{".tox", "py312/lib/mine.sqlite", "数据库"},
		{".nox", "unit/bin/mine.csv", "数据表"},
		{".mypy_cache", "3.12/local.db", "数据库"},
		{".venv", "bin/mine.csv", "数据表"},
		{".venv", "share/draft.pdf", "影音"},
		{"node_modules", "pkg/docs/draft.pdf", "影音"},
		{"node_modules", "pkg/private/custom.key", "密钥"},
		{"dist", "data/app.db-20261201", "数据库"},
		{"dist", "App.app/Contents/Resources/roots.pem", "密钥"},
		{"node_modules", "pkg/dist/json/tokens.json", "登录"},
		{".pytest_cache", "files/private.sqlite-wal", "数据库"},
	} {
		for _, when := range []string{"after-scan", "after-rename"} {
			t.Run(tc.name+"/"+when, func(t *testing.T) {
				h, e := filepath.EvalSymlinks(testenv.Home(t))
				must(t, e)
				project := filepath.Join(h, "code", "demo")
				target := filepath.Join(project, tc.name)
				put := func(p, s string) {
					must(t, os.MkdirAll(filepath.Dir(p), 0700))
					must(t, os.WriteFile(p, []byte(s), 0600))
				}
				put(filepath.Join(project, "package.json"), "{}")
				must(t, os.MkdirAll(filepath.Join(target, filepath.Dir(tc.file)), 0700))
				if tc.name == ".venv" {
					for _, name := range []string{"pyvenv.cfg", "bin/python", "bin/activate"} {
						put(filepath.Join(target, name), "")
					}
					put(filepath.Join(project, "requirements.txt"), "")
					put(filepath.Join(target, "pyvenv.cfg"), "uv = 0.7.6")
					put(filepath.Join(target, "bin/pydoc.bat"), "uv")
				}
				changed := "keep"
				if strings.HasPrefix(tc.file, "pkg/") {
					manifest := filepath.Join(target, "pkg/package.json")
					put(manifest, `{"name":"alias","version":"1.0"}`)
					when := time.Now().Add(-time.Hour)
					must(t, os.Chtimes(manifest, when, when))
				}
				switch tc.name {
				case "target":
					put(filepath.Join(project, "Cargo.toml"), "[package]")
				case "coverage", "dist":
					must(t, exec.Command("git", "init", "-q", project).Run())
					put(filepath.Join(project, ".gitignore"), tc.name+"/\n")
					if tc.name == "coverage" {
						put(filepath.Join(target, "lcov.info"), "test")
					} else {
						put(filepath.Join(target, "index.js"), "test")
					}
				case ".tox":
					put(filepath.Join(project, "tox.ini"), "[tox]")
					put(filepath.Join(target, "py312/pyvenv.cfg"), "virtualenv = 20")
					put(filepath.Join(target, "py312/log/1-commands[0].log"), "log")
				case ".nox":
					put(filepath.Join(project, "noxfile.py"), "")
					put(filepath.Join(target, "unit/pyvenv.cfg"), "virtualenv = 20")
				case ".mypy_cache":
					put(filepath.Join(project, "mypy.ini"), "[mypy]")
					put(filepath.Join(target, "3.12/cache.5.db"), "cache")
				}
				if tc.name == ".pytest_cache" {
					put(filepath.Join(target, "v/cache/nodeids"), "[]")
				}
				r := scan.Run(h, appdir.Config{}, []string{project})
				if len(r.Items) != 1 || r.Items[0].Protected != "" {
					t.Fatal(r)
				}
				i := r.Items[0]
				if i.Kind == scan.Dependency {
					i.RestoreProof = i.RecoveryProof()
				}
				b := (Policy{Home: h, Roots: r.Roots}).NewBatch()
				if when == "after-scan" {
					put(filepath.Join(target, tc.file), changed)
					// Exercise the content check even when a writer restores the
					// enclosing directory's timestamp.
					must(t, os.Chtimes(target, i.Fingerprint.Modified, i.Fingerprint.Modified))
				}
				renamed := false
				b.rename = func(root *os.Root, src, dst string) error {
					renamed = true
					must(t, root.Rename(src, dst))
					put(filepath.Join(project, dst, tc.file), changed)
					return nil
				}
				result := b.DeleteRecorded(t.Context(), i, func(Result) error { return nil })
				if renamed != (when == "after-rename") || !strings.Contains(result.Error, tc.reason) || result.Bytes != 0 || result.StagingPath != "" {
					t.Fatal(result, renamed)
				}
				data, e := os.ReadFile(filepath.Join(target, tc.file))
				must(t, e)
				if string(data) != changed {
					t.Fatal("lost original")
				}
			})
		}
	}
}

// The selected file is unchanged. Only its supposed surviving copy changes
// after the original item has been renamed. A cached equality result is unsafe.
func TestRetainedCopyDisappears(t *testing.T) {
	h := testenv.Home(t)
	project := filepath.Join(h, "code", "asset")
	root := filepath.Join(project, "target")
	put := func(path, value string) {
		must(t, os.MkdirAll(filepath.Dir(path), 0700))
		must(t, os.WriteFile(path, []byte(value), 0600))
	}
	put(filepath.Join(project, "Cargo.toml"), "[package]")
	copy := filepath.Join(project, "data", "seed.sqlite")
	resource := filepath.Join(root, "debug", "seed.sqlite")
	put(copy, "same")
	put(resource, "same")
	r := scan.Run(h, appdir.Config{}, []string{project})
	if len(r.Items) != 1 || r.Items[0].Protected != "" {
		t.Fatal(r.Items)
	}
	b := (Policy{Home: h, Roots: r.Roots}).NewBatch()
	renamed := false
	b.rename = func(parent *os.Root, src, dst string) error {
		must(t, parent.Rename(src, dst))
		renamed = true
		return os.Remove(copy)
	}
	result := b.DeleteRecorded(t.Context(), r.Items[0], func(Result) error { return nil })
	if !renamed || result.Bytes != 0 || !strings.Contains(result.Error, "数据库") || result.StagingPath != "" {
		t.Fatal(result)
	}
	got, err := os.ReadFile(resource)
	must(t, err)
	if string(got) != "same" {
		t.Fatal("only remaining copy lost")
	}
}

func TestTauriAssetRechecked(t *testing.T) {
	h := testenv.Home(t)
	repo := filepath.Join(h, "code", "app")
	project := filepath.Join(repo, "src-tauri")
	asset := filepath.Join(repo, "vendor", "player", "assets", "sound.mp3")
	bundle := filepath.Join(project, "target", "release", "assets", "sound.mp3")
	for path, content := range map[string]string{
		filepath.Join(project, "Cargo.toml"): "[package]",
		asset:                                "sound",
		bundle:                               "sound",
	} {
		must(t, os.MkdirAll(filepath.Dir(path), 0700))
		must(t, os.WriteFile(path, []byte(content), 0600))
	}
	must(t, exec.Command("git", "init", "-q", repo).Run())
	r := scan.Run(h, appdir.Config{}, []string{project})
	if len(r.Items) != 1 || r.Items[0].Protected != "" {
		t.Fatalf("bundled copy not recognized: %+v", r.Items)
	}
	b := (Policy{Home: h, Roots: r.Roots}).NewBatch()
	renamed := false
	b.rename = func(parent *os.Root, src, dst string) error {
		must(t, parent.Rename(src, dst))
		renamed = true
		return os.WriteFile(asset, []byte("other"), 0600)
	}
	result := b.DeleteRecorded(t.Context(), r.Items[0], func(Result) error { return nil })
	if !renamed || result.Bytes != 0 || !strings.Contains(result.Error, "影音") || result.StagingPath != "" {
		t.Fatal(result)
	}
	got, err := os.ReadFile(bundle)
	must(t, err)
	if string(got) != "sound" {
		t.Fatal("original changed and the only copy was lost")
	}
}

func TestFinderFingerprint(t *testing.T) {
	root := filepath.Join(testenv.Home(t), "node_modules")
	must(t, os.Mkdir(root, 0700))
	old := time.Now().Add(-24 * time.Hour)
	must(t, os.Chtimes(root, old, old))
	i := scan.Item{Path: root, Kind: scan.Dependency}
	fp, e := check.Capture(root)
	must(t, e)
	i.Fingerprint = fp
	must(t, os.WriteFile(filepath.Join(root, ".DS_Store"), nil, 0600))
	if verify(i) == nil {
		t.Fatal("unattended fingerprint accepted a change")
	}
	i.ReviewedAt = fp.Modified
	if verify(i) == nil {
		t.Fatal("accepted Finder write after review")
	}
	i.Fingerprint.Inode++
	if verify(i) == nil {
		t.Fatal("accepted a different directory")
	}
	i.Fingerprint = fp
	at := time.Now().Add(-time.Hour)
	must(t, os.Chtimes(filepath.Join(root, ".DS_Store"), at, at))
	if verify(i) == nil {
		t.Fatal("unrelated directory change ignored")
	}
}

func TestBundleRecheck(t *testing.T) {
	h := testenv.Home(t)
	project := filepath.Join(h, "code", "demo")
	contents := filepath.Join(project, "dist", "mac", "Demo.app", "Contents")
	file := filepath.Join(contents, "Resources/python/pptx/templates/default.pptx")
	must(t, os.MkdirAll(filepath.Dir(file), 0700))
	must(t, exec.Command("git", "init", "-q", project).Run())
	must(t, os.WriteFile(filepath.Join(project, ".gitignore"), []byte("dist/\n"), 0600))
	must(t, os.WriteFile(filepath.Join(project, "package.json"), []byte("{}"), 0600))
	must(t, os.WriteFile(file, []byte("sample"), 0600))
	marker := filepath.Join(contents, "Info.plist")
	must(t, os.WriteFile(marker, []byte("<plist/>"), 0600))
	r := scan.Run(h, appdir.Config{}, []string{project})
	if len(r.Items) != 1 || r.Items[0].Protected != "" {
		t.Fatal(r.Items)
	}
	b := (Policy{Home: h, Roots: r.Roots}).NewBatch()
	b.rename = func(parent *os.Root, src, dst string) error {
		must(t, parent.Rename(src, dst))
		return os.Remove(filepath.Join(project, dst, "mac/Demo.app/Contents/Info.plist"))
	}
	result := b.DeleteRecorded(t.Context(), r.Items[0], func(Result) error { return nil })
	if result.Bytes != 0 || !strings.Contains(result.Error, "文档") || result.StagingPath != "" {
		t.Fatal(result)
	}
	_, err := os.Stat(file)
	must(t, err)
}

func TestRestoredDirectoryTime(t *testing.T) {
	root := filepath.Join(testenv.Home(t), "dist")
	child := filepath.Join(root, "assets")
	must(t, os.MkdirAll(child, 0700))
	old := time.Now().Add(-24 * time.Hour)
	i := scan.Item{Kind: scan.Build, Path: root, ReviewedAt: old}
	must(t, os.Chtimes(child, old, old))
	fp, err := check.Capture(root)
	must(t, err)
	i.Fingerprint = fp
	if inspectTree(t.Context(), i) == nil {
		t.Fatal("accepted restored directory mtime")
	}
}

func TestStagedPublicCertificate(t *testing.T) {
	p, i := fixture(t)
	i.Unattended = true
	cert, _ := testenv.Certificates(t)
	b := p.NewBatch()
	renamed := false
	b.rename = func(root *os.Root, src, dst string) error {
		must(t, root.Rename(src, dst))
		renamed = true
		dir := filepath.Join(filepath.Dir(i.Path), dst)
		must(t, os.WriteFile(filepath.Join(dir, "roots.pem"), cert, 0600))
		return os.Chtimes(dir, i.Fingerprint.Modified, i.Fingerprint.Modified)
	}
	got := b.Delete(t.Context(), i)
	if !renamed || !got.Skipped || got.Bytes != 0 || got.StagingPath != "" || !strings.Contains(got.Error, "手动确认") {
		t.Fatal(renamed, got)
	}
	data, e := os.ReadFile(filepath.Join(i.Path, "roots.pem"))
	must(t, e)
	if string(data) != string(cert) {
		t.Fatal("certificate lost")
	}
}
