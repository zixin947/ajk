package leftover

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/testenv"
)

// plant builds a tree without a disk. Names that end in a slash are folders.
func plant(root string, names ...string) *tree {
	t := &tree{root: root, low: strings.ToLower(filepath.ToSlash(root)) + "/", top: &node{name: filepath.Base(root), dir: true, kids: map[string]*node{}}}
	for _, name := range names {
		n := t.top
		parts := strings.Split(strings.TrimSuffix(name, "/"), "/")
		for i, part := range parts {
			k := n.kids[strings.ToLower(part)]
			if k == nil {
				k = &node{name: part, parent: n, dir: i < len(parts)-1 || strings.HasSuffix(name, "/"), kids: map[string]*node{}}
				n.kids[strings.ToLower(part)] = k
			}
			n = k
		}
	}
	return t
}

func forest(root string, names ...string) *woods {
	w := &woods{trees: []*tree{plant(root, names...)}}
	w.index()
	return w
}

func TestPathsInCommands(t *testing.T) {
	testenv.Home(t)
	w := forest(`J:\项目 一`,
		"temp/edge-profile/Default/", "temp/llvm.zip", "tools/compiler (x64)/bin/cc.exe", "build/app.exe", "docs/说明.md", "out/成片 final.mp4", "a/data/", "b/data/", "c/data/", "d/data/")
	for _, c := range []struct {
		name, text, cwd string
		code            bool
		want            []string // with ! for one that is not a path
	}{
		{"full", `7z x "J:\项目 一\temp\llvm.zip" -oJ:\其他`, "", false, []string{`temp\llvm.zip`}},
		{"blanks", `& "J:\项目 一\tools\compiler (x64)\bin\cc.exe" -v`, "", false, []string{`tools\compiler (x64)\bin\cc.exe`}},
		{"code", `cmd:"Remove-Item 'J:\\\\项目 一\\\\temp\\\\llvm.zip'"`, "", true, []string{`temp\llvm.zip`}},
		{"git bash", `rm "/j/项目 一/temp/llvm.zip"`, "", false, []string{`temp\llvm.zip`}},
		{"wsl", `ls '/mnt/j/项目 一/temp/llvm.zip'`, "", false, []string{`temp\llvm.zip`}},
		{"another drive", `ls '/x/j/项目 一/temp/other.zip'`, "", false, nil},
		{"relative", `tar -xf temp/llvm.zip -C temp`, `J:\项目 一`, false, []string{`temp\llvm.zip`}},
		{"up", `see [film](<../out/成片 final.mp4>)`, `J:\项目 一\docs`, false, []string{`out\成片 final.mp4`}},
		{"too far up", `../../../../x`, `J:\项目 一\docs`, false, nil},
		{"word", "please build it", `J:\项目 一`, false, []string{"!build"}},
		{"by name", "成片在 edge-profile 里", "", false, []string{`!temp\edge-profile`}},
		{"too common", "the data is there", "", false, nil},
		{"end of sentence", `文件在 J:\项目 一\docs\说明.md。`, "", false, []string{`docs\说明.md`}},
	} {
		var got []string
		w.find(strings.ToLower(c.text), c.cwd, c.code, func(n *node, exact bool) {
			p := n.path()
			if !exact {
				p = "!" + p
			}
			got = append(got, p)
		})
		for _, want := range c.want {
			if !slices.Contains(got, want) {
				t.Errorf("%s: found %q, not %q", c.name, got, want)
			}
		}
		if len(c.want) == 0 && len(got) > 0 {
			t.Errorf("%s: found %q", c.name, got)
		}
	}
}

func TestLinksAreDecoded(t *testing.T) {
	testenv.Home(t)
	for in, want := range map[string]string{"a%20b": "a b", "%E8%AF%B4%E6%98%8E.md": "说明.md", "100% sure": "100% sure", "%FF": "%FF"} {
		if got := plain(in); got != want {
			t.Errorf("plain(%q) = %q, want %q", in, got, want)
		}
	}
}

// A page of prose in a single line once took minutes.
func TestLongLines(t *testing.T) {
	testenv.Home(t)
	w := forest(`J:\notes`, "data/raw/1.csv")
	text := strings.Repeat("一句很长的话， and some words, ", 20000) + "data/raw"
	began, found := time.Now(), false
	w.find(text, `J:\notes`, false, func(n *node, exact bool) { found = found || exact && n.path() == `data\raw` })
	if took := time.Since(began); !found || took > 5*time.Second {
		t.Errorf("found %v after %v", found, took)
	}
}
