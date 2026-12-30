package scan

import (
	"path/filepath"
	"testing"
)

func TestPackageLoginFiles(t *testing.T) {
	for _, tc := range []struct {
		path  string
		block bool
	}{
		{"@iconify/json/json/token.json", false},
		{"antd/es/version/token.json", false},
		{"ant-design-vue/lib/version/token.json", false},
		{"pkg/dist/json/tokens.json", false},
		{"pkg/locales/en/login.json", false},
		{"pkg/dist/json/auth.json", false},
		{"pkg/dist/json/cookies.json", false},
		{"pkg/profile/dist/json/tokens.json", true},
		{"pkg/sessions/auth.json", true},
		{"pkg/user-data/login.json", true},
		{"pkg/Login Data", true},
		{"pkg/lib/.env", true},
		{"other/dist/json/tokens.json", true},
		{"broken/token.json", true},
		{"token.json", true},
	} {
		t.Run(tc.path, func(t *testing.T) {
			root := filepath.Join(sandbox(t), "node_modules")
			for _, name := range []string{"@iconify/json", "antd", "ant-design-vue", "pkg"} {
				write(t, filepath.Join(root, name, "package.json"), `{"name":"`+name+`","version":"1.0"}`)
			}
			write(t, filepath.Join(root, "broken/package.json"), `{"name":"broken"}`)
			write(t, filepath.Join(root, tc.path), `{"icons":{"token":{}}}`)
			if reason := protectionFor(t, root, Dependency); (reason != "") != tc.block {
				t.Fatalf("expected block=%v, reason %q", tc.block, reason)
			}
		})
	}
}
