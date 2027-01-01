package leftover

import (
	"encoding/json"
	"path"
	"path/filepath"
	"strings"
)

// A helper may import its output directory from another module. Do not
// evaluate it: resolve only a unique basename with a literal write and a
// matching successful run. This can only add a reason to keep the helper.
var exportName = compile(`(?m)^[ \t]*(\w+)\s*=\s*\w+\s*/\s*['"]([^/'"\n]{1,200}\.[a-z0-9]+)['"][ \t]*\r?$`)
var exportWrite = compile(`\b(\w+)\.(?:open\(\s*['"][wx]b?['"]|write_text\(|write_bytes\()`)

func exports(low string) []string {
	if !strings.Contains(low, ".open(") && !strings.Contains(low, ".write_") {
		return nil
	}
	vars := map[string]string{}
	for _, m := range exportName.FindAllStringSubmatch(low, 64) {
		if _, exists := vars[m[1]]; exists {
			vars[m[1]] = ""
		} else {
			vars[m[1]] = m[2]
		}
	}
	var out []string
	for _, m := range exportWrite.FindAllStringSubmatch(low, 64) {
		if name := vars[m[1]]; name != "" {
			out = append(out, strings.Clone(name))
			delete(vars, m[1])
		}
	}
	return out
}

func (s *scene) correlateExports() {
	targets := map[string]*node{}
	for _, info := range s.scriptHints {
		for _, name := range info.exports {
			targets[name] = nil
		}
	}
	if len(targets) == 0 {
		return
	}
	ambiguous := map[string]bool{}
	s.top.each(func(n *node) {
		if n.dir {
			return
		}
		name := strings.ToLower(n.name)
		if prev, ok := targets[name]; ok {
			ambiguous[name] = prev != nil
			targets[name] = n
		}
	})
	finished := s.finished()
	for src, info := range s.scriptHints {
		for _, name := range info.exports {
			dst := targets[name]
			if dst == nil || ambiguous[name] || dst.shed() != nil || dst.far || dst.bytes == 0 || dst.keys > 0 || library(dst) {
				continue
			}
			for _, r := range s.launches[src] {
				r.to = max(r.to, r.reviewTo)
				if _, ok := finished(r); ok && r.reviewTo >= 0 && src.write <= r.from+slack && r.has(dst.born) && r.has(dst.write) {
					info.output = dst
					s.references[tie{src, dst}] = "export"
					break
				}
			}
		}
	}
}

// Only relative, literal specifiers. Never consult installed packages,
// run a loader, or assume a unique target when two extensions are possible.
var jsImport = compile(`(?m)^[ \t]*(?:(?:import|export)\s+(?:[^;\n'"]{1,250}\s+from\s+)?|(?:(?:const|let|var)\s+[^;=\n]+\s*=\s*)?require\s*\(\s*)['"](\.\.?/[^'"\n]+)['"]`)

func jsImports(src, root *node, low string, add func(*node, string)) {
	dir := strings.ToLower(filepath.ToSlash(src.parent.path()))
	for _, m := range jsImport.FindAllStringSubmatch(low, 512) {
		name := path.Join(dir, m[1])
		if !filepath.IsLocal(name) {
			continue
		}
		if k := root.down(name); k != nil && k != src && !k.dir {
			add(k, "import")
			continue
		}
		// A dotted stem such as user.service can still resolve to a
		// TypeScript or JavaScript file when the exact path is absent.
		var matches []*node
		for _, suffix := range []string{".js", ".mjs", ".cjs", ".ts", ".tsx", ".jsx", "/index.js", "/index.ts"} {
			if k := root.down(name + suffix); k != nil && !k.dir && k != src {
				matches = append(matches, k)
			}
		}
		for _, k := range matches {
			if len(matches) == 1 {
				add(k, "import")
			} else {
				add(k, "ambiguous")
			}
		}
	}
}

// Resolve literal local imports only. A name in a string or a comment is
// still a conservative veto for scripts, but is not evidence of an import.
var imports = compile(`^(?:from[ \t]+([\pL\pN_.]+)[ \t]+)?import[ \t]+([^#;\n]+)`)

