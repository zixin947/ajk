package appdir

import (
	"path/filepath"
	"runtime"
)

// Only admit standard per-user locations. Never trust arbitrary environment overrides.
func ToolCaches(home string) map[string]string {
	base := filepath.Join(home, ".cache")
	pnpm := filepath.Join(home, ".local/share/pnpm/store")
	npm := filepath.Join(home, ".npm")
	if runtime.GOOS == "darwin" {
		base = filepath.Join(home, "Library/Caches")
		pnpm = filepath.Join(home, "Library/pnpm/store")
	}
	if runtime.GOOS == "windows" {
		base = filepath.Join(home, "AppData/Local")
		npm = filepath.Join(base, "npm-cache")
		pnpm = filepath.Join(base, "pnpm/store")
	}
	result := map[string]string{"npm": npm, "yarn": filepath.Join(base, "yarn/v6"), "bun": filepath.Join(home, ".bun/install/cache"), "go": filepath.Join(base, "go-build"), "go-mod": filepath.Join(home, "go/pkg/mod"), "pip": filepath.Join(base, "pip")}
	if runtime.GOOS == "windows" {
		result["pip"] = filepath.Join(base, "pip/Cache")
		result["yarn"] = filepath.Join(base, "Yarn/Cache/v6")
	}
	for _, v := range []string{"v3", "v10", "v11"} {
		result["pnpm-"+v] = filepath.Join(pnpm, v)
	}
	return result
}
