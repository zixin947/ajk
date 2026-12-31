package scan

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/zixin947/ajk/internal/safety/check"
)

// One decision per item, shared by the bulk walk, preflight and staged
// recheck. Package metadata can only explain an already sensitive file.
type artifactFiles struct {
	name         string
	bin          bool
	files        PersonalFiles
	copies       retainedFiles
	confirmation atomic.Bool
	unattended   bool
}

func macPersonalFiles(i Item, treeReason *string) PersonalFiles {
	name, kind := i.contentIdentity()
	a := &artifactFiles{name: name, unattended: i.Unattended}
	a.copies.root = i.Path
	a.copies.project = i.Project.Root
	a.copies.treeReason = treeReason
	switch {
	case kind == Worktree:
		return &checkoutFiles{root: i.Path}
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
	switch strings.ToLower(filepath.Ext(d.Name())) {
	case ".pem", ".cer", ".crt":
		if (reason == "" || reason == "密钥或环境文件") && publicCertificate(path, strings.TrimPrefix(path, a.copies.root+"/")) {
			// Main checks key names throughout build/test output, but only
			// at the top level of a dependency. Never expand unattended plans.
			if reason != "" || filepath.Dir(path) == a.copies.root && check.Entry(d.Name(), true) != "" {
				if a.unattended {
					return "证书需要手动确认"
				}
				a.confirmation.Store(true)
			}
			return ""
		}
	}
	if a.files != nil {
		reason = a.files.Entry(path, d, reason)
	} else {
		name := strings.ToLower(d.Name())
		if a.name == "__pycache__" && strings.HasSuffix(name, ".pyc") {
			reason = dependencyKind(name)
		} else if reason == "" {
			reason = outputKind(name)
			// Only waive the additional personal-file heuristics. Existing
			// build, ownership, key and nested repository checks still apply.
			if (reason == media || strings.HasSuffix(name, ".csv")) && bundledResource(strings.TrimPrefix(path, a.copies.root+"/"), a.copies.root) {
				if bundledMaterial(name) {
					a.confirmation.Store(true)
					return ""
				}
				if reason == "" {
					reason = dataFile // do not treat a CSV in a bundle as a generated report
				}
			}
		}
		if reason == databaseFile && a.buildDatabase(strings.TrimPrefix(path, a.copies.root+"/")) {
			return ""
		}
	}
	if reason == "" || check.Entry(d.Name(), false) != "" {
		return reason
	}
	if reason == "虚拟环境激活脚本含密钥或密码设置" || reason == looseScript {
		return reason
	}
	return a.copies.add(path, reason)
}

func (a *artifactFiles) interactiveOnly() bool { return a.confirmation.Load() }

func bundledResource(rel, root string) bool {
	app, _, ok := strings.Cut(rel, ".app/Contents/")
	if !ok || app == "" || strings.HasSuffix(app, "/") {
		return false
	}
	for _, dir := range strings.Split(app, "/") {
		if dir == "node_modules" || environmentName(dir) {
			return false
		}
	}
	contents := filepath.Join(root, app+".app", "Contents")
	return marker(contents, "Info.plist") || realDir(filepath.Join(contents, "MacOS"))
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
	dataFile     = "含数据表"
	loginFile    = "含登录资料或凭据"
	looseScript  = "依赖目录最外层含脚本或笔记"
	databaseFile = "含数据库或旁文件"
)

var dbBackup = regexp.MustCompile(`\.(db3?|sqlite[23]?|duckdb|mdb|realm)(\.(bak|backup)|[-._][0-9]{4}-?[0-9]{2}-?[0-9]{2}([_-][0-9]{6})?)$`)

func looseFile(name string) string {
	switch filepath.Ext(name) {
	case ".py", ".ipynb", ".sh", ".js", ".ts", ".md":
		return looseScript
	}
	return ""
}

// Most installed files are code. Check package metadata only for names
// that could hold credentials, data or personal media.
func dependencyKind(name string) string {
	switch filepath.Ext(name) {
	case ".js", ".mjs", ".jsx", ".cjs", ".ts", ".tsx", ".mts", ".cts", ".map", ".css", ".h", ".hpp", ".cc", ".c", ".cpp", ".go", ".py", ".pyc":
		if !strings.HasPrefix(name, ".env.") && !strings.HasPrefix(name, "id_") {
			return ""
		}
	}
	if reason := check.Entry(name, true); reason != "" {
		return reason
	}
	return personalKind(name)
}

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
		return loginFile
	}
	if strings.HasSuffix(name, ".json") && (strings.HasPrefix(name, "client_secret_") || strings.HasPrefix(name, "service-account-")) {
		return loginFile
	}
	switch filepath.Ext(name) {
	case ".crt", ".cer", ".kdbx", ".kdb", ".ppk", ".gpg", ".asc", ".p8", ".jceks", ".der", ".mobileprovision", ".ovpn", ".env", ".keychain", ".keychain-db":
		return "密钥或环境文件"
	case ".jpg", ".jpeg", ".jpe", ".jfif", ".png", ".apng", ".gif", ".bmp", ".webp", ".heic", ".heif", ".avif", ".tif", ".tiff", ".dng", ".raw", ".arw", ".cr2", ".cr3", ".nef", ".orf", ".raf", ".rw2", ".psd",
		".xls", ".xlsx", ".xlsm", ".xlsb", ".ods", ".numbers":
		return media
	case ".csv", ".tsv", ".parquet", ".feather":
		return dataFile
	}
	if bundledMaterial(name) {
		return media
	}
	return ""
}

