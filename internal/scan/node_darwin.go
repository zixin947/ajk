package scan

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/zixin947/ajk/internal/safety/check"
)

const unownedFolder = "依赖目录含没有有效包清单的文件夹"
const unownedLauncher = "依赖目录含无法核实的启动脚本"

type nodeFiles struct {
	root      string
	manifests sync.Map // one lazy manifest reader per package and traversal
}
type nodePackage struct {
	Name, Version string
	Files         json.RawMessage
	born          syscall.Timespec
	matchingName  bool
}

func (n *nodeFiles) manifest(dir string) *nodePackage {
	v, ok := n.manifests.Load(dir)
	if !ok {
		v, _ = n.manifests.LoadOrStore(dir, sync.OnceValue(func() *nodePackage { return n.readManifest(dir) }))
	}
	return v.(func() *nodePackage)()
}

func (n *nodeFiles) readManifest(dir string) *nodePackage {
	p := &nodePackage{}
	path := n.root + "/" + dir + "/package.json"
	st, e := os.Lstat(path)
	if e == nil && availableFile(st) && st.Size() <= 1<<20 {
		if f := openRegular(path, st); f != nil {
			// One extra byte detects growth. A stable, nonempty manifest
			// ends just before the buffer fills.
			b := make([]byte, st.Size()+1)
			n, err := io.ReadFull(f, b)
			f.Close()
			if err != io.ErrUnexpectedEOF || int64(n) != st.Size() || json.Unmarshal(b[:n], p) != nil {
				return &nodePackage{}
			}
		}
	}
	if strings.TrimSpace(p.Name) == "" || strings.TrimSpace(p.Version) == "" {
		return &nodePackage{}
	}
	p.born = st.Sys().(*syscall.Stat_t).Birthtimespec
	p.matchingName = dir == p.Name || strings.HasSuffix(dir, "/node_modules/"+p.Name)
	return p
}

// Resolve packages at actual node_modules boundaries, including scoped
// packages and the manager's isolated store. Ignore nested package.json files
// inside a package: they frequently just set the local module type.
func (n *nodeFiles) owner(rel string) (*nodePackage, string) {
	var prefix string
	for {
		first, rest, ok := strings.Cut(rel, "/")
		if !ok {
			return nil, ""
		}
		if first == ".pnpm" || first == ".store" || first == ".bun" || first == ".deno" {
			slot, tail, ok := strings.Cut(rest, "/")
			if file, yarn := strings.CutPrefix(tail, "package/"); yarn && first == ".store" {
				pkg := n.manifest(prefix + first + "/" + slot + "/package")
				if pkg.Name != "" {
					return pkg, file
				}
			}
			if !ok || !strings.HasPrefix(tail, "node_modules/") {
				return nil, ""
			}
			prefix += first + "/" + slot + "/node_modules/"
			rel = strings.TrimPrefix(tail, "node_modules/")
			continue
		}
		if strings.HasPrefix(first, ".") {
			return nil, ""
		}
		if strings.HasPrefix(first, "@") {
			second, tail, ok := strings.Cut(rest, "/")
			if !ok || strings.HasPrefix(second, ".") {
				return nil, ""
			}
			first += "/" + second
			rest = tail
		}
		pkg := n.manifest(prefix + first)
		if pkg.Name == "" {
			return nil, ""
		}
		if tail, nested := strings.CutPrefix(rest, "node_modules/"); nested {
			prefix += first + "/node_modules/"
			rel = tail
			continue
		}
		return pkg, rest
	}
}

func personalLocation(rel string) bool {
	for dir, _, ok := strings.Cut(rel, "/"); ok; dir, _, ok = strings.Cut(rel, "/") {
		switch strings.ToLower(dir) {
		case "user-data", "userdata", "profile", "profiles", "default", "sessions", "logs", "backups", ".auth", ".claude", ".codex", ".gemini", ".copilot":
			return true
		}
		rel = rel[len(dir)+1:]
	}
	return false
}

func exampleFile(rel string) bool {
	parts := strings.Split(rel, "/")
	for _, part := range parts[:len(parts)-1] {
		switch strings.ToLower(part) {
		case "test", "tests", "__tests__", "__fixtures__", "fixtures", "fixture", "example", "examples", "samples", "sample", "testdata", "spec":
			return true
		}
	}
	base := strings.ToLower(parts[len(parts)-1])
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	return stem == "test" || stem == "example" || stem == "sample" || stem == "demo"
}

