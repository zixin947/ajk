package safety

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
)

func TestLatePersonalFiles(t *testing.T) {
	for _, tc := range []struct{ name, file, reason string }{
		{"node_modules", "profile/Default/Login Data", "浏览器"},
		{"node_modules", "settings.json", "设置"},
		{".tox", "py312/lib/mine.sqlite", "清单"},
		{".nox", "unit/bin/mine.py", "清单"},
		{".mypy_cache", "3.12/local.db", "数据库"},
		{".venv", "bin/mine.py", "清单"},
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
				switch tc.name {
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
					put(filepath.Join(target, tc.file), "keep")
					// Exercise the content check even when a writer restores the
					// enclosing directory's timestamp.
					must(t, os.Chtimes(target, i.Fingerprint.Modified, i.Fingerprint.Modified))
				}
				renamed := false
				b.rename = func(root *os.Root, src, dst string) error {
					renamed = true
					must(t, root.Rename(src, dst))
					put(filepath.Join(project, dst, tc.file), "keep")
					return nil
				}
				result := b.DeleteRecorded(t.Context(), i, func(Result) error { return nil })
				if renamed != (when == "after-rename") || !strings.Contains(result.Error, tc.reason) || result.Bytes != 0 || result.StagingPath != "" {
					t.Fatal(result, renamed)
				}
				data, e := os.ReadFile(filepath.Join(target, tc.file))
				must(t, e)
				if string(data) != "keep" {
					t.Fatal("lost original")
				}
			})
		}
	}
}