func bundledMaterial(name string) bool {
	switch filepath.Ext(name) {
	case ".mp3", ".m4a", ".ogg", ".oga", ".aac", ".wav", ".flac", ".opus", ".wma", ".aiff", ".aif", ".amr", ".caf", ".m4b",
		".avi", ".mp4", ".webm", ".mkv", ".m4v", ".mov", ".mpg", ".mpeg", ".3gp", ".flv", ".wmv", ".m2ts",
		".doc", ".docx", ".docm", ".ppt", ".pptx", ".pptm", ".odt", ".odp", ".rtf", ".pdf", ".pages", ".keynote", ".wps", ".epub":
		return true
	}
	return false
}

func ordinaryImage(name string) bool {
	switch filepath.Ext(name) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".ico", ".bmp", ".avif":
		return true
	}
	return false
}

// Match the complete camera name (including a numbered copy), so a
// bundler hash or image width after the counter doesn't look like an original.
var photoName = regexp.MustCompile(
	`^((_?dsc[fn]?|_mg|img_e|img|mvimg|pxl|dji|gopr)[ _-]?\d{4,}|p\d{7}` +
		`|((mvimg|img|pxl)[ _-]?)?20\d{6}(_\d{6,9}|-wa\d+))( ?\(\d+\)| copy| 拷贝|副本|-edited|~\d+|\.mp|[ _]\d+|-collage)?\.[^.]+$` +
		`|^(截屏|屏幕截图|屏幕快照|screen ?shot)[ _-]?20\d{2,}[ ._年-]`)

// Builds and reports routinely emit images and CSVs. Dependencies keep
// their separate package checks, including for these formats.
func outputKind(name string) string {
	if ordinaryImage(name) {
		if photoName.MatchString(name) {
			return media
		}
		return ""
	}
	if strings.HasSuffix(name, ".csv") {
		return ""
	}
	return personalKind(name)
}

func (a *artifactFiles) buildDatabase(rel string) bool {
	switch a.name {
	case ".build":
		return check.DatabaseName(rel) == "build.db"
	case "cache":
		return filepath.Base(filepath.Dir(a.copies.root)) == ".angular" && check.DatabaseName(strings.ToLower(filepath.Base(rel))) == "angular-compiler.db"
	case ".parcel-cache":
		return rel == "data.mdb" || rel == "lock.mdb"
	}
	return false
}

// A checkout can contain agent state outside recognized outputs. A matching
// name in a clean tracked fixture is reproducible from the retained commit.
type checkoutFiles struct {
	root       string
	mu         sync.Mutex
	candidates []string
}

func (c *checkoutFiles) Finish(ctx context.Context) string {
	if len(c.candidates) == 0 {
		return ""
	}
	const keep = "含本地登录资料、浏览器数据或 Agent 设置"
	if len(c.candidates) > 256 {
		return keep
	}
	if _, err := git(ctx, c.root, append([]string{"ls-files", "--error-unmatch", "-z", "--"}, c.candidates...)...); err != nil {
		return keep
	}
	if out, err := git(ctx, c.root, append([]string{"status", "--porcelain=v2", "-z", "--no-renames", "--"}, c.candidates...)...); err != nil || out != "" {
		return keep
	}
	return ""
}

func (c *checkoutFiles) Entry(path string, d os.DirEntry, reason string) string {
	if reason == "" && d.IsDir() {
		switch strings.ToLower(filepath.Base(filepath.Dir(path))) {
		case ".claude", ".codex", ".cursor", ".opencode", ".t3":
			switch strings.ToLower(d.Name()) {
			case "sessions", "archived_sessions", "projects", "transcripts", "history":
				return "含 Agent 设置或记录"
			}
		}
	}
	if reason != "" || d.IsDir() {
		return reason
	}
	name := strings.ToLower(d.Name())
	sensitive := userState(name) != ""
	switch strings.ToLower(filepath.Base(filepath.Dir(path))) {
	case ".claude", ".codex", ".cursor", ".opencode", ".t3":
		switch name {
		case "settings.local.json":
			return "含 Agent 设置或记录"
		case "settings.json", "config.toml", "history.jsonl", "config.json":
			sensitive = true
		}
	}
	if sensitive {
		rel, err := filepath.Rel(c.root, path)
		if err != nil || !filepath.IsLocal(rel) {
			return "无法检查登录资料"
		}
		c.mu.Lock()
		if len(c.candidates) <= 256 {
			c.candidates = append(c.candidates, rel)
		}
		c.mu.Unlock()
	}
	return ""
}