// Package managers may normalize mtimes at extraction. Use both clocks from
// the same installation, never an absolute age or the directory timestamp.
func packagedTogether(path, manifest string) bool {
	f, e := os.Lstat(path)
	if e != nil || !availableFile(f) {
		return false
	}
	m, e := os.Lstat(manifest)
	if e != nil || !availableFile(m) {
		return false
	}
	return nearPackageTimes(f.Sys().(*syscall.Stat_t), m.Sys().(*syscall.Stat_t))
}

func nearPackageTimes(f, m *syscall.Stat_t) bool {
	close := func(a, b syscall.Timespec) bool {
		return a.Sec > 0 && b.Sec > 0 && time.Unix(a.Sec, a.Nsec).Sub(time.Unix(b.Sec, b.Nsec)).Abs() <= time.Second
	}
	return close(f.Birthtimespec, m.Birthtimespec) && close(f.Mtimespec, m.Mtimespec)
}

// Concurrent extractions take minutes in large projects. A later edit can
// be a patch, so only creation (not mtime or ctime) is evidence of addition.
func (p *nodePackage) addedLater(d os.DirEntry) bool {
	info, err := d.Info()
	if err != nil || p.born.Sec <= 0 {
		return false
	}
	born := info.Sys().(*syscall.Stat_t).Birthtimespec
	return born.Sec > 0 && time.Unix(born.Sec, born.Nsec).Sub(time.Unix(p.born.Sec, p.born.Nsec)) > 3*time.Minute
}

func (p *nodePackage) shipsEnv(path string) bool {
	if !p.matchingName {
		return false
	}
	if len(p.Files) != 0 {
		var files []string
		if json.Unmarshal(p.Files, &files) != nil {
			return false
		}
		listed := false
		for _, name := range files {
			if name == ".env" || name == "./.env" {
				listed = true
			}
			if strings.HasPrefix(name, "!") {
				return false
			}
		}
		if !listed {
			return false
		}
	}
	return packagedTogether(path, filepath.Join(filepath.Dir(path), "package.json"))
}

var shimExec = regexp.MustCompile(`(?m)^[ \t]*exec (?:[^\n]*[ \t])?"\$basedir(?:_abs|_win)?"?/?['"]?\.\./([^"'\r\n]+)["'] "\$@"[ \t]*$`)

func (n *nodeFiles) launcher(path string) bool {
	st, e := os.Lstat(path)
	if e != nil || !availableFile(st) || st.Size() > 64<<10 {
		return false
	}
	f := openRegular(path, st)
	if f == nil {
		return false
	}
	defer f.Close()
	data, e := io.ReadAll(io.LimitReader(f, 64<<10+1))
	if e != nil || int64(len(data)) != st.Size() {
		return false
	}
	s := string(data)
	if !strings.HasPrefix(s, "#!/bin/sh\n") || !strings.Contains(s, "basedir=") || !strings.Contains(s, "$0") {
		return false
	}
	match := shimExec.FindStringSubmatch(s)
	if match == nil || !strings.Contains(match[1], "/") {
		return false
	}
	target := filepath.Join(filepath.Dir(path), "..", match[1])
	if !contains(n.root, target) {
		// pnpm can link a sibling workspace or a hoisted .pnpm store.
		// Match the target recorded by cmd-shim without following a path
		// supplied by a script outside the directory being checked.
		return strings.HasPrefix(match[1], "../") && strings.HasSuffix(strings.TrimSpace(s), "# cmd-shim-target=../"+match[1])
	}
	pkg, file := n.owner(strings.TrimPrefix(target, n.root+"/"))
	return pkg != nil && file != "" && marker(filepath.Dir(target), filepath.Base(target))
}

// The most frequent bundle entries cannot be databases, archives or media.
// They still need an owner and a creation-time check.
func nodeFileReason(name string) string {
	switch filepath.Ext(name) {
	case ".js", ".mjs", ".cjs", ".ts", ".tsx", ".map", ".css":
		if !strings.HasPrefix(name, ".env.") && !strings.HasPrefix(name, "id_") && !strings.HasPrefix(name, "credentials") {
			return ""
		}
	}
	if reason := check.Entry(name, true); reason != "" {
		return reason
	}
	reason := personalKind(name)
	if reason == databaseFile {
		return "依赖目录含数据库或旁文件"
	}
	return reason
}

