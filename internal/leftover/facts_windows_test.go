package leftover

import "testing"

func TestFactsHaveNames(t *testing.T) {
	for i, n := range factNames {
		if n == "" {
			t.Errorf("fact %d has no name", i)
		}
	}
	for f, want := range map[fact]string{fMade: "made", fSelfWord: "self:passing", fAboveWord: "above:passing", fProgram: "program", fMedia: "media", fOffice: "office", fAged: "aged", fNever: "never", fFinal: "final"} {
		if factNames[f] != want {
			t.Errorf("fact %d is called %s, want %s", f, factNames[f], want)
		}
	}
}
