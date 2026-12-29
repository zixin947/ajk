package scan

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/zixin947/ajk/internal/safety/check"
)

// One decision per item, shared by the bulk walk, preflight and staged
// recheck. Structural failures and unverifiable manifests are never copies.
type artifactFiles struct {
	name       string
	bin, cargo bool
	files      PersonalFiles
	copies     retainedFiles
}

func macPersonalFiles(i Item) PersonalFiles {
	name, kind := i.contentIdentity()
	a := &artifactFiles{name: name}
	a.copies.root = i.Path
	a.copies.project = i.Project.Root
	switch {
	case kind == Build:
		a.cargo = name == "target" && marker(filepath.Dir(i.Path), "Cargo.toml")
		a.bin = name == "bin" && hasFile(filepath.Dir(i.Path), ".csproj", ".fsproj", ".vbproj")
	case kind == TestOutput:
		a.files = &testFiles{root: i.Path, name: name, copies: &a.copies}
	case kind == AgentCache && i.Agent == "opencode" && name == "node_modules":
		return &nodeFiles{root: i.Path} // no project copy can be assumed in the agent home
	case kind == Dependency && name == "node_modules":
		a.files = &nodeFiles{root: i.Path}
	case kind == Dependency && environmentName(name):
		a.files = &environmentFiles{root: i.Path, copies: &a.copies}
	default:
		return nil
	}
	return a
}

func (a *artifactFiles) Entry(path string, d os.DirEntry, reason string) string {
	if strings.EqualFold(d.Name(), ".env") {
		reason = "密钥或环境文件"
	}
	if !d.Type().IsRegular() {
		if reason != "" || a.files == nil {
			return reason
		}
		return a.files.Entry(path, d, reason)
	}
	if a.bin {
		return check.Entry(d.Name(), false)
	}
	if a.files != nil {
		reason = a.files.Entry(path, d, reason)
	} else {
		name := strings.ToLower(d.Name())
		rel := strings.TrimPrefix(strings.TrimPrefix(path, a.copies.root), "/")
		if reason == "" {
			reason = personalKind(name)
		}
		if reason != "" {
			if a.buildOutput(rel, name, reason) {
				return ""
			}
		} else if !finderFile(d) {
			if a.name == "__pycache__" && !strings.HasSuffix(name, ".pyc") || a.cargo && unexpectedCargoFile(rel) {
				reason = "文件位置不符合编译产物的目录结构"
			}
		}
	}
	if reason == "" || reason == unknownInstall || reason == unknownSource || check.Entry(d.Name(), false) != "" {
		return reason
	}
	if reason == "无法核实虚拟环境激活脚本" || reason == "虚拟环境激活脚本含密钥或密码设置" {
		return reason
	}
	return a.copies.add(path, reason)
}

func (a *artifactFiles) Finish(ctx context.Context) string {
	if a.bin {
		return checkBinFiles(ctx, a.copies.root)
	}
	if a.files != nil {
		if reason := a.files.Finish(ctx); reason != "" {
			return reason
		}
	}
	reason := a.copies.check(ctx)
	if reason != "" && staged(filepath.Base(a.copies.root)) && environmentName(a.name) {
		return "这是上次没删完的目录，" + reason + "。请先检查并备份需要的文件，再手动处理该目录"
	}
	return reason
}

const (
	media        = "含可能由你保存的影音、照片或文档"
	dataFile     = "含数据表或压缩包"
	databaseFile = "含数据库或旁文件"
)

var dbBackup = regexp.MustCompile(`\.(db3?|sqlite[23]?|duckdb|mdb|realm)(\.(bak|backup)|[-._][0-9]{4}-?[0-9]{2}-?[0-9]{2}([_-][0-9]{6})?)$`)

func personalKind(name string) string {
	if reason := userState(name); reason != "" {
		return reason
	}
	if name == "pg_version" || check.DatabaseName(name) != "" || dbBackup.MatchString(name) {
		return databaseFile
	}
	base := strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(name, "-wal"), "-shm"), "-journal")
	switch filepath.Ext(base) {
	case ".mdb", ".accdb", ".duckdb", ".sqlite2", ".s3db", ".db2", ".db4", ".sqlitedb", ".realm", ".rdb", ".dbf":
		return databaseFile
	}
	switch name {
	case ".envrc", ".netrc", ".npmrc", ".pypirc", ".pgpass", "id_dsa", "authorized_keys", "known_hosts", "service-account.json", "access_token.json", "auth-state.json", "secrets.json", "secrets.toml", "oauth.json", "login data for account-journal", "login data for account-wal", "login data for account-shm", "web data-journal", "web data-wal", "web data-shm":
		return "含登录状态、会话或个人设置"
	}
	if strings.HasSuffix(name, ".json") && (strings.HasPrefix(name, "client_secret_") || strings.HasPrefix(name, "service-account-")) {
		return "含登录状态、会话或个人设置"
	}
	switch filepath.Ext(name) {
	case ".kdbx", ".kdb", ".ppk", ".gpg", ".asc", ".p8", ".jceks", ".der", ".mobileprovision", ".ovpn", ".env", ".keychain", ".keychain-db":
		return "密钥或环境文件"
	case ".mp3", ".m4a", ".ogg", ".oga", ".aac", ".wav", ".flac", ".opus", ".wma", ".aiff", ".aif", ".amr", ".caf", ".m4b",
		".avi", ".mp4", ".webm", ".mkv", ".m4v", ".mov", ".mpg", ".mpeg", ".3gp", ".flv", ".wmv", ".m2ts",
		".jpg", ".jpeg", ".jpe", ".jfif", ".png", ".apng", ".gif", ".bmp", ".webp", ".heic", ".heif", ".avif", ".tif", ".tiff", ".dng", ".raw", ".arw", ".cr2", ".cr3", ".nef", ".orf", ".raf", ".rw2", ".psd",
		".doc", ".docx", ".docm", ".ppt", ".pptx", ".pptm", ".xls", ".xlsx", ".xlsm", ".xlsb", ".odt", ".ods", ".odp", ".rtf", ".pdf", ".pages", ".numbers", ".keynote", ".wps", ".epub":
		return media
	case ".csv", ".tsv", ".parquet", ".feather", ".zip", ".7z", ".rar", ".tar", ".gz", ".tgz", ".xz", ".bz2", ".zst":
		return dataFile
	}
	return ""
}

