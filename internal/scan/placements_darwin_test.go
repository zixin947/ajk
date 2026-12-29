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
		{"alias/lib/index.js", 118 * time.Second, false},
		{"alias/lib/index.js", 3 * time.Minute, false},
		{"alias/lib/index.js", 3*time.Minute + time.Second, true},
		{"alias/lib/credentials.yaml", 0, true},
		{"alias/lib/.env.js", 0, true},
		{"alias/id_rsa.css", 0, true},
		{"alias/lib/changed.js", -time.Hour, false},
		{"alias/test/customers.sqlite", time.Hour, true},
		{"alias/examples/movie.mp4", time.Hour, true},
		{"alias/session.json", time.Hour, true},
		{"alias/note.md", time.Hour, true},
		{"alias/lib/manual", time.Hour, true},
		{"alias/archive.zip", time.Hour, true},
		{"alias/data/table.csv", 0, false},
		{"alias/credentials.h", 0, false},
		{"alias/.env", 0, true},
		{"alias/templates/integration-test.env", 0, false},
		{"alias/certs/root.keychain", 0, false},
		{"alias/build/Release/obj/generated.c", time.Hour, false},
		{"alias/build/config.gypi", time.Hour, false},
		{"alias/build/Release/orders.csv", time.Hour, true},
		{"alias/build/Release/data.sqlite", time.Hour, true},
		{"alias/node_modules/inner/debug.ts", time.Hour, true},
		{".deno/slot/node_modules/@n/pkg/app.js", 0, false},
		{".store/slot/package/index.js", 0, false},
		{".store/slot/package/new.txt", time.Hour, true},
		{".pnpm/slot/node_modules/pkg/index.js", time.Hour, true},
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
			binding := filepath.Join(root, "alias/binding.gyp")
			write(t, binding, "{}")
			if err := os.Chtimes(binding, old, old); err != nil {
				t.Fatal(err)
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
		{"node_modules", Dependency, ".cache/trace.zip .cache/index.html .cache/totals.csv .cache/data.json .vitest-cache/state.json .prisma/client/index.js .astro/assets/photo.DXChXSKX_1xxgVM.webp .deno/.setup-cache.bin", ".cache/session.json .cache/profile.jpg .cache/.env.staging.log .cache/app.db.bak .prisma/secret.key .prisma/backup.zip .astro/assets/resume.pdf"},
		{"test-results", TestOutput, "case/test-failed-1.png trace.zip steps.md export.csv data.json script.js", "case/photo.png exports/a.pdf recording.webm case/settings.db .auth/user.json"},
		{"coverage", TestOutput, "favicon.png lcov-report/sort-arrow-sprite.png tools/merge.js", "tools/merge.py assets/photo.png documents/list.tsv"},
		{"htmlcov", TestOutput, "keybd_closed_cb_900cfef5.png favicon_32_cb_c827f16f.png", "keybd_closed_cb_family.png"},
		{"allure-results", TestOutput, "02f36fcd-c8dc-4361-b8b8-cb81d7d5d985-attachment.png", "my-attachment.png"},
		{"blob-report", TestOutput, "report-trace.zip", "my.zip"},
		{"target", Build, "doc/static.files/favicon-32x32-eab170b8.png site/jacoco/jacoco-resources/report.gif site/jacoco/jacoco.csv debug/build/pkg-123/out/build/config.log debug/demo.d release/bundle/app.dmg debug/example.dSYM/Contents/Info.plist debug/deps/tool.d x86_64-apple-darwin/release/custom/file.rs criterion/unit/raw.json nextest/tool/memo.txt",
			"debug/local/notes.txt release/tools/record.rs debug/notes.md debug/.envrc release/client_secret_key.json debug/service-account-prod.json debug/app.db.bak debug/other.sqlite.backup debug/deps/store.sqlite3-shm"},
		{"__pycache__", Build, "module.cpython-314.pyc", "scratch.py"},
		{"dist", Build, "index.d.cts index.d.mts launch.sh assets/logo-ABcd0123.jpg _astro/photo.DXChXSKX_1xxgVM.webp", "assets/demo-walkthrough.mp4 assets/brand-guideline.pdf assets/IMG-20260718.jpg assets/photo-abcdefgh.png data/app.db-20261201 data/seed.sqlite-2026-12-01 data/customer.tar.gz export.csv"},
		{"build", Build, "generated/res/icons/icon.png intermediates/res/cover.jpg reports/jacoco/html/jacoco-resources/greenbar.gif", "generated/photo.png generated/invoice-0001.jpg pgdata/PG_VERSION"},
		{".next", Build, "dev/logs/next-development.log standalone/node_modules/sharp/dist/index.d.mts server/fix-orders.js", "server/export.csv server/client_secret_1234.json server/service-account-prod.json"},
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

func TestEnvironmentInventory(t *testing.T) {
	h := sandbox(t)
	root := filepath.Join(h, ".venv")
	site := filepath.Join(root, "lib/python3.14/site-packages")
	write(t, filepath.Join(root, "pyvenv.cfg"), "")
	write(t, filepath.Join(site, "demo/seed.csv"), "abc")
	write(t, filepath.Join(site, "demo-1.dist-info/RECORD"), "demo/seed.csv,,3\ndemo-1.dist-info/RECORD,,\n")
	write(t, filepath.Join(site, "demo/__pycache__/seed.cpython-314.pyc"), "compiled")
	kernel := filepath.Join(root, "share/jupyter/kernels/mykernel")
	write(t, filepath.Join(kernel, "kernel.json"), `{"argv":["python","-m","ipykernel_launcher"]}`)
	write(t, filepath.Join(kernel, "logo-32x32.png"), "icon")
	if got := protectionFor(t, root, Dependency); got != "" {
		t.Fatal(got)
	}
	for _, rel := range []string{"share/jupyter/kernels/mykernel/cover.png", "share/weights/model.safetensors", "lib/python3.14/site-packages/demo/backend.json", "lib/README", "lib/data.csv", "bin/private", "share/jupyter/kernels/other/logo-64x64.png"} {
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

func TestWorkspaceLauncher(t *testing.T) {
	const shim = "#!/bin/sh\nbasedir=$(dirname \"$0\")\nexec node \"$basedir_abs\"/'../../../cli/cli.js' \"$@\"\n"
	for _, tc := range []struct {
		trailer string
		block   bool
	}{
		{"# cmd-shim-target=../../../cli/cli.js\n", false},
		{"# cmd-shim-target=../../../other.js\n", true},
		{"", true},
	} {
		root := filepath.Join(sandbox(t), "packages/web/node_modules")
		write(t, filepath.Join(root, ".bin/mycli"), shim+tc.trailer)
		if got := protectionFor(t, root, Dependency); (got != "") != tc.block {
			t.Errorf("trailer %q: %q", tc.trailer, got)
		}
	}
}
