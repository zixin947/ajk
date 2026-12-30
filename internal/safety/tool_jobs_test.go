package safety

import "testing"

func TestBuildProcesses(t *testing.T) {
	for _, tc := range []struct {
		tool, line string
		busy       bool
	}{
		{"uv", "uv pip install --offline demo", true},
		{"bun", "bunx --bun vite build", true},
		{"pip", "pip --retries 3 install demo", true},
		{"pip", "pip --proxy example.invalid install demo", true},
		{"pip", "pip --log install list", false},
		{"pip", "pip --timeout 60 install demo", true},
		{"pip", "pip --timeout=60 install demo", true},
		{"uv", "uv sync", true},
		{"uv", "uv pip list", false},
		{"go", "go list ./...", true},
		{"pnpm-v10", "pnpx service", true},
		{"pnpm-v11", "pnx tool", true},
		{"pnpm-v11", "pnpm-native install", true},
		{"pnpm-v11", "node /bin/pnpm.mjs --filter app add", true},
		{"pnpm-v11", "pn -F project install", true},
		{"pnpm-v11", "pnpm -w add pkg", true},
		{"pnpm-v11", "pnpm -w start", false},
		{"npm", "npm -w app install", true},
		{"npm", "npm audit fix", true},
		{"npm", "npm audit", false},
		{"npm", "npm init", true},
		{"npm", "node --max-old-space-size=4096 npm ci", true},
		{"npm", "node -e npm ci", false},
		{"pip", "python -I -m pip install", true},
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
		{"npm", "npx create-x", true},
		{"npm", "npx server", false},
		{"npm", "npm create vite", true},
		{"npm", "npm it", true},
		{"npm", "npm install-test", true},
		{"npm", "npm un pkg", true},
		{"pnpm-v11", "pnpm import", true},
		{"pnpm-v11", "pnpm deploy out", true},
		{"go", "/x/pkg/tool/darwin_arm64/asm -p x", true},
		{"go", "/x/pkg/tool/darwin_arm64/vet x", true},
		{"go-mod", "go mod why", true},
		{"go-mod", "gopls", false},
		{"uv", "uvx mcp", true},
		{"uv", "uv run x.py", true},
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