// Tool scratch space often contains copies of arbitrary web responses,
// traces and reports. Keep the separate login and media checks.
func transientReason(reason, name string) string {
	if reason == dataFile || reason == "含会话或日志" && strings.HasSuffix(name, ".log") {
		return ""
	}
	return reason
}

// Cargo has fixed slots inside a profile, but no fixed inventory at the top
// of target. Only check these two profiles in a real Cargo project.
func unexpectedCargoFile(rel string) bool {
	profile, rest, ok := strings.Cut(rel, "/")
	if !ok || profile != "debug" && profile != "release" {
		return false
	}
	dir, _, nested := strings.Cut(rest, "/")
	if !nested {
		switch filepath.Ext(rest) {
		case ".txt", ".md", ".toml", ".yaml", ".yml", ".json", ".sh", ".command", ".py", ".rs", ".js", ".ts":
			return true
		}
		return false
	}
	switch dir {
	case ".fingerprint", "build", "deps", "examples", "incremental", "bundle", "resources", "native", "wbuild":
		return false
	}
	return !strings.HasSuffix(dir, ".dSYM") && !strings.HasSuffix(dir, ".app")
}

var (
	imageCache = regexp.MustCompile(`^cache/images/[a-zA-Z0-9_-]{43}/[0-9]+\.[0-9]+\.[a-zA-Z0-9_-]+\.[a-zA-Z0-9_-]+\.(avif|webp|jpg|jpeg|png|gif)$`)
	viteAsset  = regexp.MustCompile(`[-.]([A-Za-z0-9_-]{8})\.(png|webp|avif|gif|jpe?g|mp4|webm|mp3|wav|pdf)$`)
	astroAsset = regexp.MustCompile(`^(_astro|\.astro/assets)/[^/]+\.[A-Za-z0-9_-]{8}_[A-Za-z0-9_-]+\.(png|webp|avif|gif|jpe?g)$`)
)

func hashedAsset(rel string) bool {
	base := filepath.Base(rel)
	m := viteAsset.FindStringSubmatch(base)
	if m == nil || strings.HasPrefix(strings.ToUpper(base), "IMG-") {
		return false
	}
	hash := m[1]
	return strings.ContainsAny(hash, "0123456789") || strings.ToUpper(hash) != hash && strings.ToLower(hash) != hash
}

func (a *artifactFiles) buildOutput(rel, name, reason string) bool {
	if (a.name == "target" && strings.HasPrefix(rel, "site/jacoco/")) || (a.name == "build" && strings.HasPrefix(rel, "reports/jacoco/")) {
		return name == "jacoco.csv" || strings.Contains(rel, "/jacoco-resources/") && strings.HasSuffix(name, ".gif")
	}
	switch a.name {
	case ".build":
		return check.DatabaseName(rel) == "build.db"
	case "target":
		return strings.HasPrefix(rel, "doc/static.files/favicon-") && strings.HasSuffix(name, ".png") || a.cargo && name == "config.log" && strings.Contains(rel, "/out/build/")
	case ".parcel-cache":
		return rel == "data.mdb" || rel == "lock.mdb"
	case ".turbo":
		return strings.HasPrefix(rel, "turbo-") && !strings.Contains(rel, "/") && strings.HasSuffix(name, ".log")
	case ".next":
		return rel == "dev/logs/next-development.log" || reason == media && (imageCache.MatchString(rel) || strings.HasPrefix(rel, "static/media/") && hashedAsset(rel))
	case "build":
		if strings.HasPrefix(rel, "generated/res/") || strings.HasPrefix(rel, "intermediates/") {
			switch filepath.Ext(name) {
			case ".png", ".webp", ".jpg":
				return true
			}
		}
		fallthrough
	case "dist", "out", "storybook-static", ".nuxt", ".output", ".svelte-kit", "cache":
		assets := strings.HasPrefix(rel, "assets/") || strings.Contains(rel, "/_app/") ||
			strings.Contains(rel, "/_nuxt/") || strings.HasPrefix(rel, "_next/static/media/")
		return reason == media && (astroAsset.MatchString(rel) || assets && hashedAsset(rel))
	}
	return false
}
