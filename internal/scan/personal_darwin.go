package scan

import "strings"

func init() { personalFiles = macPersonalFiles }

func userState(name string) string {
	switch name {
	case "cookies-wal", "cookies-shm", "login data-wal", "login data-shm", "login data", "login data for account", "cookies", "cookies-journal", "login data-journal", "local state", "web data", "places.sqlite", "cookies.sqlite":
		return "含浏览器个人资料"
	case "auth.json", "session-store.db", "state.vscdb", "state.vscdb.backup", "login.json", "session.json", "credentials.json", "credentials.toml", "storage-state.json", "storagestate.json", "storage_state.json", "token.json", "tokens.json", "cookies.json":
		return loginFile
	}
	// Playwright ships storage-state.md documentation inside its package.
	if strings.HasSuffix(name, ".json") && (strings.Contains(name, "storage-state") || strings.Contains(name, "storagestate") || strings.Contains(name, "storage_state")) {
		return "含登录状态"
	}
	return ""
}
