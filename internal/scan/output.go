package scan

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/zixin947/ajk/internal/safety/check"
)

const TestOutput Kind = "test-output"

func (k Kind) BuildLike() bool { return k == Build || k == TestOutput }

const cacheSignature = "Signature: 8a477f597d28d172789f06886806bc55"

// Never use a symlink (including intermediate components) as evidence.
func marker(root string, names ...string) bool {
	for _, name := range names {
		path := filepath.Join(root, name)
		if f, e := os.Lstat(path); e == nil && f.Mode().IsRegular() && realDir(filepath.Dir(path)) {
			return true
		}
	}
	return false
}
func tagged(dir string) (bool, bool) {
	path := filepath.Join(dir, "CACHEDIR.TAG")
	if _, err := os.Lstat(path); os.IsNotExist(err) {
		return false, true
	}
	if !marker(dir, "CACHEDIR.TAG") {
		return true, false
	}
	f, e := os.Open(path)
	if e != nil {
		return true, false
	}
	defer f.Close()
	var b [len(cacheSignature)]byte
	_, e = io.ReadFull(f, b[:])
	return true, e == nil && string(b[:]) == cacheSignature
}
func hasFile(dir string, suffixes ...string) bool {
	if !realDir(dir) {
		return false
	}
	entries, _ := os.ReadDir(dir)
	for _, d := range entries {
		for _, s := range suffixes {
			if strings.HasSuffix(d.Name(), s) && marker(dir, d.Name()) {
				return true
			}
		}
	}
	return false
}

