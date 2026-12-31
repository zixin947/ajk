package scan

import (
	"context"

	"os"
	"path/filepath"
	"regexp"
	"strings"
)

func tempBlock(path string) string {
	name := filepath.Base(path)
	if strings.HasPrefix(filepath.Base(filepath.Dir(path)), "archive-v") {
		return "uv-wheel"
	}
	switch name {
	case "content-v2":
		if filepath.Base(filepath.Dir(path)) == "_cacache" {
			return "npm-content"
		}
	case "_cacache":
		return "npm"
	case "http-v2":
		return "pip"
	case "node_modules":
		return "node"
	case "cache":
		if filepath.Base(filepath.Dir(path)) == "registry" {
			return "cargo"
		}
	case "target":
		return "rust"
	case ".venv", "venv":
		return "venv"
	case ".next", ".turbo":
		return "build"
	case "go-build", "build-cache", "gocache":
		return "go"
	case "mod", "gomodcache":
		return "mod"
	}
	if strings.HasPrefix(name, "archive-v") {
		return "uv"
	}
	return ""
}

var npmContent = regexp.MustCompile(`^content-v2/sha512/[a-f0-9]{2}/[a-f0-9]{2}/[a-f0-9]{124}$`)

func blockShape(kind, path string) bool {
	switch kind {
	case "node":
		return marker(path, ".package-lock.json", ".modules.yaml") || marker(filepath.Dir(path), "package-lock.json", "pnpm-lock.yaml", "yarn.lock")
	case "venv":
		return marker(path, "pyvenv.cfg") && realDir(filepath.Join(path, "lib")) && realDir(filepath.Join(path, "bin"))
	case "uv-wheel":
		return blockShape("uv", filepath.Dir(path))
	case "uv":
		return marker(filepath.Dir(path), "CACHEDIR.TAG") && realDir(filepath.Join(filepath.Dir(path), "wheels-v5"))
	case "npm-content":
		return realDir(filepath.Join(path, "sha512"))
	case "npm":
		return realDir(filepath.Join(path, "content-v2", "sha512"))
	case "cargo":
		return filepath.Base(filepath.Dir(path)) == "registry"
	case "mod":
		return realDir(filepath.Join(path, "cache", "download"))
	case "rust":
		return marker(path, ".rustc_info.json") && marker(filepath.Dir(path), "Cargo.toml")
	case "build":
		return marker(filepath.Dir(path), "package.json") && realDir(filepath.Join(path, "cache"))
	}
	return kind != ""
}

func tempTracked(ctx context.Context, path, root string) bool {
	for p := filepath.Dir(path); contains(root, p); p = filepath.Dir(p) {
		if _, e := os.Lstat(filepath.Join(p, ".git")); !os.IsNotExist(e) {
			if e != nil || !realDir(filepath.Join(p, ".git")) {
				return true
			}
			rel, _ := filepath.Rel(p, path)
			out, err := git(ctx, p, "ls-files", "--", rel)
			return err != nil || out != ""
		}
	}
	return false
}
