package safety

import "testing"

func TestBuildProcesses(t *testing.T) {
	for _, tc := range []struct {
		tool, line string
		busy       bool
	}{
		{"go", "/usr/local/bin/go build -o out", true}, {"go-mod", "go -C dir test ./...", true}, {"go", "gopls serve", false}, {"npm", "node /lib/npm/bin/npm-cli.js ci", true}, {"npm", "npm ci", true}, {"npm", "node server.js", false}, {"npm", "npm exec service", false}, {"pnpm-v11", "node server.js pnpm install", false}, {"pip", "python3 -m pip install sample", true}, {"pnpm-v11", "node /usr/bin/pnpm.cjs install", true}, {"yarn", "yarn start", false}, {"bun", "bun install", true},
	} {
		if building(tc.tool, tc.line) != tc.busy {
			t.Error(tc.line)
		}
	}
}