func output(path string) (Kind, bool) { return outputContext(context.Background(), path) }
func outputContext(ctx context.Context, path string) (Kind, bool) {
	name := filepath.Base(path)
	parent := filepath.Dir(path)
	kind := TestOutput
	generic := false
	var ok bool
	switch name {
	case ".pytest_cache", ".ruff_cache", ".mypy_cache":
		present, valid := tagged(path)
		return kind, valid && (present || name == ".pytest_cache" && marker(path, "v/cache/nodeids") || name == ".mypy_cache" && marker(parent, "mypy.ini", ".mypy.ini"))
	case ".nyc_output":
		ok = hasFile(path, ".json")
	case "playwright-report":
		ok = marker(path, "index.html") && (marker(parent, "playwright.config.ts", "playwright.config.js", "playwright.config.mjs", "playwright.config.mts") || realDir(filepath.Join(path, "data")) || containsText(path, "index.html", "playwrightReportBase64"))
	case "blob-report":
		ok = hasFile(path, ".zip") && marker(parent, "playwright.config.ts", "playwright.config.js", "playwright.config.mjs", "playwright.config.mts")
	case ".tox":
		ok = marker(parent, "tox.ini", "tox.toml") || containsText(parent, "pyproject.toml", "[tool.tox")
	case ".nox":
		ok = marker(parent, "noxfile.py")
	case "coverage":
		generic = true
		ok = marker(path, "lcov.info", "coverage-final.json", "clover.xml", "coverage-summary.json")
	case "htmlcov":
		generic = true
		ok = marker(path, "index.html") && marker(path, "status.json")
	case "test-results":
		generic = true
		ok = marker(path, ".last-run.json")
	case "TestResults":
		generic = true
		ok = hasFile(path, ".trx")
	case "allure-results":
		generic = true
		ok = hasFile(path, "-result.json", "-container.json")
	case "allure-report":
		generic = true
		ok = marker(path, "index.html") && marker(path, "widgets/summary.json")
	case "storybook-static":
		kind = Build
		ok = marker(path, "iframe.html") && marker(path, "index.html")
	case ".svelte-kit":
		kind = Build
		ok = marker(parent, "svelte.config.js", "svelte.config.ts", "svelte.config.mjs") && marker(path, "tsconfig.json")
	case ".nuxt":
		kind = Build
		ok = marker(path, "nuxt.d.ts", "nuxt.json")
	case ".output":
		kind = Build
		ok = marker(path, "nitro.json") && marker(parent, "nuxt.config.ts", "nuxt.config.js", "nuxt.config.mjs")
	case ".parcel-cache":
		kind = Build
		ok = marker(path, "data.mdb") && marker(parent, "package.json")
	case "cache":
		if filepath.Base(parent) != ".angular" {
			return "", false
		}
		kind = Build
		ok = marker(filepath.Dir(parent), "angular.json")
	case "out":
		generic = true
		kind = Build
		ok = marker(parent, "next.config.js", "next.config.mjs", "next.config.ts", "next.config.cjs") && realDir(filepath.Join(path, "_next"))
	case "bin", "obj":
		generic = true
		kind = Build
		if !hasFile(parent, ".csproj", ".fsproj", ".vbproj") {
			return kind, false
		}
		if name == "obj" {
			ok = marker(path, "project.assets.json")
		} else {
			for _, config := range []string{"Debug", "Release"} {
				d := filepath.Join(path, config)
				if !realDir(d) {
					continue
				}
				entries, _ := os.ReadDir(d)
				for _, v := range entries {
					if v.IsDir() && hasFile(filepath.Join(d, v.Name()), ".deps.json") {
						ok = true
						break
					}
				}
			}
		}
	case ".build":
		kind = Build
		ok = marker(parent, "Package.swift") && marker(path, "build.db", "workspace-state.json")
	default:
		return "", false
	}
	if !ok || !realDir(path) {
		return kind, false
	}
	if _, valid := tagged(path); !valid {
		return kind, false
	}
	if generic {
		if outsideRepo != nil && outsideRepo(parent) {
			return kind, false
		}
		_, e := git(ctx, parent, "check-ignore", "-q", "--", name+"/")
		return kind, e == nil
	}
	return kind, true
}
func containsText(dir, name, needle string) bool {
	if !marker(dir, name) {
		return false
	}
	f, e := os.Open(filepath.Join(dir, name))
	if e != nil {
		return false
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, 2<<20))
	return e == nil && strings.Contains(string(b), needle)
}
func (i Item) OutputValid() bool { return i.OutputValidContext(context.Background()) }
func (i Item) OutputValidContext(ctx context.Context) bool {
	if platformValid != nil {
		if valid, known := platformValid(i); known {
			return valid
		}
	}
	if !i.Kind.BuildLike() {
		return true
	}
	k, ok := outputContext(ctx, i.Path)
	if k == "" {
		return i.Kind != TestOutput
	}
	return ok && k == i.Kind
}
func (i *Item) EntryReason(name string) string {
	if i.DirectCleanup() {
		if i.Tool == "cargo-checkouts" && name == ".git" {
			return ""
		}
		if i.Tool == "xcode-derived" && (name == "build.db" || name == "build.db-shm" || name == "build.db-wal") {
			return ""
		}
		n := strings.ToLower(name)
		switch n {
		case "auth.json", "credentials.json", "credentials.toml", "login.json", "settings.json", "config.toml", "cookies", "cookies-journal", "local storage", "session storage", "indexeddb", "memory.md", "history.json", "id_rsa", "id_dsa", "id_ed25519", "id_ecdsa":
			return "含可能的用户数据"
		}
		base := strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(n, "-wal"), "-shm"), "-journal")
		switch filepath.Ext(base) {
		case ".db", ".sqlite", ".sqlite3", ".db3", ".jsonl", ".log", ".mdb", ".kdbx", ".pfx", ".der", ".gpg", ".asc", ".env":
			return "含可能的用户数据"
		}
		return check.Entry(name, true)
	}
	if i.Kind == TestOutput {
		n := strings.ToLower(name)
		if filepath.Base(i.Path) == "coverage" {
			switch filepath.Ext(n) {
			case ".go", ".py", ".ts", ".tsx", ".rs", ".java", ".cs", ".swift", ".sh":
				return "含源码文件"
			}
		}
		if strings.Contains(n, "storagestate") || strings.Contains(n, "storage-state") || n == "auth.json" || n == ".auth" || strings.HasSuffix(n, ".webm") || strings.HasSuffix(n, ".mp4") || strings.HasSuffix(n, ".mov") {
			return "含录像或登录状态"
		}
	}
	if i.Kind == Build && filepath.Base(i.Path) == "bin" {
		switch strings.ToLower(filepath.Ext(name)) {
		case ".py", ".sh", ".bat", ".cmd", ".ps1", ".js", ".rb":
			return "含用户脚本"
		}
	}
	return check.Entry(name, i.Kind.BuildLike())
}
