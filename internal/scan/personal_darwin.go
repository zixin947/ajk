package scan

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func init() { personalFiles = macPersonalFiles }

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
