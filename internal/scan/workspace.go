package scan

import (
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

// Only accept a simple packages list. Unsupported YAML must never prove
// membership by silently dropping an exclusion.
func pnpmPatterns(b []byte) []string {
	var patterns []string
	found, inline := false, false
	for _, raw := range strings.Split(string(b), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		var entries []string
		if !found {
			if !strings.HasPrefix(raw, "packages:") {
				return nil
			}
			found = true
			rest := strings.TrimSpace(strings.TrimPrefix(line, "packages:"))
			if rest == "" {
				continue
			}
			if !strings.HasPrefix(rest, "[") || !strings.HasSuffix(rest, "]") {
				return nil
			}
			inline = true
			entries = strings.Split(rest[1:len(rest)-1], ",")
		} else {
			if inline || !strings.HasPrefix(line, "- ") {
				return nil
			}
			entries = []string{line[2:]}
		}
		for _, entry := range entries {
			v := strings.TrimSpace(entry)
			if len(v) >= 2 && (v[0] == '\'' || v[0] == '"') && v[0] == v[len(v)-1] {
				v = v[1 : len(v)-1]
			} else if strings.HasPrefix(v, "!") || strings.HasPrefix(v, "*") {
				return nil
			}
			if v == "" || strings.ContainsAny(v, "\"'#:[]{}\\") {
				return nil
			}
			patterns = append(patterns, v)
		}
	}
	return patterns
}

func workspaceIncludes(root, child, lock string) bool {
	rel, err := filepath.Rel(root, child)
	if err != nil || !filepath.IsLocal(rel) {
		return false
	}
	var patterns []string
	if lock == "pnpm-lock.yaml" {
		patterns = pnpmPatterns(workspaceFile(filepath.Join(root, "pnpm-workspace.yaml")))
	} else {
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