func pythonImports(src, root *node, low string, add func(*node, string)) {
	resolve := func(name string) {
		base := src.parent
		relative := strings.HasPrefix(name, ".")
		if relative {
			name = name[1:]
			for strings.HasPrefix(name, ".") && base != nil {
				name, base = name[1:], base.parent
			}
		}
		if base == nil || name == "" || strings.Contains(name, "..") {
			return
		}
		path := strings.ReplaceAll(name, ".", "/")
		find := func(d *node) *node {
			if k := d.down(path + ".py"); k != nil && !k.dir {
				return k
			}
			return d.down(path + "/__init__.py")
		}
		a := find(base)
		if !relative && base != root {
			b := find(root)
			if a != nil && b != nil && a != b {
				add(a, "ambiguous")
				add(b, "ambiguous")
				return
			}
			if a == nil {
				a = b
			}
		}
		if a != nil && a != src && !a.dir {
			add(a, "import")
		}
	}
	block := ""
	var pending strings.Builder
	for line := range strings.Lines(low) {
		line = strings.TrimSpace(line)
		if block != "" {
			if strings.Contains(line, block) {
				block = ""
			}
			continue
		}
		if strings.HasPrefix(line, "#") {
			continue
		}
		// Parenthesized from-imports span physical lines. Strip comments
		// before looking for the closing parenthesis, including on line one.
		if pending.Len() != 0 || strings.HasPrefix(line, "from") && strings.Contains(line, "(") {
			code, _, _ := strings.Cut(line, "#")
			if pending.Len() != 0 || imports.MatchString(code) && strings.Contains(code, "(") {
				pending.WriteString(code)
				if !strings.Contains(code, ")") {
					pending.WriteByte(' ')
					continue
				}
				line = pending.String()
				pending.Reset()
			}
		}
		for _, quote := range []string{`"""`, `'''`} {
			if strings.Count(line, quote)%2 == 1 {
				block = quote
				break
			}
		}
		m := imports.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		prefix := m[1]
		if prefix != "" && !strings.HasSuffix(prefix, ".") {
			resolve(prefix)
			prefix += "."
		}
		for part := range strings.SplitSeq(strings.Trim(m[2], " ()"), ",") {
			if fields := strings.Fields(part); len(fields) != 0 && fields[0] != "*" {
				resolve(prefix + fields[0])
			}
		}
	}
}

var manifestName = compile(`^(?:files|outputs|deliverables|artifacts|manifest|checksums)(?:[-_.]manifest)?\.json$`)
var checksumLine = compile(`(?m)^(?:[a-f0-9]{32}|[a-f0-9]{40}|[a-f0-9]{64}|[a-f0-9]{128}) [ *]([^\r\n]+)\r?$`)

// A bare filename in a playlist or source attribute is relative to the
// document. A label, comment, or column of names is weaker evidence.
var localTarget = compile(`(?:\]\(<?|\b(?:src|href|poster)\s*=\s*["']|["'](?:src|href|path|file)["']\s*:\s*["']|\bfile\s+["']|<property\s+name=["']resource["']>)$`)
var webTarget = compile(`(?:["']/|\bstaticfile\(\s*["'])([^/"'?#\s][^"'?#\n]{0,700})`)
var globVariable = compile(`\b(\w+)\.(?:r?glob|iterdir)\(`)

func messageLine(text string, at int) bool {
	line := strings.TrimSpace(text[strings.LastIndexByte(text[:at], '\n')+1 : at])
	return strings.HasPrefix(line, "#") || strings.HasPrefix(line, "//") || strings.HasPrefix(strings.TrimPrefix(line, "@"), "echo ")
}

// Keep these additional lookups out of output attribution: a web URL,
// an alternative working directory or a traversal can only protect a path.
func pathHints(src *node, starts, entered []*node, low string, add func(*node, bool)) {
	if len(entered) > 0 {
		literals(low, quoting(src.name), func(word string, _ int) {
			for _, dir := range entered {
				if k := dir.kids[word]; k != nil && !k.dir {
					add(k, false)
				}
			}
		})
	}
	if strings.Contains(low, ".glob(") || strings.Contains(low, ".rglob(") || strings.Contains(low, ".iterdir(") {
		dirs := map[string]*node{}
		for line := range strings.Lines(low) {
			if name, value := assign(line); name != "" {
				delete(dirs, name)
				if m := localDir.FindStringSubmatch(line); m != nil && m[2] == "" {
					dirs[name] = src.parent
				} else if m := literal.FindStringSubmatch(joined(value)); m != nil {
					for _, d := range starts {
						if k := d.down(strings.TrimPrefix(m[1], "./")); k != nil && k.dir {
							dirs[name] = k
							break
						}
					}
				}
			}
			for _, use := range globVariable.FindAllStringSubmatch(line, 16) {
				if dir := dirs[use[1]]; dir != nil && dir.parent != nil {
					add(dir, true)
				}
			}
		}
	}
	switch strings.ToLower(filepath.Ext(src.name)) {
	case ".html", ".htm", ".js", ".jsx", ".ts", ".tsx", ".mjs", ".cjs", ".css", ".vue", ".svelte":
	default:
		return
	}
	var targets [][]string
	for _, d := range starts {
		for _, name := range []string{"public", "static", "wwwroot"} {
			if dir := d.kids[name]; dir != nil && dir.dir {
				if targets == nil {
					targets = webTarget.FindAllStringSubmatch(low, 512)
					if len(targets) == 0 {
						return
					}
				}
				for _, m := range targets {
					if k := dir.down(m[1]); k != nil && !k.dir {
						add(k, false)
					}
				}
			}
		}
	}
}

