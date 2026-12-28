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
	listed        []string
	simple        bool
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
				p = &nodePackage{}
			}
		}
	}
	if len(p.Files) > 0 && json.Unmarshal(p.Files, &p.listed) == nil {
		p.simple = true
		for _, pattern := range p.listed {
			if strings.ContainsAny(pattern, "*?[{!") {
				p.simple = false
				break
			}
		}
	}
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
		if first == ".pnpm" || first == ".store" || first == ".bun" {
			slot, tail, ok := strings.Cut(rest, "/")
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
		if strings.TrimSpace(pkg.Version) == "" || pkg.Name != first {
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

// The npm files field can name entire trees as well as individual files.
// Only use simple affirmative paths, never infer inclusion from a glob.
func (p *nodePackage) lists(file string) bool {
	match := false
	for _, item := range p.listed {
		raw, neg := strings.CutPrefix(item, "!")
		raw = strings.Trim(strings.TrimPrefix(raw, "./"), "/")
		if raw == "" {
			continue
		}
		if file == raw || strings.HasPrefix(file, raw+"/") {
			if neg {
				return false
			}
			match = true
		}
	}
	return match
}
func (p *nodePackage) shipsEnv(path string) bool {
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
		return false
	}
	pkg, file := n.owner(strings.TrimPrefix(target, n.root+"/"))
	return pkg != nil && file != "" && marker(filepath.Dir(target), filepath.Base(target))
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
	case ".cache/webpack-dev-server/server.pem", ".cache/nx/d/daemon.log", ".cache/nx-workspace-data/d/daemon.log", ".pnpm/lock.yaml":
		return ""
	}
	if strings.HasPrefix(rel, ".bin/") || strings.Contains(rel, "/node_modules/.bin/") {
		if filepath.Base(filepath.Dir(path)) == ".bin" && n.launcher(path) {
			return ""
		}
		return unownedLauncher
	}
	// JS modules account for most entries. They need a package boundary
	// but cannot be mistaken for media, a state file or a database.
	if javascript(name) && dir[0] != '.' && !strings.HasPrefix(name, "credentials") && !strings.HasPrefix(name, ".env.") && !strings.HasPrefix(name, "id_") {
		if pkg, _ := n.owner(rel); pkg != nil {
			return ""
		}
		return unownedFolder
	}
	reason := check.Entry(name, true)
	if reason == "" {
		reason = personalKind(name)
	}
	if reason == databaseFile {
		reason = "依赖目录含数据库或旁文件"
	}
	switch dir {
	case ".cache", ".vite", ".vite-temp", ".tmp", ".pnpm", ".bun", ".store":
		if !strings.Contains(rel, "/node_modules/") {
			if javascript(name) && (dir == ".vite" || dir == ".vite-temp" || dir == ".cache") {
				return ""
			}
			return reason
		}
	}
	pkg, file := n.owner(rel)
	if pkg == nil {
		if reason != "" && reason != sourceCode {
			return reason
		}
		return unownedFolder
	}
	if reason == "" {
		return ""
	}
	if pkg.Name == "playwright-core" && strings.HasPrefix(file, ".local-browsers/") {
		if installedBrowser(strings.TrimSuffix(path, file), file) {
			return ""
		}
		return reason
	}
	// A simple publication list provides stronger negative evidence than
	// matching timestamps, especially after a whole-tree date restoration.
	if (reason == sourceCode || reason == media) && pkg.simple && !pkg.lists(file) && !javascript(name) && !strings.HasSuffix(name, ".d.ts") {
		return reason
	}
	// SDKs contain source trees named sessions, logs and default.
	if reason == sourceCode && (javascript(name) || strings.HasSuffix(name, ".ts") || strings.HasSuffix(name, ".tsx") || strings.HasSuffix(name, ".mts") || strings.HasSuffix(name, ".cts")) {
		return ""
	}
	if file == "" || personalLocation(file) {
		return reason
	}
	if name == ".env" {
		if file == ".env" && pkg.shipsEnv(path) {
			return ""
		}
		return reason
	}
	if strings.HasPrefix(name, "credentials") {
		switch filepath.Ext(name) {
		case ".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx", ".mts", ".cts", ".map":
			return ""
		}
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
	if file == ".env.example" || file == ".env.sample" || exampleFile(file) {
		return ""
	}
	if reason == sourceCode {
		if pkg.lists(file) || packagedTogether(path, strings.TrimSuffix(path, file)+"package.json") {
			return ""
		}
		return reason
	}
	if reason == media {
		switch filepath.Ext(name) {
		case ".png", ".jpg", ".jpeg", ".webp", ".avif", ".gif", ".bmp", ".pdf":
			if pkg.lists(file) || packagedTogether(path, strings.TrimSuffix(path, file)+"package.json") {
				return ""
			}
		}
	}
	return reason
}
