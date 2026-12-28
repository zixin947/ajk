package scan

import (
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const unknownSource = "可编辑安装的源码在清理目录内或位置未知"

// Poetry writes absolute paths into RECORD. A rename during deletion
// changes only the outer directory, never the names recorded by Poetry.
func (v *environmentFiles) originalOuter() string {
	outer := v.outer()
	i := Item{Path: outer}
	name, _ := i.contentIdentity()
	return filepath.Join(filepath.Dir(outer), name)
}

func (v *environmentFiles) outer() string {
	if v.container != "" {
		return v.container
	}
	return v.root
}

// Resolve only path metadata, never enumerate, import or register the source.
// A sibling env under .tox/.nox would be removed by the same operation.
func (v *environmentFiles) outside(source string) bool {
	if !filepath.IsAbs(source) || len(source) > 4096 || !utf8.ValidString(source) || strings.ContainsAny(source, "\x00\r\n") {
		return false
	}
	real, err := filepath.EvalSymlinks(source)
	if err != nil {
		return false
	}
	st, err := os.Stat(real)
	if err != nil || !st.IsDir() {
		return false
	}
	// Names can differ even after EvalSymlinks (APFS normalization and
	// the macOS Data volume). Compare the entire ancestor chain by identity.
	target, err := os.Stat(v.outer())
	if err != nil || !target.IsDir() {
		return false
	}
	for path := real; ; {
		if os.SameFile(st, target) {
			return false
		}
		parent := filepath.Dir(path)
		if parent == path {
			break
		}
		path = parent
		st, err = os.Stat(path)
		if err != nil {
			return false
		}
	}
	for _, root := range []string{v.outer(), v.originalOuter()} {
		outer := strings.ToLower(root)
		if contains(outer, strings.ToLower(source)) || contains(outer, strings.ToLower(real)) {
			return false
		}
	}
	return true
}

func (v *environmentFiles) externalURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "file" && (u.Host == "" || u.Host == "localhost") && u.User == nil && u.RawQuery == "" && !u.ForceQuery && u.Fragment == "" && v.outside(u.Path)
}

// Only read small regular files directly in site-packages. Never execute
// import hooks from a .pth file.
func linkText(path string) string {
	const max = 64 << 10
	if filepath.Base(filepath.Dir(path)) != "site-packages" || !realDir(filepath.Dir(path)) {
		return ""
	}
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() > max {
		return ""
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil || int64(len(b)) != st.Size() {
		return ""
	}
	return strings.TrimSuffix(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
}

func (v *environmentFiles) externalEgg(path string) bool {
	first, rest, _ := strings.Cut(linkText(path), "\n")
	if first == "" || filepath.IsAbs(rest) {
		return false
	}
	if !filepath.IsAbs(first) {
		first = filepath.Dir(path) + "/" + first
	}
	// The optional second line names a setup directory relative to the first.
	if !v.outside(first) || rest != "" && !v.outside(first+"/"+rest) {
		return false
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.eggSources == nil {
		v.eggSources = map[string]bool{}
	}
	v.eggSources[filepath.Dir(path)+"\x00"+filepath.Clean(first)] = true
	return true
}

func (v *environmentFiles) linkedPaths(rel string) bool {
	if filepath.Base(rel) != "easy-install.pth" || len(v.eggSources) == 0 {
		return false
	}
	path := filepath.Join(v.root, rel)
	text := linkText(path)
	if strings.Count(text, "\n") >= 64 {
		return false
	}
	for _, line := range strings.Split(text, "\n") {
		if !v.eggSources[filepath.Dir(path)+"\x00"+filepath.Clean(line)] || !v.outside(line) {
			return false
		}
	}
	return true
}

// A setuptools finder is executable. Match the fixed loader format to a
// module and optional bytecode owned by the same distribution. Do not run
// or parse arbitrary Python code to infer a project path.
type editableRecord struct {
	hook, finder, cache string
}

func (e *editableRecord) valid() bool {
	return e.hook == e.finder && (e.cache == "" || e.cache == e.finder)
}

func editableMarker(name string) bool {
	return strings.HasPrefix(name, "__editable__") || strings.HasPrefix(name, "_editable_impl_")
}

func (e *editableRecord) check(v *environmentFiles, site, file string, editable bool) bool {
	name := filepath.Base(file)
	marked := editableMarker(strings.ToLower(name))
	if !editable {
		return !marked
	}
	if marked {
		dir := filepath.Dir(file)
		switch {
		case dir == site && strings.HasSuffix(name, ".pth"):
		case dir == site && strings.HasSuffix(name, "_finder.py"):
			if e.finder != "" {
				return false
			}
			e.finder = strings.TrimSuffix(name, ".py")
		case dir == filepath.Join(site, "__pycache__") && strings.HasSuffix(name, ".pyc"):
			module, _, ok := strings.Cut(name, ".cpython-")
			if !ok || e.cache != "" && e.cache != module {
				return false
			}
			e.cache = module
		default:
			return false
		}
	}
	if !strings.HasSuffix(strings.ToLower(name), ".pth") {
		return true
	}
	text := linkText(filepath.Join(v.root, file))
	if strings.HasPrefix(text, "import __editable___") {
		module, _, _ := strings.Cut(strings.TrimPrefix(text, "import "), ";")
		if e.hook != "" || !strings.HasSuffix(module, "_finder") || text != "import "+module+"; "+module+".install()" {
			return false
		}
		e.hook = module
		return true
	}
	if strings.Count(text, "\n") >= 64 {
		return false
	}
	for _, src := range strings.Split(text, "\n") {
		if src == "" || strings.HasPrefix(src, "import ") || strings.HasPrefix(src, "import\t") || strings.HasPrefix(src, "#") {
			return false
		}
		if !filepath.IsAbs(src) {
			src = filepath.Join(v.root, site) + "/" + src
		}
		if !v.outside(src) {
			return false
		}
	}
	return true
}
