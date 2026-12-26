package leftover

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/parser"
	gotoken "go/token"
	"go/types"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/zixin947/ajk/internal/testenv"
)

// testdata/phrases.txt has something people say for every word of every pattern:
// below the name of a pattern stand texts it finds something in, and those that
// begin with "- ", in which it finds nothing. \n is a new line, \_ a blank at an
// end, and \# begins what is no name. Whoever adds a word adds a line, and a word that is lost, or that another
// one hides, is noticed.
func TestEveryWordIsHeard(t *testing.T) {
	testenv.Home(t)
	says := phrases(t)
	all := patterns(t)
	all["staying"] = breaks.ReplaceAllLiteralString(staying, "")
	for name, p := range all {
		whole := compile(p)
		for _, s := range says[name] {
			if not := strings.HasPrefix(s, "- "); whole.MatchString(strings.TrimPrefix(s, "- ")) == not {
				t.Errorf("%s: %q, want %v", name, s, !not)
			}
		}
		if len(says[name]) == 0 {
			t.Errorf("%s: no phrase", name)
		}
		for what, rest := range without(p) {
			if part := regexp.MustCompile(rest); !slices.ContainsFunc(says[name], func(s string) bool { return tells(whole, part, s) }) {
				t.Errorf("%s: no phrase needs %q", name, what)
			}
		}
		delete(says, name)
	}
	for name := range says {
		t.Errorf("there is no pattern %s", name)
	}
}

// tells says that two patterns find different things in a text.
func tells(whole *pattern, part *regexp.Regexp, s string) bool {
	return fmt.Sprint(whole.Regexp.FindAllStringSubmatchIndex(s, -1)) != fmt.Sprint(part.FindAllStringSubmatchIndex(s, -1))
}

func phrases(t *testing.T) map[string][]string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "phrases.txt"))
	if err != nil {
		t.Fatal(err)
	}
	says, name := map[string][]string{}, ""
	for line := range strings.Lines(string(b)) {
		line = strings.TrimRight(line, "\r\n")
		if title, ok := strings.CutPrefix(line, "# "); ok {
			if name = title; says[name] != nil {
				t.Fatal("twice: ", name)
			}
			says[name] = []string{}
		} else if line != "" {
			says[name] = append(says[name], strings.NewReplacer(`\n`, "\n", `\_`, " ", `\#`, "#").Replace(line))
		}
	}
	return says
}

// patterns reads the source for every pattern, by the name it has there.
func patterns(t *testing.T) map[string]string {
	t.Helper()
	fset := gotoken.NewFileSet()
	names, err := filepath.Glob("*_windows.go")
	if err != nil {
		t.Fatal(err)
	}
	var files []*ast.File
	for _, name := range names {
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	info := types.Info{Types: map[ast.Expr]types.TypeAndValue{}}
	// Only what a constant text is matters. Other packages are not looked at.
	(&types.Config{Error: func(error) {}}).Check("leftover", fset, files, &info)
	all := map[string]string{}
	for _, f := range files {
		var in []ast.Node
		ast.Inspect(f, func(n ast.Node) bool {
			if n == nil {
				in = in[:len(in)-1]
				return true
			}
			in = append(in, n)
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if to, ok := call.Fun.(*ast.Ident); !ok || to.Name != "compile" {
				return true
			}
			name := ""
			for i, n := range in {
				switch n := n.(type) {
				case *ast.ValueSpec:
					name = n.Names[0].Name
					for k, v := range n.Values {
						if v == in[i+1] {
							name = n.Names[k].Name
						}
					}
				case *ast.KeyValueExpr:
					name += "." + types.ExprString(n.Key)
				}
			}
			v := info.Types[call.Args[0]].Value
			if v == nil || name == "" || all[name] != "" {
				t.Fatalf("%s: a pattern has to be a constant text, with a name of its own: %q", fset.Position(call.Pos()), name)
			}
			all[name] = breaks.ReplaceAllLiteralString(constant.StringVal(v), "")
			return true
		})
	}
	if len(all) < 100 {
		t.Fatal("patterns: ", len(all))
	}
	return all
}

// without lists what a pattern becomes when one of the ways it can go on is left
// out, or one of the Chinese letters it can go on with. What it shares with others
// is seen to there.
func without(p string) map[string]string {
	out := map[string]string{}
	mine := func(at int) bool {
		for _, shared := range []string{staying, atEnd, atWork} {
			shared = breaks.ReplaceAllLiteralString(shared, "")
			for from := 0; p != shared; {
				i := strings.Index(p[from:], shared)
				if i < 0 {
					break
				}
				if from += i; at >= from && at < from+len(shared) {
					return false
				}
				from += len(shared)
			}
		}
		return true
	}
	type group struct {
		from int
		bars []int
	}
	open := []group{{}}
	shut := func(to int) {
		g := open[len(open)-1]
		open = open[:len(open)-1]
		if len(g.bars) == 0 {
			return
		}
		ends := append(slices.Clone(g.bars), to)
		for from, i := g.from, 0; i < len(ends); i++ {
			cut, stop := from, ends[i]
			if i == 0 {
				stop++ // with the bar after it, and else with the one before
			} else {
				cut--
			}
			if mine(from) {
				out[fmt.Sprintf("%s at %d", p[from:ends[i]], from)] = p[:cut] + p[stop:]
			}
			from = ends[i] + 1
		}
	}
	for i := 0; i < len(p); i++ {
		switch p[i] {
		case '\\':
			i++
		case '[':
			end := i + 1
			for end < len(p) && (p[end] != ']' || end == i+1) {
				if p[end] == '\\' {
					end++
				}
				end++
			}
			set := []rune(p[i+1 : end])
			for k, r := range set {
				if len(set) > 1 && set[0] != '^' && unicode.Is(unicode.Han, r) && mine(i) {
					out[fmt.Sprintf("%c of [%s] at %d", r, string(set), i)] = p[:i+1] + string(slices.Concat(set[:k], set[k+1:])) + p[end:]
				}
			}
			i = end
		case '(':
			from := i + 1
			if strings.HasPrefix(p[from:], "?") {
				from += strings.IndexAny(p[from:], ":)") + 1
			}
			if i = from - 1; p[i] != ')' { // or else it is only a flag
				open = append(open, group{from: from})
			}
		case ')':
			shut(i)
		case '|':
			open[len(open)-1].bars = append(open[len(open)-1].bars, i)
		}
	}
	shut(len(p))
	return out
}

func TestWithout(t *testing.T) {
	testenv.Home(t)
	got := slices.Sorted(maps.Values(without(`a(?:b|c\|)[好着](d|e|f)|g`)))
	want := []string{`a(?:b)[好着](d|e|f)|g`, `a(?:b|c\|)[好](d|e|f)|g`, `a(?:b|c\|)[好着](d|e)|g`, `a(?:b|c\|)[好着](d|e|f)`, `a(?:b|c\|)[好着](d|f)|g`, `a(?:b|c\|)[好着](e|f)|g`, `a(?:b|c\|)[着](d|e|f)|g`, `a(?:c\|)[好着](d|e|f)|g`, `g`}
	if slices.Sort(want); !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
}
