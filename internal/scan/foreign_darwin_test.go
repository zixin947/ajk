package scan

import (
	"path/filepath"
	"testing"
)

func TestForeignData(t *testing.T) {
	for _, tc := range []struct {
		path string
		kind Kind
		want bool
	}{
		{"coverage/local.sqlite", TestOutput, true},
		{"coverage/deep/state.DB3-waL", TestOutput, true},
		{"test-results/a/app.sqlite3-journal", TestOutput, true},
		{"node_modules/profile/Default/Login Data", Dependency, true},
		{"node_modules/@scope/pkg/.env", Dependency, false},
		{"node_modules/pkg/data/user.db", Dependency, false},
		{"node_modules/loose/fixtures/test.pem", Dependency, true},
		{"node_modules/pkg/user-data/test.sqlite", Dependency, true},
		{"node_modules/profile/Default/Cookies", Dependency, true},
		{"node_modules/pkg/.auth/state.json", Dependency, true},
		{"node_modules/browser/Default/Local Storage/leveldb/data", Dependency, true},
		{".node_modules.ajk-deleting-AAAAAAAAAAAAAAAAAAAAAAAAAA/profile/Default/Login Data", Build, true},
		{".coverage.ajk-deleting-AAAAAAAAAAAAAAAAAAAAAAAAAA/deep/private.db", Build, true},
		{"..venv.ajk-deleting-AAAAAAAAAAAAAAAAAAAAAAAAAA/bin/helper.py", Build, false},
		{"node_modules/sessions/rollout-123.jsonl", Dependency, false},
		{"node_modules/auth.json", Dependency, true},
		{"node_modules/playwright-core/lib/tools/skills/playwright-cli/references/storage-state.md", Dependency, false},
		{"node_modules/robot/storage-state.test.json", Dependency, true},
		{"node_modules/settings.json", Dependency, false},
		{"node_modules/one.log", Dependency, false},
		{"node_modules/user-data/accounts.sqlite", Dependency, true},
		{"node_modules/export/private.key", Dependency, true},
		{"node_modules/user-data/.env", Dependency, true},
		{"node_modules/pkg/test/fixtures/demo.sqlite", Dependency, false},
		{"node_modules/@scope/pkg/tests/cert.pem", Dependency, false},
		{"node_modules/pkg/user-data/Default/Login Data", Dependency, true},
		{".venv/bin/customer_script.py", Dependency, false},
		{".venv/bin/.env", Dependency, true},
		{".venv/lib/work/private.sqlite", Dependency, true},
		{".venv/lib/python3.14/site-packages/demo/app.py", Dependency, false},
		{".venv/bin/activate", Dependency, false},
	} {
		t.Run(tc.path, func(t *testing.T) {
			h := sandbox(t)
			p := filepath.Join(h, tc.path)
			write(t, p, "data")
			for _, name := range []string{"pkg", "@scope/pkg", "playwright-core"} {
				write(t, filepath.Join(h, "node_modules", name, "package.json"), `{"name":"`+name+`","version":"1.2.3"}`)
			}
			root := p
			for filepath.Dir(root) != h {
				root = filepath.Dir(root)
			}
			r := Result{Items: []Item{{Path: root, Kind: tc.kind}}}
			measure(&r, func(int) {})
			if (r.Items[0].Protected != "") != tc.want {
				t.Errorf("%s protected=%q", tc.path, r.Items[0].Protected)
			}
		})
	}
}
