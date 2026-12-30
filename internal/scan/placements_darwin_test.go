package scan

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPackageAge(t *testing.T) {
	for _, tc := range []struct {
		rel   string
		delay time.Duration
		block bool
	}{
		{"alias/lib/demo.pdf", 118 * time.Second, false},
		{"alias/lib/demo.pdf", 3 * time.Minute, false},
		{"alias/lib/demo.pdf", 3*time.Minute + time.Second, true},
		{"alias/lib/credentials.yaml", 0, true},
		{"alias/lib/.env.js", 0, true},
		{"alias/id_rsa.css", 0, true},
		{"alias/lib/changed.js", -time.Hour, false},
		{"alias/test/customers.sqlite", time.Hour, true},
		{"alias/lib/catalog.db", -2 * time.Second, false},
		{"alias/lib/catalog.db", time.Hour, true},
		{"alias/private/server.key", 3 * time.Minute, false},
		{"alias/private/server.key.pem", 0, false},
		{"alias/private/client.cer", 0, false},
		{"alias/private/root.der", 0, false},
		{"alias/private/test.jks", 0, false},
		{"alias/private/sample.keystore", 0, false},
		{"alias/private/signing.p8", 0, false},
		{"alias/private/example.ppk", 0, false},
		{"alias/private/keys.jceks", 0, false},
		{"alias/private/login.json.key", 0, true},
		{"alias/private/server.key", 3*time.Minute + time.Second, true},
		{"alias/private/dhparam.pem", -3 * time.Minute, false},
		{"alias/private/dhparam.pem", -3*time.Minute - time.Second, true},
		{"alias/private/site.CRT", 0, false},
		{"alias/private/site.CRT", time.Hour, true},
		{"alias/private/signing.p12", -time.Hour, true},
		{"alias/node_modules/inner/signing.p12", 0, false},
		{".deno/slot/node_modules/@n/pkg/signing.pfx", 0, false},
		{".pnpm/slot/node_modules/pkg/certs/server.key", -time.Hour, false},
		{".pnpm/slot/node_modules/pkg/certs/root.crt", -time.Hour, false},
		{".pnpm/slot/node_modules/pkg/certs/client.CER", -time.Hour, false},
		{".pnpm/slot/node_modules/pkg/certs/server.pem", -time.Hour, false},
		{".pnpm/slot/node_modules/pkg/certs/client.p12", -time.Hour, false},
		{".pnpm/slot/node_modules/pkg/certs/server.key", 3 * time.Minute, false},
		{".pnpm/slot/node_modules/pkg/certs/server.key", 3*time.Minute + time.Second, true},
		{".pnpm/slot/node_modules/pkg/certs/root.crt", time.Hour, true},
		{".pnpm/slot/node_modules/pkg/credentials.pem", -time.Hour, true},
		{".pnpm/slot/node_modules/pkg/.env.key", -time.Hour, true},
		{".pnpm/slot/node_modules/pkg/.env", -time.Hour, true},
		{".pnpm/slot/node_modules/pkg/login.json", -time.Hour, true},
		{".pnpm/slot/node_modules/pkg/profiles/private.key", -time.Hour, true},
		{".pnpm/slot/node_modules/unknown/certs/server.key", -time.Hour, true},
		{".pnpm/slot/node_modules/pkg/certs/server.key", 0, false},
		{"alias/profiles/tls.key", 0, true},
		{"alias/credentials.pem", 0, true},
		{"alias/.env.key", 0, true},
		{"alias/id_rsa.pem", 0, true},
		{"alias/login.json", 0, false},
		{"alias/login.json", 3*time.Minute + time.Second, true},
		{"alias/.netrc", 3*time.Minute + time.Second, true},
		{"alias/json/token.json", -3*time.Minute - time.Second, true},
		{"alias/json/token.json", 3*time.Minute + time.Second, true},
		{"alias/node_modules/broken/tls.key", 0, true},
		{"alias/node_modules/inner/certs/late.key", time.Hour, true},
		{"root.crt", 0, true},
		{"root.pem", 0, true},
		{"unowned/certs/root.crt", 0, true},
		{"unowned/certs/root.key", 0, true},
		{"alias/lib/catalog.db", -time.Hour, true},
		{"alias/lib/logo.png", -time.Hour, true},
		{".pnpm/slot/node_modules/pkg/logo.png", -time.Hour, false},
		{".pnpm/slot/node_modules/pkg/scores.csv", -time.Hour, false},
		{".pnpm/slot/node_modules/pkg/logo.png", time.Hour, true},
		{".pnpm/slot/node_modules/pkg/data.db", -time.Hour, true},
		{".pnpm/slot/node_modules/pkg/examples/signer.key", -time.Hour, false},
		{".pnpm/slot/node_modules/pkg/manual.pdf", -time.Hour, true},
		{".pnpm/slot/node_modules/pkg/private.mov", -time.Hour, true},
		{"alias/examples/movie.mp4", time.Hour, true},
		{"alias/session.json", time.Hour, true},
		{"alias/note.md", time.Hour, false},
		{"alias/lib/manual", time.Hour, false},
		{"alias/archive.zip", time.Hour, false},
		{"alias/data/table.csv", 0, false},
		{"alias/credentials.h", 0, false},
		{"alias/.env", 0, true},
		{"alias/templates/integration-test.env", 0, false},
		{"alias/certs/root.keychain", 0, false},
		{"alias/build/Release/obj/generated.c", time.Hour, false},
		{"alias/build/config.gypi", time.Hour, false},
		{"alias/build/Release/orders.csv", time.Hour, true},
		{"alias/build/Release/data.sqlite", time.Hour, true},
		{"alias/node_modules/inner/debug.ts", time.Hour, false},
		{".deno/slot/node_modules/@n/pkg/app.js", 0, false},
		{".store/slot/package/index.js", 0, false},
		{".store/slot/package/new.txt", time.Hour, false},
		{".pnpm/slot/node_modules/pkg/index.js", time.Hour, false},
	} {
		t.Run(tc.rel, func(t *testing.T) {
			root := filepath.Join(sandbox(t), "node_modules")
			old := time.Now().Truncate(time.Second).Add(-3 * time.Hour)
			for _, dir := range []string{"alias", "alias/node_modules/inner", ".store/slot/package", ".deno/slot/node_modules/@n/pkg", ".pnpm/slot/node_modules/pkg"} {
				f := filepath.Join(root, dir, "package.json")
				write(t, f, `{"name":"original","version":"1.0","files":["lib"]}`)
				if err := os.Chtimes(f, old, old); err != nil {
					t.Fatal(err)
				}
			}

			p := filepath.Join(root, tc.rel)
			write(t, p, "x")
			when := old.Add(tc.delay)
			if err := os.Chtimes(p, when, when); err != nil {
				t.Fatal(err)
			}
			// A patch in place changes mtime without resetting creation.
			if err := os.Chtimes(p, time.Now(), time.Now()); err != nil {
				t.Fatal(err)
			}
			if got := protectionFor(t, root, Dependency); (got != "") != tc.block {
				t.Fatalf("delay %s, want block %v, got %q", tc.delay, tc.block, got)
			}
		})
	}
}

