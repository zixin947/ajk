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

type nodeFiles struct {
	root      string
	manifests sync.Map // one lazy manifest reader per package and traversal
}
type nodePackage struct {
	Name, Version string
	Files         json.RawMessage
	born          syscall.Timespec
	matchingName  bool
	pnpm          bool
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
	p.pnpm = strings.HasPrefix(dir, ".pnpm/") || strings.Contains(dir, "/node_modules/.pnpm/")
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
func (p *nodePackage) installedTogether(d os.DirEntry, reusable bool) bool {
	info, err := d.Info()
	if err != nil || p.born.Sec <= 0 {
		return false
	}
	born := info.Sys().(*syscall.Stat_t).Birthtimespec
	if born.Sec <= 0 {
		return false
	}
	delta := time.Unix(born.Sec, born.Nsec).Sub(time.Unix(p.born.Sec, p.born.Nsec))
	return delta.Abs() <= 3*time.Minute || p.pnpm && delta < 0 && reusable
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

var astroAsset = regexp.MustCompile(`^(_astro|\.astro/assets)/[^/]+\.[A-Za-z0-9_-]{8}_[A-Za-z0-9_-]+\.(png|webp|avif|gif|jpe?g)$`)

// Only certificate and key formats can use the package clock. In
// particular, the shared "密钥或环境文件" reason also covers .env and logins.
func nodeCertificate(name string) bool {
	switch filepath.Ext(name) {
	case ".pem", ".key", ".crt", ".cer", ".der", ".p12", ".pfx", ".p8", ".ppk", ".jks", ".jceks", ".keystore":
		return true
	}
	return false
}

func (*nodeFiles) Finish(context.Context) string { return "" }

func (n *nodeFiles) Entry(path string, d os.DirEntry, inherited string) string {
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
	rel := strings.TrimPrefix(path, n.root+"/")
	if rel == ".cache/webpack-dev-server/server.pem" || rel == ".vite/basic-ssl/_cert.pem" {
		return ""
	}
	cert := nodeCertificate(name)
	if !strings.Contains(rel, "/") {
		if cert {
			return "密钥或环境文件"
		}
		if reason := looseFile(name); reason != "" {
			return reason
		}
		if reason := check.Entry(name, true); reason != "" {
			return reason
		}
		return personalKind(name)
	}
	reason := dependencyKind(name)
	if cert {
		// Even a familiar name outside a package is not installation evidence.
		reason = "密钥或环境文件"
		stem := strings.TrimSuffix(name, filepath.Ext(name))
		if strings.HasPrefix(name, ".env.") || strings.HasPrefix(name, "credentials") || strings.HasPrefix(name, "id_") || userState(stem) != "" {
			return reason
		}
	}
	if reason == "" || reason == media && astroAsset.MatchString(rel) {
		return ""
	}
	pkg, file := n.owner(rel)
	if pkg == nil {
		return reason
	}
	if name == ".env" {
		if file == ".env" && pkg.shipsEnv(path) {
			return ""
		}
		return reason
	}
	if pkg.Name == "playwright-core" && installedBrowser(strings.TrimSuffix(path, file), file) {
		return ""
	}
	// pnpm can reuse these files across upgrades. An old creation date
	// only explains them inside an actual store package.
	reusable := cert || reason == dataFile || reason == media && ordinaryImage(name)
	if !pkg.installedTogether(d, reusable) {
		return reason
	}
	if reason == media || reason == dataFile {
		return ""
	}
	if personalLocation(file) {
		return reason
	}
	if cert || reason == databaseFile {
		return ""
	}
	// An empty configuration placeholder shipped with a package cannot
	// contain credentials. Keep the stricter check for .env above.
	if reason == loginFile && strings.HasPrefix(name, ".") {
		if st, err := d.Info(); err == nil && st.Size() == 0 {
			return ""
		}
	}
	if name == "token.json" || name == "tokens.json" {
		if designTokens(path, file) {
			return ""
		}
		return reason
	}
	if userState(name) != "" || strings.HasPrefix(name, "credentials") {
		return reason
	}
	template := strings.HasSuffix(name, ".env") && strings.Contains("/"+file, "/templates/")
	if file == ".env.example" || file == ".env.sample" || exampleFile(file) || strings.HasSuffix(name, ".keychain") || template {
		return ""
	}
	return reason
}
