package safety

import "testing"

func TestBuildProcesses(t *testing.T) {
	for _, tc := range []struct {
		tool, line string
		busy       bool
	}{
		{"uv", "uv pip install --offline demo", true},
		{"uv", "uv sync", true},
		{"uv", "uv pip list", false},
		{"go", "go list ./...", false},
		{"go-mod", "go mod download", true},
		{"go-mod", "go mod edit", false},
		{"go", "/usr/local/bin/go build -o out", true},
		{"go-mod", "go -C dir test ./...", true},
		{"go", "gopls serve", false},
		{"npm", "node /lib/npm/bin/npm-cli.js ci", true},
		{"npm", "npm ci", true},
		{"npm", "npm cache --help", false},
		{"npm", "npm cache clean --force", true},
		{"pnpm-v11", "pnpm store path", false},
		{"pnpm-v11", "pnpm store prune", true},
		{"npm", "node server.js", false},
		{"npm", "npm exec service", false},
		{"pnpm-v11", "node server.js pnpm install", false},
		{"pip", "python3 -m pip install sample", true},
		{"pnpm-v11", "node /usr/bin/pnpm.cjs install", true},
		{"yarn", "yarn start", false},
		{"bun", "bun install", true},
	} {
		if building(tc.tool, tc.line) != tc.busy {
			t.Error(tc.line)
		}
	}
}