func manifest(name string) bool {
	name = strings.ToLower(name)
	return manifestName.MatchString(name) || strings.HasSuffix(name, ".sha256") || name == "sha256sums" || name == "checksums.txt"
}

// Only explicitly named files qualify. Never infer that an unlisted file is
// obsolete. A checksum list expresses intent, not a successful verification.
func deliveries(src, root *node, text string, add func(*node, string)) {
	put := func(path string) {
		path = strings.ToLower(filepath.ToSlash(path))
		if !filepath.IsLocal(path) || strings.Contains(path, "../") {
			return
		}
		path = strings.TrimPrefix(path, "./")
		k := src.parent.down(path)
		if k == nil && strings.Contains(path, "/") {
			k = root.down(path)
		}
		if k != nil && k != src && !k.dir {
			add(k, "manifest")
		}
	}
	if !strings.EqualFold(filepath.Ext(src.name), ".json") {
		for _, m := range checksumLine.FindAllStringSubmatch(strings.ToLower(text), 4096) {
			put(m[1])
		}
		return
	}
	var body any
	if json.Unmarshal([]byte(strings.ToLower(text)), &body) != nil {
		return
	}
	list := func(v any) {
		items, _ := v.([]any)
		for _, item := range items {
			switch x := item.(type) {
			case string:
				put(x)
			case map[string]any:
				for _, key := range []string{"path", "file", "relative_path", "relativepath", "script", "name"} {
					if value, ok := x[key].(string); ok {
						put(value)
						break
					}
				}
			}
		}
	}
	list(body)
	if obj, ok := body.(map[string]any); ok {
		for _, key := range []string{"files", "artifacts", "outputs", "deliverables", "scripts", "inputs"} {
			list(obj[key])
		}
	}
}

// A project entry point can invoke a chain of helpers inside a scratch
// directory. Walk only resolved edges; a bare name in a table is not one.
// Reachability is one-way: sharing a directory doesn't make siblings live.
func (v *view) retainLaunchers() {
	edges := map[*node][]*node{}
	var queue []*node
	for _, s := range v.scenes {
		for _, t := range s.bindings {
			if t.from == t.to || t.to.dir || kindOf(t.to.name) != source ||
				!(kindOf(t.from.name) == source || setting(t.from.name)) {
				continue
			}
			if t.from.shed() == nil || t.from.imported || t.from.delivered {
				queue = append(queue, t.to)
			} else {
				edges[t.from] = append(edges[t.from], t.to)
			}
		}
	}
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		if n.imported {
			continue
		}
		n.imported = true
		queue = append(queue, edges[n]...)
	}
	for _, s := range v.scenes {
		for t, kind := range s.references {
			if kind == "manifest" || kind == "import" || kind == "path" && (t.from.shed() == nil || t.from.delivered || t.from.imported) {
				t.bind()
			}
		}
		for _, t := range s.bindings {
			if t.from.imported || t.from.delivered || t.from.shed() == nil {
				t.bind()
				if !asks(t.from) && s.references[t] == "" {
					s.references[t] = "path"
				}
			}
		}
		for _, t := range s.roams {
			if t.to.parent != nil && (t.from.imported || t.from.delivered || t.from.shed() == nil) {
				t.to.walkers = append(t.to.walkers, t.from)
				t.bind()
			}
		}
		s.bindings = nil
	}
}

// A reference within a copied tree is not an external dependency on that
// tree. Stop at the first common ancestor; leave its other children alone.
func (t tie) bind() {
	for d := t.to; d != nil && !d.holds(t.from); d = d.parent {
		d.pathUsed = true
	}
}
