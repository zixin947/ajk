package scan

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestOutputEvidence(t *testing.T) {
	h := sandbox(t)
	for _, n := range []string{"coverage/main.go", "test-results/.last-run.json", "bin/script.sh", "app.csproj", "out/manual.pdf", "next.config.js", "screenshots/x.png", "reports/report.html", ".pytest_cache/CACHEDIR.TAG", ".pytest_cache/README.md"} {
		write(t, filepath.Join(h, n), "manual")
	}
	os.Symlink(filepath.Join(h, "coverage"), filepath.Join(h, "playwright-report"))
	if r := scanRoot(h); len(r.Items) != 0 {
		t.Fatal(r.Items)
	}
	if _, e := git(t.Context(), h, "init"); e != nil {
		t.Fatal(e)
	}
	write(t, filepath.Join(h, ".gitignore"), "coverage/\ntest-results/\nout/\nbin/\n")
	if r := scanRoot(h); len(r.Items) != 1 || r.Items[0].Kind != "test-output" {
		t.Fatal(r.Items)
	}
	for _, n := range []string{"coverage/lcov.info", "test-results/auth.json", "out/_next/static/x.js"} {
		write(t, filepath.Join(h, n), "data")
	}
	old := time.Now().Add(-720 * time.Hour)
	for _, n := range []string{"coverage/lcov.info", "coverage"} {
		if e := os.Chtimes(filepath.Join(h, n), old, old); e != nil {
			t.Fatal(e)
		}
	}
	r := scanRoot(h)
	if len(r.Items) != 3 {
		t.Fatal(r.Items)
	}
	for _, i := range r.Items {
		if i.DefaultSelected || filepath.Base(i.Path) == "test-results" && i.Protected == "" {
			t.Fatal(i)
		}
	}
}

func TestMarkedCache(t *testing.T) {
	h := sandbox(t)
	d := filepath.Join(h, ".pytest_cache")
	tag := filepath.Join(d, "CACHEDIR.TAG")
	write(t, tag, cacheSignature+"\n")
	r := scanRoot(h)
	if len(r.Items) != 1 || r.Items[0].Kind != TestOutput || !r.Items[0].OutputValid() {
		t.Fatal(r)
	}
	for _, n := range []string{"auth.json", "storageState.json", "video.webm", ".git", ".env", "test.pem"} {
		if r.Items[0].EntryReason(n) == "" {
			t.Fatal(n)
		}
	}
	write(t, tag, "invalid")
	if r.Items[0].OutputValid() || len(scanRoot(h).Items) > 0 {
		t.Fatal("invalid tag")
	}
}

func TestOutputMarkers(t *testing.T) {
	for name, files := range map[string][]string{
		".nyc_output":       {".nyc_output/run.json"},
		"playwright-report": {"playwright.config.ts", "playwright-report/index.html"},
		"blob-report":       {"playwright.config.ts", "blob-report/report.zip"},
		".tox":              {"tox.ini"}, ".nox": {"noxfile.py"},
		".mypy_cache": {"mypy.ini"}, ".ruff_cache": {".ruff_cache/CACHEDIR.TAG"},
		"htmlcov":          {"htmlcov/status.json", "htmlcov/index.html"},
		"TestResults":      {"TestResults/test.trx"},
		"allure-results":   {"allure-results/abc-result.json"},
		"allure-report":    {"allure-report/widgets/summary.json", "allure-report/index.html"},
		"storybook-static": {"storybook-static/index.html", "storybook-static/iframe.html"},
		".svelte-kit":      {"svelte.config.js", ".svelte-kit/tsconfig.json"},
		".nuxt":            {".nuxt/nuxt.d.ts"}, ".output": {"nuxt.config.ts", ".output/nitro.json"},
		".parcel-cache":  {"package.json", ".parcel-cache/data.mdb"},
		".angular/cache": {"angular.json"},
		"bin":            {"a.csproj", "bin/Debug/net9.0/app.deps.json"},
		"obj":            {"a.csproj", "obj/project.assets.json"},
		".build":         {"Package.swift", ".build/build.db"},
	} {
		t.Run(name, func(t *testing.T) {
			h, err := filepath.EvalSymlinks(sandbox(t))
			if err != nil {
				t.Fatal(err)
			}
			if _, err = git(t.Context(), h, "init"); err != nil {
				t.Fatal(err)
			}
			write(t, filepath.Join(h, ".gitignore"), name+"/\n")
			d := filepath.Join(h, name)
			mkdir(t, d)
			if _, ok := output(d); ok {
				t.Fatal("name alone")
			}
			for _, f := range files {
				write(t, filepath.Join(h, f), cacheSignature)
			}
			r := scanRoot(h)
			if len(r.Items) != 1 || r.Items[0].Path != d || !r.Items[0].OutputValid() {
				t.Fatal(r)
			}
		})
	}
}

func TestLinkedReportIgnored(t *testing.T) {
	h := sandbox(t)
	outside := t.TempDir()
	write(t, filepath.Join(outside, "index.html"), "playwrightReportBase64")
	write(t, filepath.Join(h, "playwright.config.ts"), "")
	if err := os.Symlink(outside, filepath.Join(h, "playwright-report")); err != nil {
		t.Skip(err)
	}
	if got := scanRoot(h); len(got.Items) != 0 {
		t.Fatal(got)
	}
}

func TestCachePackageNames(t *testing.T) {
	for _, k := range []Kind{AgentVersion, AgentCache} {
		i := Item{Kind: k}
		for _, n := range []string{"js-tokens", "oauth", "session.js", "login.ts", "@auth", "logs.js", "history.js", "tokenizer"} {
			if r := i.EntryReason(n); r != "" {
				t.Errorf("%s: %s", n, r)
			}
		}
		for _, n := range []string{"auth.json", "credentials.json", "config.toml", "settings.json", "data.db", "logs.sqlite-wal", ".env", "private.key", "id_rsa", "key.pem", "events.jsonl"} {
			if i.EntryReason(n) == "" {
				t.Errorf("allowed %s", n)
			}
		}
	}
}
