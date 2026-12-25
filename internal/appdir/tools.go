package appdir

import (
	"os"
	"path/filepath"
	"runtime"
)

// diskName gives a folder the name it has on the disk, where case is ignored.
var diskName func(path string) string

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
	result := map[string]string{"npm": filepath.Join(npm, "_cacache"), "yarn": filepath.Join(base, "yarn/v6"), "bun": filepath.Join(home, ".bun/install/cache"), "go": filepath.Join(base, "go-build"), "go-mod": filepath.Join(home, "go/pkg/mod"), "pip": filepath.Join(base, "pip")}
	if runtime.GOOS == "windows" {
		result["pip"] = filepath.Join(base, "pip/Cache")
		result["yarn"] = filepath.Join(base, "Yarn/Cache/v6")
	}
	for _, v := range []string{"v3", "v10", "v11"} {
		result["pnpm-"+v] = filepath.Join(pnpm, v)
	}
	if runtime.GOOS == "darwin" {
		result["uv"] = filepath.Join(home, ".cache/uv")
		result["brew"] = filepath.Join(base, "Homebrew")
		result["npx"] = filepath.Join(npm, "_npx")
	}
	baseNPM := filepath.Join(home, ".t3/caches/npm")
	for _, k := range []string{"npm-t3", "npm-t3-codex"} {
		d := baseNPM
		if k == "npm-t3-codex" {
			d = filepath.Join(d, "%40openai%2Fcodex")
		}
		if f, e := os.Lstat(filepath.Join(d, "_cacache")); e == nil && f.IsDir() {
			result[k] = filepath.Join(d, "_cacache")
			if runtime.GOOS == "windows" {
				break
			}
		}
		if runtime.GOOS == "darwin" {
			result["npx"+k[3:]] = filepath.Join(d, "_npx")
		}
	}
	if diskName != nil {
		for k, v := range result {
			result[k] = diskName(v)
		}
	}
	return result
}
