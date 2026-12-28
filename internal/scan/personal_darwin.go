package scan

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/zixin947/ajk/internal/safety/check"
)

func init() { personalFiles = macPersonalFiles }

// A recovered staging folder is discovered as Build, even when the original
// was a dependency or test report. Its random name must not bypass the rules.
func macPersonalFiles(i Item) PersonalFiles {
	name := filepath.Base(i.Path)
	for staged(name) {
		name = name[1:strings.LastIndex(name, ".ajk-deleting-")]
	}
	if i.Kind == Build && name != filepath.Base(i.Path) {
		switch name {
		case "coverage", "htmlcov", "test-results", "TestResults", "playwright-report", "blob-report", "allure-results", "allure-report", ".pytest_cache", ".mypy_cache", ".ruff_cache", ".tox", ".nox", ".nyc_output":
			i.Kind = TestOutput
		default:
			if name == "node_modules" || environmentName(name) {
				i.Kind = Dependency
			}
		}
	}
	if i.Kind == TestOutput {
		return &testFiles{root: i.Path, name: name}
	}
	if i.Kind != Dependency {
		return nil
	}
	if name == "node_modules" {
		return nodeFiles{root: i.Path}
	}
	if environmentName(name) {
		return &environmentFiles{root: i.Path}
	}
	return nil
}

func userState(name string) string {
	switch name {
	case "cookies-wal", "cookies-shm", "login data-wal", "login data-shm", "login data", "login data for account", "cookies", "cookies-journal", "login data-journal", "local state", "web data", "places.sqlite", "cookies.sqlite":
		return "含浏览器个人资料"
	case "auth.json", "session.jsonl", "session-store.db", "state.vscdb", "state.vscdb.backup", "login.json", "session.json", "settings.json", "credentials.json", "credentials.toml", "config.toml", "storage-state.json", "storagestate.json", "storage_state.json", "history.json", "token.json", "tokens.json", "cookies.json":
		return "含登录状态、会话或个人设置"
	}
	// Playwright ships storage-state.md documentation inside its package.
	if strings.HasSuffix(name, ".json") && (strings.Contains(name, "storage-state") || strings.Contains(name, "storagestate") || strings.Contains(name, "storage_state")) {
		return "含登录状态"
	}
	if strings.HasSuffix(name, ".jsonl.gz") || strings.HasSuffix(name, ".jsonl") || strings.HasSuffix(name, ".jsonl.zst") || strings.HasSuffix(name, ".jsonl.zstd") || strings.HasSuffix(name, ".log") {
		return "含会话或日志"
	}
	return ""
}

type nodeFiles struct{ root string }

func (nodeFiles) Finish(context.Context) string { return "" }
func (n nodeFiles) Entry(path string, d os.DirEntry, inherited string) string {
	if inherited != "" {
		return inherited
	}
	name := strings.ToLower(d.Name())
	if d.IsDir() {
		switch name {
		case "session storage", "local storage", "indexeddb", ".auth":
			return "含浏览器个人资料或登录状态"
		}
	}
	if !d.Type().IsRegular() {
		return ""
	}
	if reason := userState(name); reason != "" {
		// Archive timestamps don't establish when a file was added. Only
		// ambiguous names can be package content. Login and browser data win.
		switch name {
		case "settings.json", "history.json", "session.json", "config.toml":
		case "tokens.json", "token.json":
			if designTokens(path, nodePackageFile(n.root, strings.TrimPrefix(path, n.root+"/"), false)) {
				return ""
			}
			return reason
		default:
			if !strings.HasSuffix(name, ".log") {
				return reason
			}
		}
		if nodePackageFile(n.root, strings.TrimPrefix(path, n.root+"/"), false) != "" {
			return ""
		}
		return reason
	}
	reason := check.Entry(name, true)
	if check.DatabaseName(name) != "" {
		reason = "依赖目录含数据库或旁文件"
	}
	if reason == "" {
		return ""
	}
	// Package examples need both an actual package boundary and an example
	// location. A package.json in an arbitrary user-data folder is not enough.
	rel := strings.TrimPrefix(path, n.root+"/")
	if !strings.Contains(rel, "/") {
		return reason
	}
	if nodePackageFile(n.root, rel, true) != "" {
		return ""
	}
	return reason
}

// Return the path relative to a verified package, or an empty string.
func nodePackageFile(root, rel string, requireExample bool) string {
	parts := strings.Split(rel, "/")
	start := 0
	for j, part := range parts[:len(parts)-1] {
		if part == "node_modules" {
			start = j + 1
		}
	}
	end := start + 1
	if strings.HasPrefix(parts[start], "@") {
		end++
	}
	if end >= len(parts) || strings.HasPrefix(parts[start], ".") {
		return ""
	}
	example := false
	for _, part := range parts[end : len(parts)-1] {
		switch strings.ToLower(part) {
		case "test", "tests", "__tests__", "__fixtures__", "fixtures", "fixture", "example", "examples", "samples", "sample", "testdata", "spec":
			example = true
		case "user-data", "userdata", "profile", "profiles", "default", "sessions", "logs", "backups", ".auth", ".claude", ".codex", ".gemini", ".copilot":
			return ""
		}
	}
	base := strings.ToLower(parts[len(parts)-1])
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	if requireExample && !example && stem != "test" && stem != "example" && stem != "sample" && stem != "demo" {
		return ""
	}
	pkg := filepath.Join(root, strings.Join(parts[:end], "/"))
	var manifest struct{ Name, Version string }
	if !readMetadataJSON(filepath.Join(pkg, "package.json"), &manifest) || manifest.Name != strings.Join(parts[start:end], "/") || manifest.Version == "" {
		return ""
	}
	return strings.Join(parts[end:], "/")
}

// Design systems ship token tables and schemas. Both the package boundary
// and the layout must match before opening even a small regular JSON file.
func designTokens(path, rel string) bool {
	switch rel {
	case "dist/json/tokens.json":
		var vars map[string]struct{ Prop string }
		if !readMetadataJSON(path, &vars) || len(vars) < 2 {
			return false
		}
		for _, v := range vars {
			if !strings.HasPrefix(v.Prop, "--") {
				return false
			}
		}
		return true
	case "es/version/token.json", "lib/version/token.json":
		var components map[string]struct {
			Global    []string
			Component map[string]json.RawMessage
		}
		if !readMetadataJSON(path, &components) || len(components) < 2 {
			return false
		}
		for _, c := range components {
			if c.Global == nil || c.Component == nil {
				return false
			}
		}
		return true
	case "schemas/token-types/token.json":
		var schema map[string]json.RawMessage
		if !readMetadataJSON(path, &schema) {
			return false
		}
		for field := range schema {
			switch field {
			case "$schema", "$id", "type", "title", "description", "properties", "required":
			default:
				return false
			}
		}
		var properties map[string]json.RawMessage
		return string(schema["$schema"]) == `"https://json-schema.org/draft/2020-12/schema"` && string(schema["type"]) == `"object"` && json.Unmarshal(schema["properties"], &properties) == nil && properties["value"] != nil
	}
	return false
}

func readMetadataJSON(path string, v any) bool {
	const max = 1 << 20
	st, e := os.Lstat(path)
	if e != nil || !st.Mode().IsRegular() || st.Size() > max || !realDir(filepath.Dir(path)) {
		return false
	}
	f, e := os.Open(path)
	if e != nil {
		return false
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, max+1))
	return e == nil && len(b) <= max && json.Unmarshal(b, v) == nil
}
