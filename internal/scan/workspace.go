package scan

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

func workspaceFile(name string) []byte {
	const limit = 1 << 20
	st, err := os.Lstat(name)
	if err != nil || !st.Mode().IsRegular() || st.Size() > limit {
		return nil
	}
	f, err := os.Open(name)
	if err != nil {
		return nil
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(b) > limit {
		return nil
	}
	return b
}

// Each YAML document can have its own top-level importers mapping.
func pnpmImporter(name, rel string) bool {
	const limit = 64 << 20
	st, err := os.Lstat(name)
	if err != nil || !st.Mode().IsRegular() || st.Size() > limit {
		return false
	}
	f, err := os.Open(name)
	if err != nil {
		return false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !os.SameFile(st, info) || info.Size() > limit {
		return false
	}
	lines := bufio.NewScanner(io.LimitReader(f, limit+1))
	lines.Buffer(nil, limit+1)
	inside := false
	for lines.Scan() {
		line := strings.TrimRight(lines.Text(), " \t")
		if line == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		if line[0] != ' ' {
			inside = line == "importers:"
			continue
		}
		if !inside || !strings.HasPrefix(line, "  ") || strings.HasPrefix(line, "   ") {
			continue
		}
		key := strings.TrimSpace(strings.TrimSuffix(line[2:], "{}"))
		if !strings.HasSuffix(key, ":") {
			continue
		}
		key = strings.TrimSuffix(key, ":")
		if key == rel || key == "'"+rel+"'" || key == `"`+rel+`"` {
			return true
		}
	}
	return false
}

func workspaceIncludes(root, child, lock string) bool {
	rel, err := filepath.Rel(root, child)
	if err != nil || !filepath.IsLocal(rel) {
		return false
	}
	var patterns []string
	if lock == "pnpm-lock.yaml" {
		return pnpmImporter(filepath.Join(root, lock), filepath.ToSlash(rel))
	}
	var manifest struct{ Workspaces json.RawMessage }
	if json.Unmarshal(workspaceFile(filepath.Join(root, "package.json")), &manifest) != nil {
		return false
	}
	if json.Unmarshal(manifest.Workspaces, &patterns) != nil {
		var obj struct{ Packages []string }
		if json.Unmarshal(manifest.Workspaces, &obj) != nil {
			return false
		}
		patterns = obj.Packages
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	included := false
	for _, pattern := range patterns {
		exclude := strings.HasPrefix(pattern, "!")
		glob := strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(pattern, "!"), "./"), "/")
		if glob == "" || path.IsAbs(glob) || path.Clean(glob) != glob || strings.HasPrefix(glob, "../") || strings.ContainsAny(glob, "![]{}?\\()") || strings.Contains(glob, "//") {
			return false
		}
		if workspaceMatch(glob, parts) {
			if exclude {
				return false
			}
			included = true
		}
	}
	return included
}

// A double star consumes zero or more complete path components.
func workspaceMatch(glob string, parts []string) bool {
	matched := make([]bool, len(parts)+1)
	matched[0] = true
	for _, segment := range strings.Split(glob, "/") {
		if segment == "**" {
			for j := range parts {
				matched[j+1] = matched[j+1] || matched[j]
			}
			continue
		}
		for j := len(parts) - 1; j >= 0; j-- {
			ok, _ := path.Match(segment, parts[j])
			matched[j+1] = matched[j] && ok
		}
		matched[0] = false
	}
	return matched[len(parts)]
}
