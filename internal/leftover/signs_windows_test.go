package leftover

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/zixin947/ajk/internal/testenv"
)

// A reason without words is one nobody sees. Every one of them has some on the
// page, in both languages, and in the command line.
func TestEverySignHasWords(t *testing.T) {
	testenv.Home(t)
	read := func(path string) string {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	words, page, line := read("../gui/assets/js/i18n.js"), read("../gui/assets/js/views/left.js"), read("../cli/leftovers_windows.go")
	var all facts
	for f := range all {
		all[f] = 1
	}
	codes := append(signs(all), signs(facts{})...)
	for _, c := range []struct {
		do   func(p *plot)
		want string
	}{
		{func(p *plot) {}, "film redo"},
		{func(p *plot) { p.words = p.words[:2] }, "film redo"},
		{func(p *plot) { p.weekAfter(p.at(0, 20)) }, "film redo untouched"},
		{func(p *plot) { p.now = p.at(7, 20) }, "film redo untouched"}, // and five days of work
		{func(p *plot) { p.oneMore(); p.weekAfter(p.at(0, 25)) }, "undone redo"},
	} {
		p := newPlot()
		c.do(p)
		p.put("temp/notes.bin", 1e5, p.began)
		found := p.parts(p.now, nil, nil, nil)
		if len(found) != 1 || strings.Join(found[0].Signs, " ") != c.want {
			t.Fatal(found, c.want)
		}
		codes = append(codes, found[0].Signs...)
	}
	slices.Sort(codes)
	codes = slices.Compact(codes)
	if want := strings.Fields("build download film newer old redo temp tool trial undone unneeded untold untouched unused"); !slices.Equal(codes, want) {
		t.Errorf("signs %q, want %q", codes, want)
	}
	for _, code := range codes {
		if n := strings.Count(words, `"left.sign.`+code+`":`) + strings.Count(words, `"left.`+code+`":`); n != 2 {
			t.Errorf("%s has words in %d languages", code, n)
		}
		if !strings.Contains(page, `"`+code+`"`) {
			t.Errorf("the page does not look for %s", code)
		}
		if !strings.Contains(line, `"`+code+`": "`) {
			t.Errorf("the command line has no words for %s", code)
		}
	}
}
