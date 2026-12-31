package scan

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Decode tokens to reject duplicate keys and preserve numbers exactly.
func lockValue(d *json.Decoder, depth int) (any, bool) {
	if depth > 128 {
		return nil, false
	}
	t, e := d.Token()
	if e != nil {
		return nil, false
	}
	switch t {
	case json.Delim('{'):
		m := map[string]any{}
		for d.More() {
			k, e := d.Token()
			name, ok := k.(string)
			if e != nil || !ok {
				return nil, false
			}
			if _, exists := m[name]; exists {
				return nil, false
			}
			v, ok := lockValue(d, depth+1)
			if !ok {
				return nil, false
			}
			m[name] = v
		}
		_, e = d.Token()
		return m, e == nil
	case json.Delim('['):
		var a []any
		for d.More() {
			v, ok := lockValue(d, depth+1)
			if !ok {
				return nil, false
			}
			a = append(a, v)
		}
		_, e = d.Token()
		return a, e == nil
	default:
		return t, true
	}
}

var escapedSurrogate = regexp.MustCompile(`(?i)\\ud[89a-f]`)

func normalizedLock(s string) map[string]any {
	// encoding/json replaces unpaired UTF-16 surrogates with U+FFFD.
	// Conservatively decline normalization for escaped surrogate code units.
	if !utf8.ValidString(s) || escapedSurrogate.MatchString(s) {
		return nil
	}
	d := json.NewDecoder(strings.NewReader(s))
	d.UseNumber()
	v, ok := lockValue(d, 0)
	if !ok {
		return nil
	}
	if _, e := d.Token(); e != io.EOF {
		return nil
	}
	m, _ := v.(map[string]any)
	version, _ := m["lockfileVersion"].(json.Number)
	switch version {
	case "1":
		if !stripPackages(m["dependencies"], true) {
			return nil
		}
	case "2", "3":
		if !stripPackages(m["packages"], false) {
			return nil
		}
		if deps, exists := m["dependencies"]; version == "2" && exists && !stripPackages(deps, true) {
			return nil
		}
	default:
		return nil
	}
	return m
}

func stripPackages(value any, nested bool) bool {
	packages, ok := value.(map[string]any)
	if !ok {
		return false
	}
	for name, v := range packages {
		record, ok := v.(map[string]any)
		if !ok {
			return false
		}
		if name == "" {
			continue
		}
		for _, key := range []string{"peer", "dev", "optional", "devOptional", "extraneous"} {
			if _, ok := record[key].(bool); ok {
				delete(record, key)
			}
		}
		if deps, exists := record["dependencies"]; nested && exists && !stripPackages(deps, true) {
			return false
		}
	}
	return true
}

func npmFlags(ctx context.Context, root, line string) string {
	f := strings.SplitN(line, " ", 9)
	if len(f) != 9 || f[0] != "1" || f[1] != ".M" || f[3] != "100644" || f[4] != f[3] || f[5] != f[3] || filepath.Base(f[8]) != "package-lock.json" || !filepath.IsLocal(f[8]) {
		return ""
	}
	p := filepath.Join(root, f[8])
	st, e := os.Lstat(p)
	if e != nil || !st.Mode().IsRegular() || st.Size() > 16<<20 {
		return ""
	}
	head, e := git(ctx, root, "cat-file", "blob", "HEAD:"+f[8])
	if e != nil {
		return ""
	}
	b, e := os.ReadFile(p)
	if e != nil {
		return ""
	}
	a := normalizedLock(head)
	if a == nil || !reflect.DeepEqual(a, normalizedLock(string(b))) {
		return ""
	}
	return f[8]
}
