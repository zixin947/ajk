package scan

import (
	"path/filepath"
	"testing"
)

func TestPackageDesignTokens(t *testing.T) {
	const css = `{"accent-color":{"prop":"--accent","value":"#abc"},"spacing":{"prop":"--space","value":"1em"}}`
	const schema = `{"$schema":"https://json-schema.org/draft/2020-12/schema","type":"object","properties":{"value":{}}}`
	const login = `{"access_token":"dummy","refresh_token":"dummy"}`
	for _, tc := range []struct {
		path, data string
		block      bool
	}{
		{"pkg/dist/json/tokens.json", css, false},
		{"pkg/es/version/token.json", `{"Button":{"global":["primary"],"component":{}},"Label":{"global":[],"component":{"size":4}}}`, false},
		{"pkg/lib/version/token.json", login, true},
		{"pkg/schemas/token-types/token.json", schema, false},
		{"pkg/dist/json/tokens.json", login, true},
		{"pkg/schemas/token-types/token.json", login, true},
		{"pkg/schemas/token-types/token.json", schema[:len(schema)-1] + `,"access_token":"dummy"}`, true},
		{"pkg/tokens.json", css, true},
		{"pkg/private/dist/json/tokens.json", css, true},
		{"pkg/profile/dist/json/tokens.json", css, true},
		{"other/dist/json/tokens.json", css, true},
		{"pkg/locales/en/login.json", login, true},
		{"pkg/dist/json/auth.json", css, true},
		{"pkg/dist/json/cookies.json", css, true},
		{"pkg/dist/json/tokens.json", `{"one":{"prop":"--one"},"token":"dummy"}`, true},
	} {
		t.Run(tc.path, func(t *testing.T) {
			h := sandbox(t)
			root := filepath.Join(h, "node_modules")
			write(t, filepath.Join(root, "pkg/package.json"), `{"name":"pkg","version":"1.0"}`)
			write(t, filepath.Join(root, tc.path), tc.data)
			r := Result{Items: []Item{{Path: root, Kind: Dependency}}}
			measure(&r, func(int) {})
			if reason := r.Items[0].Protected; (reason != "") != tc.block {
				t.Fatalf("expected block=%v, reason %q", tc.block, reason)
			}
		})
	}
}
