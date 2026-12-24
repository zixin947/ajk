package safety

import (
	"strings"
	"unicode"
)

// A folder renamed only in case keeps its old name in the index, and git
// compares the two exactly. Its files would pass for files git does not have.
// git folds ASCII letters alone, so any other letter with a case matches
// everything here. Finding too much only protects more.
func init() {
	trackedSpec = func(rel string) (spec, literal string) {
		var b strings.Builder
		for _, r := range rel {
			switch {
			case r == '[':
				b.WriteString("[[]") // git takes a backslash for a slash here
			case r > unicode.MaxASCII && unicode.SimpleFold(r) != r:
				b.WriteByte('*')
			default:
				b.WriteRune(r)
			}
		}
		return ":(icase,glob)" + b.String() + "/**", "0"
	}
}