func TestGeneratedAndPersonalFiles(t *testing.T) {
	for _, tc := range []struct {
		root                string
		kind                Kind
		generated, personal string
	}{
		{"node_modules", Dependency, ".cache/trace.zip .prisma/backup.zip .bin/unknown.py .pnpm/node_modules/.bin/mime @types/legacy/index.d.ts .cache/index.html .cache/data.json .vitest-cache/state.json .prisma/client/index.js .astro/assets/photo.DXChXSKX_1xxgVM.webp .deno/.setup-cache.bin", ".cache/session.json .cache/totals.csv .cache/profile.jpg .cache/.env.staging.log .cache/app.db.bak .prisma/secret.key .astro/assets/resume.pdf"},
		{"test-results", TestOutput, "case/home-actual.png case/home-diff.png export.csv trace.zip steps.md data.json script.js helper.py", "case/IMG_1234.JPG exports/a.pdf recording.webm case/settings.db .auth/user.json"},
		{"coverage", TestOutput, "html/amber.png assets/photo.png report.csv lcov-report/prettify.js tools/merge.js", "tools/merge.py documents/list.tsv"},
		{"htmlcov", TestOutput, "keybd_closed_cb_family.png", "DSC01234.jpeg"},
		{"allure-results", TestOutput, "my-attachment.png 02f36fcd-c8dc-4361-b8b8-cb81d7d5d985-attachment.webm", "my-attachment.webm"},
		{"blob-report", TestOutput, "report-trace.zip my.zip", "my.pdf"},
		{"playwright-report", TestOutput, "data/" + strings.Repeat("a", 40) + ".webm", "data/mine.webm"},
		{".parcel-cache", Build, "data.mdb lock.mdb", "private.mdb"},
		{".build", Build, "build.db build.db-wal arm64-apple-macosx/debug/Demo.build/DerivedSources/resource_bundle_accessor.swift", "other/build.db"},
		{".nuxt", Build, "types/plugins.d.ts", "invoice.pdf"},
		{".svelte-kit", Build, "generated/client/app.js", "invoice.pdf"},
		{"obj", Build, "Debug/net9.0/App.AssemblyInfo.cs", "Debug/owner.key"},
		{"target", Build, "criterion/test/raw.csv site/images/banner.gif site/jacoco-it/jacoco.csv debug/build/app-5eb8bf8fa27c0244/out/generated.js aarch64-apple-darwin/release/build/bindings-abcdef0123456789/out/src/bindings.rs debug/build/pkg/out/generated.c debug/build/pkg-123/out/build/config.log release/bundle/app.dmg debug/notes.md debug/generated.json",
			"debug/.envrc release/client_secret_key.json debug/service-account-prod.json debug/app.db.bak debug/other.sqlite.backup debug/deps/store.sqlite3-shm"},
		{"__pycache__", Build, "credentials.cpython-314.pyc scratch.py calc.nbi calc.nbc", "credentials.json draft.pdf"},
		{"dist", Build, "index.d.cts index.d.mts assets/entry-123Abc78.js launch.sh media/logo-55W3Q4RM.png data/customer.tar.gz avatar.jpg export.csv", "assets/demo-walkthrough.mp4 assets/brand-guideline.pdf assets/IMG-20260718.jpg data/app.db-20261201 data/seed.sqlite-2026-12-01 0123456789abcdef.pdf"},
		{"build", Build, "generated/photo.png generated/invoice-0001.jpg reports/jacoco/test/jacocoTestReport.csv", "generated/res/IMG_1234.jpg pgdata/PG_VERSION"},
		{".angular/cache", Build, "v/angular-compiler.db v/angular-compiler.db-wal", "v/own.db"},
		{".next", Build, "dev/logs/next-development.log types/validator.ts server/pages/entry.js standalone/node_modules/sharp/dist/index.d.mts server/fix-orders.js static/media/layers.3muxcl8sz6330.png server/export.csv", "server/client_secret_1234.json server/service-account-prod.json"},
	} {
		t.Run(tc.root, func(t *testing.T) {
			h := sandbox(t)
			write(t, filepath.Join(h, "Cargo.toml"), "[package]")
			root := filepath.Join(h, tc.root)
			for _, f := range strings.Fields(tc.generated) {
				write(t, filepath.Join(root, f), "generated")
			}
			if got := protectionFor(t, root, tc.kind); got != "" {
				t.Fatal(got)
			}
			for _, f := range strings.Fields(tc.personal) {
				p := filepath.Join(root, f)
				write(t, p, "personal")
				if got := protectionFor(t, root, tc.kind); got == "" {
					t.Error(f)
				}
				if err := os.Remove(p); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestOutputPhotos(t *testing.T) {
	for _, tc := range []struct {
		root string
		kind Kind
	}{{"dist", Build}, {"playwright-report", TestOutput}, {"coverage", TestOutput}} {
		root := filepath.Join(sandbox(t), tc.root)
		for _, name := range []string{
			"photo.png", "logo.JPG", "page.jpeg", "slide.gif", "logo.webp", "icon.svg", "favicon.ico", "banner.bmp", "bg.avif", "summary.CSV",
			"screenshot-1.png", "test-failed-1.png", "IMG-Button.jpg",
			"IMG_1234-a1b2c3d4.webp", "IMG_1234-800w.jpg", "IMG_1234.8f3a2b1c.jpg",
			"_astro/IMG_1234.DsA2Bc_1_Z1abcd.webp", "static/media/IMG_1234.0123456789abcdef.jpg",
		} {
			write(t, filepath.Join(root, name), "generated")
		}
		if got := protectionFor(t, root, tc.kind); got != "" {
			t.Fatal(tc.root, got)
		}
		for _, name := range []string{
			"IMG_1234.png", "DSC01234.JPG",
			"IMG_1234 copy.jpg", "IMG_1234 拷贝.jpg", "IMG_1234副本.jpg", "IMG_1234-edited.jpg", "IMG_1234~2.jpg", "PXL_20260101_120000123.MP.jpg", "IMG_20250101_120000_1.jpg", "IMG_20250101_120000-COLLAGE.jpg",
			"IMG_E1234.jpg", "IMG_1234(1).jpg", "IMG_1234 (2).jpeg", "DJI_0001.JPG",
			"PXL_20260101_120000.jpg", "IMG-20260101-WA0001.jpg", "MVIMG_20260101.jpg",
			"GOPR0001.JPG", "P1010001.JPG", "20260101_120000.jpg",
			"截屏2026-03-01 16.20.00.png", "Screenshot 2026-03-01 at 09.41.28.png",
			"scan.heic", "scan.dng", "sheet.xlsx", "credentials.csv", ".env.png",
		} {
			p := filepath.Join(root, "sub", name)
			write(t, p, "private")
			if got := protectionFor(t, root, tc.kind); got == "" {
				t.Errorf("%s: lost %s", tc.root, name)
			}
			if err := os.Remove(p); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestEnvironmentInventory(t *testing.T) {
	h := sandbox(t)
	root := filepath.Join(h, ".venv")
	site := filepath.Join(root, "lib/python3.14/site-packages")
	write(t, filepath.Join(root, "pyvenv.cfg"), "")
	node := filepath.Join(root, "lib/node_modules/tool")
	write(t, filepath.Join(node, "package.json"), `{"name":"tool","version":"1"}`)
	write(t, filepath.Join(node, ".npmrc"), "")
	write(t, filepath.Join(node, ".netrc"), "shipped")
	write(t, filepath.Join(node, "examples/basic.png"), "asset")
	write(t, filepath.Join(node, "certs/root.crt"), "certificate")
	write(t, filepath.Join(site, "demo/seed.csv"), "abc")
	write(t, filepath.Join(site, "demo-1.dist-info/RECORD"), "demo/seed.csv,"+recordDigest("abc")+",3\ndemo-1.dist-info/RECORD,,\n")
	write(t, filepath.Join(site, "demo/__pycache__/credentials.cpython-314.pyc"), "compiled")
	kernel := filepath.Join(root, "share/jupyter/kernels/mykernel")
	write(t, filepath.Join(kernel, "kernel.json"), `{"argv":["python","-m","ipykernel_launcher"]}`)
	write(t, filepath.Join(kernel, "logo-32x32.png"), "icon")
	if got := protectionFor(t, root, Dependency); got != "" {
		t.Fatal(got)
	}
	for _, rel := range []string{"share/jupyter/kernels/mykernel/cover.png", "lib/data.csv", "bin/private.key", "lib/node_modules/tool/profile/.netrc", "lib/node_modules/other/basic.png", "lib/node_modules/other/root.crt", "share/jupyter/kernels/other/logo-64x64.png"} {
		p := filepath.Join(root, rel)
		write(t, p, "added")
		if got := protectionFor(t, root, Dependency); got == "" {
			t.Error(rel)
		}
		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRetainedReadBudget(t *testing.T) {
	h := sandbox(t)
	x, y := filepath.Join(h, "x"), filepath.Join(h, "y")
	const size = 1 << 20
	write(t, x, strings.Repeat("x", size))
	a, err := os.Lstat(x)
	if err != nil {
		t.Fatal(err)
	}
	for _, same := range []bool{false, true} {
		c := "y"
		want := int64(2 * 32 << 10)
		if same {
			c = "x"
			want = 2 * size
		}
		write(t, y, strings.Repeat(c, size))
		b, err := os.Lstat(y)
		if err != nil {
			t.Fatal(err)
		}
		budget := int64(2 * size)
		if equalFiles(t.Context(), x, a, y, b, &budget) != same || 2*size-budget != want {
			t.Errorf("same=%v read=%d want=%d", same, 2*size-budget, want)
		}
	}
}

func TestLooseScriptsAndPartialInstalls(t *testing.T) {
	for _, name := range []string{"node_modules", ".venv"} {
		root := filepath.Join(sandbox(t), name)
		for _, file := range []string{".bin/mime", ".pnpm/node_modules/.bin/mime", ".retired/lib/notes.md", "tool/main.ts", "lib/site-packages/broken.dist-info/RECORD", "bin/backup.py", "logs/install.log", "build/Release/tool", "unknown/package.json"} {
			write(t, filepath.Join(root, file), "partial")
		}
		if got := protectionFor(t, root, Dependency); got != "" {
			t.Fatal(got)
		}
		for _, file := range []string{"draft.py", "work.ipynb", "local.sh", "debug.js", "types.ts", "notes.md", "other/order.csv", "tool/secret.key"} {
			p := filepath.Join(root, file)
			write(t, p, "new")
			if got := protectionFor(t, root, Dependency); got == "" {
				t.Errorf("%s/%s not blocked", name, file)
			}
			if err := os.Remove(p); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestPythonConflictingRecords(t *testing.T) {
	root := filepath.Join(sandbox(t), ".venv")
	site := filepath.Join(root, "lib/python3.14/site-packages")
	write(t, filepath.Join(site, "shared/module.py"), "changed")
	write(t, filepath.Join(site, "a.dist-info/RECORD"), "shared/module.py,,1\nshared/table.csv,,2\na.dist-info/RECORD,,\n")
	write(t, filepath.Join(site, "partial.dist-info/RECORD"), "broken")
	if got := protectionFor(t, root, Dependency); got != "" {
		t.Fatal(got)
	}
	write(t, filepath.Join(site, "shared/table.csv"), "abc")
	record := filepath.Join(site, "b.dist-info/RECORD")
	for _, tc := range []struct {
		record string
		block  bool
	}{
		{"shared/table.csv," + recordDigest("abc") + ",3\n", true},
		{"shared/table.csv," + recordDigest("abc") + ",3\nb.dist-info/RECORD,,\n../../../../outside,,\n", true},
		{"shared/table.csv," + recordDigest("abc") + ",3\nb.dist-info/RECORD,,\n", false},
	} {
		write(t, record, tc.record)
		if got := protectionFor(t, root, Dependency); (got != "") != tc.block {
			t.Errorf("record %q: %q", tc.record, got)
		}
	}
}
