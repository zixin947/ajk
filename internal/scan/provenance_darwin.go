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
	name   string
	bin    bool
	files  PersonalFiles
	copies retainedFiles
}

func macPersonalFiles(i Item) PersonalFiles {
	name, kind := i.contentIdentity()
	a := &artifactFiles{name: name}
	a.copies.root = i.Path
	a.copies.project = i.Project.Root
	switch {
	case kind == Build:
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
		if reason != "" && a.buildOutput(rel, name, reason) {
			return ""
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
	sourceCode   = "含源码文件或脚本"
	databaseFile = "含数据库或旁文件"
)

func personalKind(name string) string {
	if reason := userState(name); reason != "" {
		return reason
	}
	if check.DatabaseName(name) != "" {
		return databaseFile
	}
	base := strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(name, "-wal"), "-shm"), "-journal")
	switch filepath.Ext(base) {
	case ".mdb", ".accdb", ".duckdb", ".sqlite2", ".s3db", ".db2", ".db4", ".sqlitedb", ".realm", ".rdb", ".dbf":
		return databaseFile
	}
	switch name {
	case ".netrc", ".npmrc", ".pypirc", ".pgpass", "id_dsa", "authorized_keys", "known_hosts", "service-account.json", "access_token.json", "auth-state.json", "secrets.json", "secrets.toml", "oauth.json", "login data for account-journal", "login data for account-wal", "login data for account-shm", "web data-journal", "web data-wal", "web data-shm":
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
	case ".sh", ".bash", ".zsh", ".fish", ".ksh", ".csh", ".bat", ".cmd", ".ps1", ".psm1", ".command", ".applescript", ".scpt", ".py", ".pyw", ".ipynb", ".rb", ".pl", ".php", ".lua", ".sql", ".r", ".jl", ".ex", ".exs", ".scala", ".groovy", ".gradle", ".dart", ".kt", ".kts", ".java", ".cs", ".fs", ".vb", ".swift", ".m", ".mm", ".c", ".h", ".cc", ".hpp", ".cpp", ".cxx", ".go", ".rs", ".ts", ".tsx", ".cts", ".mts", ".vue", ".svelte", ".jsx", ".js", ".mjs", ".cjs":
		return sourceCode
	}
	return ""
}

var (
	cargoOutput = regexp.MustCompile(`^([^/]+/)?[^/]+/build/[A-Za-z0-9_-]+-[a-f0-9]{16}/out/`)
	imageCache  = regexp.MustCompile(`^cache/images/[a-zA-Z0-9_-]{43}/[0-9]+\.[0-9]+\.[a-zA-Z0-9_-]+\.[a-zA-Z0-9_-]+\.(avif|webp|jpg|jpeg|png|gif)$`)
	viteAsset   = regexp.MustCompile(`(^|/)[^/]+[-.][A-Za-z0-9_-]{8,}\.(png|webp|avif|gif|jpe?g|mp4|webm|mp3|wav|pdf)$`)
	netSource   = regexp.MustCompile(`^(Debug|Release)/[^/]+/(.*/)?([^/]+\.(AssemblyInfo|AssemblyAttributes|GlobalUsings|g|g\.i)\.(cs|fs|vb)|.*\.razor\.g\.cs)$`)
)

func javascript(name string) bool {
	switch filepath.Ext(name) {
	case ".js", ".cjs", ".mjs":
		return true
	}
	return false
}

func (a *artifactFiles) buildOutput(rel, name, reason string) bool {
	ext := filepath.Ext(name)
	switch a.name {
	case ".build":
		return check.DatabaseName(rel) == "build.db" || strings.HasSuffix(name, "-swift.h") && strings.Contains(rel, ".build/") || strings.Contains(rel, ".build/DerivedSources/") && ext == ".swift"
	case "target":
		if reason != sourceCode {
			return false
		}
		switch ext {
		case ".c", ".cc", ".cpp", ".h", ".hpp", ".rs", ".cxx", ".m", ".mm", ".sh", ".py", ".js", ".mjs", ".ts":
			if ext == ".js" && strings.HasPrefix(rel, "doc/") {
				return true
			}
			return cargoOutput.MatchString(rel) && marker(filepath.Dir(a.copies.root), "Cargo.toml")
		case ".java", ".kt":
			return strings.HasPrefix(rel, "generated-sources/") || strings.HasPrefix(rel, "generated-test-sources/")

		}
	case "obj":
		return netSource.MatchString(rel)
	case ".parcel-cache":
		return rel == "data.mdb" || rel == "lock.mdb"
	case ".turbo":
		return strings.HasPrefix(rel, "turbo-") && !strings.Contains(rel, "/") && ext == ".log"
	case ".next":
		if reason == media && imageCache.MatchString(rel) {
			return true
		}
		if strings.HasPrefix(rel, "types/") || strings.HasPrefix(rel, "dev/types/") {
			return ext == ".ts"
		}
		if strings.HasPrefix(rel, "static/media/") && viteAsset.MatchString(rel) {
			return true
		}
		return javascript(name) && (strings.HasPrefix(rel, "server/") || strings.HasPrefix(rel, "static/") || strings.HasPrefix(rel, "standalone/") || strings.HasPrefix(rel, "dev/") || strings.HasPrefix(rel, "build/") || strings.HasSuffix(name, "manifest.js") || rel == "required-server-files.js")
	case "build":
		if strings.HasPrefix(rel, "generated/") || strings.HasPrefix(rel, "intermediates/") {
			switch ext {
			case ".java", ".kt", ".cpp", ".h", ".c", ".js", ".png", ".webp", ".jpg":
				return true
			}
		}
		fallthrough
	case "dist", "out", "storybook-static", ".nuxt", ".output", ".svelte-kit", "cache":
		if javascript(name) || strings.HasSuffix(name, ".d.ts") {
			return true
		}
		if a.name == ".nuxt" && (ext == ".ts" || ext == ".vue") {
			return true
		}
		if a.name == ".svelte-kit" && (ext == ".svelte" || ext == ".ts") && strings.HasPrefix(rel, "generated/") {
			return true
		}
		return reason == media && (strings.HasPrefix(rel, "assets/") || strings.Contains(rel, "/_app/") || strings.Contains(rel, "/_nuxt/") || strings.HasPrefix(rel, "_next/static/media/")) && viteAsset.MatchString(rel)
	case ".dart_tool":
		return ext == ".dart" && (strings.HasPrefix(rel, "build/") || strings.HasPrefix(rel, "flutter_build/"))
	}
	return false
}
