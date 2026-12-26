package dupes

import (
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/zixin947/ajk/internal/leftover"
)

// shown is how many places a unit names. The number of all is given as well.
const shown = 5

var written = set(".md .txt .html .htm .rst .py .ps1 .cmd .bat .sh .cs .js .ts .toml .yaml .yml .jsx .csproj")

func generated(p string) bool {
	return strings.Contains(p, ".filelistabsolute.") || strings.HasSuffix(p, "cmakecache.txt") || strings.Contains(p, `\obj\`)
}

func tidy(s string) string {
	s = strings.ToLower(s)
	s = strings.ReplaceAll(s, "%20", " ")
	s = strings.ReplaceAll(s, "/", `\`)
	for strings.Contains(s, `\\`) {
		s = strings.ReplaceAll(s, `\\`, `\`)
	}
	return s
}

func text(b []byte) string { return tidy(leftover.Decode(b)) }

// words makes the text in a project file searchable. Some are packed, and some
// write two bytes for each character, starting anywhere.
func words(b []byte) string {
	if len(b) > 2 && b[0] == 0x1f && b[1] == 0x8b {
		if r, err := gzip.NewReader(bytes.NewReader(b)); err == nil {
			if u, err := io.ReadAll(io.LimitReader(r, 128<<20)); err == nil {
				b = u
			}
		}
	}
	out := []string{string(b)}
	for from := 0; from < min(2, len(b)); from++ {
		out = append(out, leftover.Wide(b[from:], false), leftover.Wide(b[from:], true))
	}
	return tidy(strings.Join(out, "\n"))
}

// find looks for a path below the root in a text of the project, however much
// of it is spelled out. count says how often each name occurs.
func (f *finder) find(s, low, doc string, count map[string]int) int {
	letter := func(r rune) bool {
		return unicode.IsLetter(r) && r < 0x2e80 || unicode.IsDigit(r) || r == '_' || r == '-'
	}
	name := filepath.Base(low)
	for from := 0; ; {
		j := strings.Index(s[from:], name)
		if j < 0 {
			return -1
		}
		j += from
		from = j + len(name)
		l, _ := utf8.DecodeLastRuneInString(s[:j])
		r, _ := utf8.DecodeRuneInString(s[from:])
		if letter(l) || letter(r) {
			continue
		}
		// Walk the path to the left as far as it is spelled out.
		c, rest, k := 1, filepath.Dir(low), j
		for k > 0 && s[k-1] == '\\' && len(rest) > len(f.lroot) && strings.HasSuffix(s[:k-1], filepath.Base(rest)) {
			k -= 1 + len(filepath.Base(rest))
			rest = filepath.Dir(rest)
			c++
		}
		if k > 0 && s[k-1] == '\\' {
			// ..\ and .\ start from where the document is.
			d, q := filepath.Dir(doc), k
			for q > 0 && s[q-1] == '\\' && strings.HasSuffix(s[:q-1], "..") {
				d, q = filepath.Dir(d), q-3
			}
			if q == k && strings.HasSuffix(s[:k-1], ".") {
				q = k - 2
			}
			if q < k && d != rest || q == k && !strings.HasSuffix(s[:k-1], filepath.Base(f.lroot)) {
				continue // the same name below some other folder
			}
			return j
		}
		if c == 1 && count[name] > 1 && filepath.Dir(doc) != filepath.Dir(low) {
			continue
		}
		return j
	}
}

type document struct {
	path, low string
	outside   bool // of another project, where only a full path counts
}

// mentions only warns. It never decides which copy stays, and finding none does
// not mean that nothing uses a thing.
func (f *finder) mentions(units []*Unit) {
	for _, u := range units {
		u.Mentions, u.AltMentions = []string{}, []string{}
	}
	if len(units) == 0 {
		return
	}
	count := map[string]int{}
	seen := map[string]bool{}
	var small, large []document
	for _, x := range f.files {
		count[filepath.Base(x.low)]++
		f.up(x.low, func(d string) bool {
			if !seen[d] {
				seen[d] = true
				count[filepath.Base(d)]++
			}
			return true
		})
		if x.size == 0 || x.bad || generated(x.low) || f.skip(x.low) {
			continue
		}
		d := document{path: x.path, low: x.low}
		if e := filepath.Ext(x.low); written[e] && x.size <= 2<<20 {
			small = append(small, d)
		} else if leftover.Edited(x.low) && e != ".fbx" && x.size <= 64<<20 { // of those there may be many
			large = append(large, d)
		}
	}
	var mu sync.Mutex
	here, there := make([][]string, len(units)), make([][]string, len(units))
	search := func(d document, s string, line bool) {
		if d.outside && !strings.Contains(s, f.lroot+`\`) {
			return
		}
		where := func(low string) string {
			if len(low) <= len(f.lroot) || under(low, d.low) {
				return ""
			}
			j := -1
			if !d.outside {
				j = f.find(s, low, d.low, count)
			} else if k := strings.Index(s, low); k >= 0 {
				j = k
			}
			if j < 0 {
				return ""
			}
			p := strings.TrimPrefix(d.path, f.root+`\`)
			if !line {
				return p
			}
			return fmt.Sprintf("%s:%d", p, 1+strings.Count(s[:j], "\n"))
		}
		for n, u := range units {
			a, b := where(u.low), ""
			if u.Alt {
				b = where(u.keepLow)
			}
			mu.Lock()
			if a != "" {
				here[n] = append(here[n], a)
			}
			if b != "" {
				there[n] = append(there[n], b)
			}
			mu.Unlock()
		}
	}
	pool(f.ctx, len(small), 8, func(i int) {
		if b, err := os.ReadFile(small[i].path); err == nil && len(b) > 0 {
			search(small[i], text(b), true)
		}
	})
	// These take many times their size in memory.
	pool(f.ctx, len(large), 2, func(i int) {
		if b, err := os.ReadFile(large[i].path); err == nil && len(b) > 0 {
			search(large[i], words(b), false)
		}
	})
	if !f.elsewhere(func(d document, b []byte) { search(d, text(b), true) }) {
		f.warnings = append(f.warnings, "其他项目太多，只搜了一部分里的引用")
	}
	first := func(all []string) []string {
		// The project's own come first.
		slices.SortFunc(all, func(a, b string) int {
			if x, y := filepath.IsAbs(a), filepath.IsAbs(b); x != y {
				if x {
					return 1
				}
				return -1
			}
			return strings.Compare(a, b)
		})
		return append([]string{}, all[:min(len(all), shown)]...)
	}
	for n, u := range units {
		u.Mentioned, u.AltMentioned = len(here[n]), len(there[n])
		u.Mentions, u.AltMentions = first(here[n]), first(there[n])
	}
}

// elsewhere reads the documents of the other projects. A script of one often
// starts a program that lies in another. Each is read by itself, so that a slow
// disk only holds up its own. It says whether all were read in time.
func (f *finder) elsewhere(read func(document, []byte)) bool {
	ctx, cancel := context.WithTimeout(f.ctx, 30*time.Second)
	defer cancel()
	// The home holds far too much that is no project.
	seen := map[string]bool{}
	for _, name := range homes(f.o.Home) {
		seen[strings.ToLower(filepath.Clean(name))] = true
	}
	var roots []string
	for _, root := range f.o.Others {
		low := strings.ToLower(filepath.Clean(root))
		if !seen[low] && !under(f.lroot, low) && !under(low, f.lroot) {
			seen[low] = true
			roots = append(roots, root)
		}
	}
	pool(ctx, len(roots), 8, func(i int) {
		_ = filepath.WalkDir(roots[i], func(p string, d fs.DirEntry, err error) error {
			if ctx.Err() != nil {
				return filepath.SkipAll
			}
			if err != nil {
				return nil
			}
			q := strings.ToLower(p)
			if d.IsDir() {
				// A project inside of another is read once.
				if n := filepath.Base(q); p != roots[i] && (seen[q] || private(n) || n == "node_modules" || n == "site-packages") {
					return filepath.SkipDir
				}
				return nil
			}
			if !d.Type().IsRegular() || !written[filepath.Ext(q)] || generated(q) {
				return nil
			}
			if i, err := d.Info(); err != nil || i.Size() == 0 || i.Size() > 2<<20 || distant(i) {
				return nil
			}
			if b, err := os.ReadFile(p); err == nil && len(b) > 0 {
				read(document{path: p, low: q, outside: true}, b)
			}
			return nil
		})
	})
	return ctx.Err() == nil
}
