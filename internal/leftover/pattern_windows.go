package leftover

import (
	"regexp"
	"regexp/syntax"
	"slices"
	"strings"
	"unicode/utf8"
)

// pattern is a regular expression that is only tried on a text with one of the
// words every match needs. Most texts have none, and looking for words is many
// times faster than looking for a match.
type pattern struct {
	*regexp.Regexp
	words []string // none if there are no such words
}

// compile takes a pattern that may be written over several lines: a line break
// and the tabs after it do not count.
func compile(s string) *pattern {
	s = breaks.ReplaceAllLiteralString(s, "")
	p := &pattern{Regexp: regexp.MustCompile(s)}
	if tree, err := syntax.Parse(s, syntax.Perl); err == nil {
		p.words = needed(tree.Simplify())
	}
	return p
}

var breaks = regexp.MustCompile(`\n(?:\t+|$)`)

// needed lists words of which every match has at least one, or none if that
// cannot be told.
func needed(re *syntax.Regexp) (words []string) {
	switch re.Op {
	case syntax.OpLiteral:
		if re.Flags&syntax.FoldCase == 0 && !slices.Contains(re.Rune, utf8.RuneError) {
			return []string{string(re.Rune)}
		}
	case syntax.OpCapture, syntax.OpPlus:
		return needed(re.Sub[0])
	case syntax.OpConcat:
		// Any part will do. The longest words are the rarest.
		for _, part := range re.Sub {
			if of := needed(part); len(of) > 0 && (len(words) == 0 || shortest(of) > shortest(words)) {
				words = of
			}
		}
	case syntax.OpAlternate:
		for _, way := range re.Sub {
			of := needed(way)
			if len(of) == 0 {
				return nil
			}
			words = append(words, of...)
		}
	}
	return words
}

func shortest(words []string) int {
	return len(slices.MinFunc(words, func(a, b string) int { return len(a) - len(b) }))
}

func (p *pattern) hopeless(s string) bool {
	return len(p.words) > 0 && !slices.ContainsFunc(p.words, func(w string) bool { return strings.Contains(s, w) })
}

func (p *pattern) MatchString(s string) bool {
	return !p.hopeless(s) && p.Regexp.MatchString(s)
}

func (p *pattern) FindStringIndex(s string) []int {
	if p.hopeless(s) {
		return nil
	}
	return p.Regexp.FindStringIndex(s)
}

func (p *pattern) FindStringSubmatch(s string) []string {
	if p.hopeless(s) {
		return nil
	}
	return p.Regexp.FindStringSubmatch(s)
}

func (p *pattern) FindAllStringIndex(s string, n int) [][]int {
	if p.hopeless(s) {
		return nil
	}
	return p.Regexp.FindAllStringIndex(s, n)
}

func (p *pattern) FindAllStringSubmatch(s string, n int) [][]string {
	if p.hopeless(s) {
		return nil
	}
	return p.Regexp.FindAllStringSubmatch(s, n)
}

func (p *pattern) FindAllStringSubmatchIndex(s string, n int) [][]int {
	if p.hopeless(s) {
		return nil
	}
	return p.Regexp.FindAllStringSubmatchIndex(s, n)
}

func (p *pattern) ReplaceAllString(s, by string) string {
	if p.hopeless(s) {
		return s
	}
	return p.Regexp.ReplaceAllString(s, by)
}

func (p *pattern) ReplaceAllLiteralString(s, by string) string {
	if p.hopeless(s) {
		return s
	}
	return p.Regexp.ReplaceAllLiteralString(s, by)
}

func (p *pattern) ReplaceAllStringFunc(s string, by func(string) string) string {
	if p.hopeless(s) {
		return s
	}
	return p.Regexp.ReplaceAllStringFunc(s, by)
}
