package scan

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestGeneratedFiles(t *testing.T) {
	for _, tc := range []struct {
		path  string
		kind  Kind
		block bool
	}{
		{".venv/bin/pydoc.bat", Dependency, false},
		{".venv/lib/python3.12/site-packages/_virtualenv.py", Dependency, false},
		{".venv/lib/python3.12/site-packages/_virtualenv.pth", Dependency, false},
		{".venv/bin/mine.py", Dependency, true},
		{".tox/py312/log/1-commands.log", TestOutput, false},
		{".tox/py312/lib/private.db", TestOutput, true},
		{".tox/py312/lib/custom/.env", TestOutput, true},
		{".nox/unit/bin/local.key", TestOutput, true},
		{".nox/unit/lib/python3.12/site-packages/demo/app.py", TestOutput, true},
		{".venv/lib/python3.12/site-packages/demo/_virtualenv.py", Dependency, true},
		{".venv/lib/python3.12/site-packages/settings.json", Dependency, true},
		{".tox/py312/work/customer.db", TestOutput, true},
		{".nox/unit/bin/custom.py", TestOutput, true},
		{".mypy_cache/3.12/cache.db", TestOutput, false},
		{".mypy_cache/3.14/cache.10.db-shm", TestOutput, false},
		{".tox/py312/log/2-commands[1].log", TestOutput, false},
		{".tox/py312/log/private.log", TestOutput, true},
		{".nox/unit/extra/secrets.sqlite-wal", TestOutput, true},
		{".pytest_cache/v/cache/nodeids", TestOutput, false},
		{".pytest_cache/v/cache/owner.db", TestOutput, true},
		{"TestResults/log_01010101001.diag", TestOutput, false},
		{"TestResults/personal.log", TestOutput, true},
		{"playwright-report/data/" + strings.Repeat("a", 40) + ".log", TestOutput, false},
		{"test-results/demo/attachments/output-" + strings.Repeat("a", 40) + ".log", TestOutput, false},
		{"test-results/demo/attachments/owner.log", TestOutput, false},
		{"allure-results/00000000-0000-4000-8000-000000000001-attachment.log", TestOutput, false},
		{"allure-results/owner-attachment.log", TestOutput, true},
		{"allure-report/data/attachments/" + strings.Repeat("a", 32) + ".log", TestOutput, false},
		{"allure-report/data/attachments/owner.log", TestOutput, true},
		{".mypy_cache/3.12/cache.db-wal", TestOutput, false},
		{".mypy_cache/3.12/other.db", TestOutput, true},
		{".mypy_cache/extra/3.12/cache.db", TestOutput, true},
		{"node_modules/pkg/.vscode/settings.json", Dependency, false},
		{"node_modules/pkg/icons/history.json", Dependency, false},
		{"node_modules/pkg/npm-debug.log", Dependency, false},
		{"node_modules/pkg/config.toml", Dependency, false},
		{"node_modules/pkg/session.json", Dependency, false},
		{"node_modules/pkg/user-data/settings.json", Dependency, true},
		{"node_modules/pkg/.auth/session.json", Dependency, true},
		{"node_modules/settings.json", Dependency, true},
		{"node_modules/private/settings.json", Dependency, true},
	} {
		t.Run(tc.path, func(t *testing.T) {
			h := sandbox(t)
			write(t, filepath.Join(h, tc.path), "sample")
			write(t, filepath.Join(h, "node_modules/pkg/package.json"), `{"name":"pkg","version":"1.0"}`)
			for _, dir := range []string{".venv", ".tox/py312", ".nox/unit"} {
				write(t, filepath.Join(h, dir, "pyvenv.cfg"), "uv = 0.7.6\n")
			}
			root := filepath.Join(h, strings.Split(tc.path, "/")[0])
			r := Result{Items: []Item{{Path: root, Kind: tc.kind}}}
			measure(&r, func(int) {})
			if got := r.Items[0].Protected; (got != "") != tc.block {
				t.Errorf("protection %q, want blocked %v", got, tc.block)
			}
		})
	}
}
func TestRecordedPackageData(t *testing.T) {
	for _, root := range []string{".venv", ".tox/py312", ".nox/unit"} {
		t.Run(root, func(t *testing.T) {
			h := sandbox(t)
			write(t, filepath.Join(h, root, "pyvenv.cfg"), "virtualenv = 20\n")
			site := filepath.Join(h, root, "lib/python3.12/site-packages")
			record := "demo-1.dist-info/RECORD,,\n"
			for _, name := range []string{"settings.json", "config.toml", "foo.log", "cert.pem", "test.db"} {
				write(t, filepath.Join(site, "demo", name), "x")
				record += "demo/" + name + ",,1\n"
			}
			write(t, filepath.Join(site, "demo-1.dist-info/RECORD"), record)
			kind := Dependency
			if root != ".venv" {
				kind = TestOutput
			}
			for _, want := range []bool{false, true} {
				if want {
					write(t, filepath.Join(site, "demo", "local.log"), "x")
				}
				r := Result{Items: []Item{{Path: filepath.Join(h, strings.Split(root, "/")[0]), Kind: kind}}}
				measure(&r, func(int) {})
				if got := r.Items[0].Protected; (got != "") != want {
					t.Errorf("protection %q, want blocked %v", got, want)
				}
			}
		})
	}
}