func (*nodeFiles) Finish(context.Context) string { return "" }
func (n *nodeFiles) Entry(path string, d os.DirEntry, inherited string) string {
	if d.Name() == ".DS_Store" || d.Name() == ".localized" {
		if finderFile(d) {
			return ""
		}
		return "访达元数据不是普通文件"
	}
	name := strings.ToLower(d.Name())
	if d.IsDir() {
		switch name {
		case "session storage", "local storage", "indexeddb", ".auth":
			return "含浏览器个人资料或登录状态"
		}
	}
	if !d.Type().IsRegular() || inherited != "" && check.Entry(name, false) != "" {
		return inherited
	}
	rel := strings.TrimPrefix(strings.TrimPrefix(path, n.root), "/")
	dir, _, sub := strings.Cut(rel, "/")
	if !sub {
		switch rel {
		case ".package-lock.json", ".package_versions.json", ".modules.yaml", ".pnpm-workspace-state.json", ".pnpm-workspace-state-v1.json", ".package-map.json", "__ngcc_entry_points__.json", ".yarn-integrity", ".yarn-state.yml":
			return ""
		}
		if v := userState(name); v != "" {
			return v
		}
		if v := check.Entry(name, true); v != "" {
			return v
		}
		if check.DatabaseName(name) != "" {
			return "依赖目录最外层含数据库或旁文件"
		}
		return "依赖目录最外层含非包管理器文件"
	}
	switch rel {
	case "$app/tsconfig.json", "$app/tsconfig/service-worker.json", "$app/types/index.d.ts", "$app/types/env.d.ts":
		if pkg, _ := n.owner("@sveltejs/kit/package.json"); pkg != nil && pkg.Name == "@sveltejs/kit" {
			return ""
		}
	case ".cache/webpack-dev-server/server.pem", ".pnpm/lock.yaml":
		return ""
	}
	if strings.HasPrefix(rel, ".bin/") || strings.Contains(rel, "/node_modules/.bin/") {
		if filepath.Base(filepath.Dir(path)) == ".bin" && n.launcher(path) {
			return ""
		}
		return unownedLauncher
	}
	reason := nodeFileReason(name)
	switch dir {
	case ".cache":
		return transientReason(reason, name)
	case ".vite", ".vite-temp", ".tmp", ".vitest-cache", ".prisma":
		return reason
	case ".astro":
		if reason == media && astroAsset.MatchString(rel) {
			return ""
		}
		return reason
	case ".pnpm", ".bun", ".store", ".deno":
		if !strings.Contains(rel, "/node_modules/") && !strings.Contains(rel, "/package/") {
			return reason
		}
	}
	pkg, file := n.owner(rel)
	if pkg == nil {
		if reason != "" {
			return reason
		}
		return unownedFolder
	}
	if name == ".env" {
		if file == ".env" && pkg.shipsEnv(path) {
			return ""
		}
		return reason
	}
	if pkg.Name == "playwright-core" && strings.HasPrefix(file, ".local-browsers/") {
		if installedBrowser(strings.TrimSuffix(path, file), file) {
			return ""
		}
		if reason != "" {
			return reason
		}
		return "无法核实依赖包中的浏览器文件"
	}
	if pkg.addedLater(d) {
		// Native postinstall scripts unpack sources as well as binaries.
		if reason == "" && strings.HasPrefix(file, "build/") && marker(strings.TrimSuffix(path, file), "binding.gyp") {
			return ""
		}
		if reason != "" {
			return reason
		}
		return "依赖包中有安装后新增的文件"
	}
	if reason == "" || reason == media || reason == dataFile {
		return ""
	}
	if strings.HasPrefix(name, "credentials") {
		switch filepath.Ext(name) {
		case ".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx", ".mts", ".cts", ".map", ".h", ".hpp", ".cc", ".c", ".cpp", ".go", ".py":
			return ""
		}
		return reason
	}
	if personalLocation(file) {
		return reason
	}
	if state := userState(name); state != "" {
		switch name {
		case "settings.json", "history.json", "session.json", "config.toml":
			return ""
		case "token.json", "tokens.json":
			if designTokens(path, file) {
				return ""
			}
		}
		if strings.HasSuffix(name, ".log") {
			return ""
		}
		return state
	}
	template := strings.HasSuffix(name, ".env") && strings.Contains("/"+file, "/templates/")
	if file == ".env.example" || file == ".env.sample" || exampleFile(file) || strings.HasSuffix(name, ".keychain") || template {
		return ""
	}
	return reason
}
