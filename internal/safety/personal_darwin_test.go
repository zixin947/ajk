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
