package scan

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/testenv"
)

func TestBunReferenceSelection(t *testing.T) {
	home, err := filepath.EvalSymlinks(testenv.Home(t))
	if err != nil {
		t.Fatal(err)
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	cache := appdir.ToolCaches(home)["bun"]
	t.Setenv("BUN_INSTALL_CACHE_DIR", cache)
	bin := t.TempDir()
	must(os.WriteFile(filepath.Join(bin, "bun"), []byte("#!/bin/sh\nexit 1\n"), 0700))
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	project := filepath.Join(home, "code/demo")
	modules := filepath.Join(project, "node_modules")
	local := filepath.Join(modules, ".bun/demo@1/node_modules/demo")
	global := filepath.Join(cache, "links/demo@1-hash/node_modules/demo")
	for _, dir := range []string{local, global, cache + "-unrelated"} {
		must(os.MkdirAll(dir, 0700))
	}
	must(os.WriteFile(filepath.Join(project, "package.json"), []byte("{}"), 0600))
	for _, dir := range []string{local, global} {
		must(os.WriteFile(filepath.Join(dir, "index.js"), []byte("ok"), 0600))
	}
	must(os.Symlink(".bun/demo@1/node_modules/demo", filepath.Join(modules, "demo")))
	must(os.Symlink(cache+"-unrelated", filepath.Join(modules, "unrelated")))
	get := func(sel *Selection) Item {
		t.Helper()
		r := RunContext(t.Context(), home, appdir.Config{}, nil, sel)
		r.SelectInteractiveCaches()
		for _, i := range r.Items {
			if i.Tool == "bun" {
				return i
			}
		}
		t.Fatal("missing cache")
		return Item{}
	}
	first := get(nil)
	if first.BunLinked || !first.DefaultSelected {
		t.Fatal("a local isolated store or stale cache/links must not block", first)
	}
	sel := &Selection{Paths: []string{cache}, IDs: map[string]bool{first.ID: true}}
	for _, pair := range [][2]string{
		{filepath.Join(modules, ".bun", "global"), filepath.Dir(filepath.Dir(global))},
		{filepath.Join(local, "file.js"), filepath.Join(global, "index.js")},
	} {
		target, err := filepath.Rel(filepath.Dir(pair[0]), pair[1])
		must(err)
		must(os.Symlink(target, pair[0]))
		if !errors.Is(first.RecheckBun(t.Context()), ErrBunChanged) {
			t.Fatal("new link missed before execution")
		}
		for _, scope := range []*Selection{nil, sel} {
			linked := get(scope)
			if !linked.BunLinked || linked.DefaultSelected || linked.Protected != "" {
				t.Fatal("linked cache must be manual", linked)
			}
			must(linked.RecheckBun(t.Context()))
			r := Result{Items: []Item{linked}}
			r.ApplyToolPreferences(nil, true)
			if r.Items[0].DefaultSelected {
				t.Fatal("preferences overrode a link")
			}
		}
		must(os.Remove(pair[0]))
	}
	if !get(sel).DefaultSelected {
		t.Fatal("stale link")
	}
}
