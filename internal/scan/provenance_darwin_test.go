package scan

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestPersonalKinds(t *testing.T) {
	for _, tc := range []struct {
		root  string
		kind  Kind
		files string
	}{
		{"node_modules", Dependency, ".bin/deploy.sh .bin/upload extra/report.bin @loose/nested/unknown.txt .cache/snap.heic .pnpm/meeting.m4a .vite/tmp/custom.pdf pkg/images/clip.webm pkg/key.kdbx pkg/profile/user.rb pkg/contract.pages pkg/src/me.sqlite-shm"},
		{".venv", Dependency, "lib/memo.docx lib/voice.wav lib/session.m4v lib/python3.14/site-packages/team.webp lib/code.swift lib64/users.ppk share/notes.pdf"},
		{"target", Build, "debug/deps/private.sqlite3 debug/build/foo/out/photos.jpg debug/.fingerprint/saved.mov debug/incremental/code.pdf release/work/finish.sh debug/talk.opus release/me.xlsx debug/auth.json debug/archive/data.duckdb debug/tasks/run.rs debug/db.db3-wal debug/local.sqlite3-journal debug/profiles/Cookies"},
		{".next", Build, "server/test.sqlite server/helper.zip cache/images/manual/sample.webp static/media/family.jpg standalone/.env static/data/session.json"},
		{"test-results", TestOutput, "film/clip.webm output/plan.ods nested/pic.tiff tail/meeting.aac"},
		{"playwright-report", TestOutput, "data/mine.mp4 data/" + strings.Repeat("a", 39) + ".webm data/extra/" + strings.Repeat("a", 40) + ".webm"},
		{"coverage", TestOutput, "extras/report.csv assets/voice.mp3"},
		{".target.ajk-deleting-AAAAAAAAAAAAAAAAAAAAAAAAAA", Build, "nested/run.csv nested/hold.sqlite3"},
	} {
		for _, rel := range strings.Fields(tc.files) {
			t.Run(tc.root+"/"+rel, func(t *testing.T) {
				h := sandbox(t)
				root := filepath.Join(h, tc.root)
				if tc.root == "node_modules" {
					installedPackage(t, filepath.Join(root, "pkg"), `{"name":"pkg","version":"1"}`)
				}
				write(t, filepath.Join(h, "Cargo.toml"), "[package]")
				write(t, filepath.Join(root, rel), "personal")
				if r := protectionFor(t, root, tc.kind); r == "" {
					t.Error("unclaimed file accepted")
				}
			})
		}
	}
}

func TestToolOutputs(t *testing.T) {
	for _, tc := range []struct {
		root string
		kind Kind
		rel  string
	}{
		{"target", Build, "debug/build/sqlite3-abcdef0123456789/out/generated.c"},
		{"target", Build, "debug/build/app-5eb8bf8fa27c0244/out/generated.js"},
		{"target", Build, "aarch64-apple-darwin/release/build/bindings-abcdef0123456789/out/src/bindings.rs"},
		{".next", Build, "cache/images/" + strings.Repeat("a", 43) + "/3600.1768000000000." + strings.Repeat("b", 43) + "." + strings.Repeat("c", 43) + ".webp"},
		{".next", Build, "types/validator.ts"}, {".next", Build, "server/pages/entry.js"},
		{".nuxt", Build, "types/plugins.d.ts"}, {".svelte-kit", Build, "generated/client/app.js"},
		{"dist", Build, "assets/entry-123Abc78.js"},
		{"obj", Build, "Debug/net9.0/App.AssemblyInfo.cs"},
		{".build", Build, "arm64-apple-macosx/debug/Demo.build/DerivedSources/resource_bundle_accessor.swift"},
		{"test-results", TestOutput, "helper.py"},
		{"playwright-report", TestOutput, "data/" + strings.Repeat("a", 40) + ".webm"},
		{"playwright-report", TestOutput, "data/" + strings.Repeat("0", 40) + ".png"},
		{"coverage", TestOutput, "lcov-report/prettify.js"},
		{".parcel-cache", Build, "data.mdb"},
	} {
		t.Run(tc.root+"/"+tc.rel, func(t *testing.T) {
			h := sandbox(t)
			write(t, filepath.Join(h, "Cargo.toml"), "[package]")
			root := filepath.Join(h, tc.root)
			write(t, filepath.Join(root, tc.rel), "generated")
			if r := protectionFor(t, root, tc.kind); r != "" {
				t.Error(r)
			}
		})
	}
}
func TestPublishedEnv(t *testing.T) {
	for _, tc := range []struct {
		name, files string
		delay       time.Duration
		block       bool
	}{
		{"same", "", 0, false}, {"explicit", `,"files":[".env"]`, 0, false},
		{"excluded", `,"files":["index.js","lib/"]`, 0, true}, {"late", "", time.Hour, true},
		{"older", "", -time.Hour, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := filepath.Join(sandbox(t), "node_modules")
			manifest := filepath.Join(root, "pkg/package.json")
			env := filepath.Join(root, "pkg/.env")
			write(t, manifest, `{"name":"pkg","version":"1"`+tc.files+"}")
			write(t, env, "example")
			if tc.delay != 0 {
				at := time.Now().Add(tc.delay)
				if e := os.Chtimes(env, at, at); e != nil {
					t.Fatal(e)
				}
			}
			if got := protectionFor(t, root, Dependency); (got != "") != tc.block {
				t.Errorf("blocked=%v reason=%q", tc.block, got)
			}
		})
	}
}
func TestLauncherContents(t *testing.T) {
	for _, script := range []string{
		"#!/bin/sh\nbasedir=$(dirname \"$0\")\nexec node \"$basedir/../pkg/bin/run.js\" \"$@\"\n",
		"#!/bin/sh\necho \"back up $@\"\n",
		"#!/bin/sh\nbasedir=$(dirname \"$0\")\nexec node \"$basedir/../../backup.sh\" \"$@\"\n",
	} {
		root := filepath.Join(sandbox(t), "node_modules")
		write(t, filepath.Join(root, "pkg/package.json"), `{"name":"pkg","version":"1"}`)
		write(t, filepath.Join(root, "pkg/bin/run.js"), "demo")
		write(t, filepath.Join(root, ".bin/run"), script)
		if got := protectionFor(t, root, Dependency); (got == "") != strings.Contains(script, "/pkg/") {
			t.Errorf("launcher %q: %q", script, got)
		}
	}
}
func TestRetainedCopies(t *testing.T) {
	for _, tc := range []struct {
		file, other, data string
		allow             bool
	}{
		{".next/standalone/.env", ".env", "same", true},
		{".next/standalone/store/db.sqlite", "data/seed.sqlite", "same", true},
		{"target/debug/resources/cover.png", "resources/cover.png", "same", true},
		{"target/debug/resources/data.sqlite", "resources/seed.bin", "same", true},
		{"target/audio.opus", "media/sound.opus", "same", true},
		{"node_modules/unknown/report.docx", "reports/report.docx", "same", true},
		{".venv/lib/session.wav", "original/session.wav", "same", true},
		{"test-results/rec.m4a", "original/rec.m4a", "same", true},
		{"target/debug/data.db", "store/data.db", "diff", false},
		{"target/debug/data.db", "store/data.db", "different", false},
		{"target/debug/data.db", "target/release/data.db", "same", false},
		{"target/debug/data.db", "sub/node_modules/pkg/data.db", "same", false},
		{"target/debug/data.db", "sub/dist/data.db", "same", false},
		{"target/debug/data.db", ".dist.ajk-deleting-AAAAAAAAAAAAAAAAAAAAAAAAAA/data.db", "same", false},
		{"target/debug/data.db", "alias.db", "link", false},
		{"target/debug/data.db", "alias/data.db", "dirlink", false},
		{"target/debug/data.db", "src/data.db", "worktree", false},
		{"target/debug/data.db", "Dropbox/data.db", "same", false},
	} {
		t.Run(tc.file+"/"+tc.other, func(t *testing.T) {
			h := sandbox(t)
			dest := filepath.Join(h, tc.file)
			write(t, dest, "same")
			other := filepath.Join(h, tc.other)
			switch tc.data {
			case "link":
				if e := os.Symlink(dest, other); e != nil {
					t.Fatal(e)
				}
			case "dirlink":
				if e := os.Symlink(filepath.Dir(dest), filepath.Dir(other)); e != nil {
					t.Fatal(e)
				}
			case "worktree":
				write(t, filepath.Join(h, ".git"), "gitdir: elsewhere")
				write(t, other, "same")
			default:
				write(t, other, tc.data)
			}
			root, _, _ := strings.Cut(tc.file, "/")
			kind := Build
			if root == "node_modules" || root == ".venv" {
				kind = Dependency
			}
			if root == "test-results" {
				kind = TestOutput
			}
			got := protectionFor(t, filepath.Join(h, root), kind)
			if (got == "") != tc.allow {
				t.Fatalf("allow=%v reason=%q", tc.allow, got)
			}
			if tc.allow {
				write(t, filepath.Join(h, root, "other/separate.m4v"), "unique")
				if protectionFor(t, filepath.Join(h, root), kind) == "" {
					t.Error("one duplicate excused a second file")
				}
			}
		})
	}
}
func TestPackageOwnershipEdges(t *testing.T) {
	for _, tc := range []struct {
		rel   string
		allow bool
	}{
		{"@sveltejs/kit/node_modules/.bin/build", true}, {"$app/types/env.d.ts", true}, {"$app/personal.txt", false},
		{"@sveltejs/kit/src/sessions/index.ts", true}, {"@sveltejs/kit/Libraries/LogBox/icon.png", true},
		{"@sveltejs/kit/other/image.png", true},
	} {
		t.Run(tc.rel, func(t *testing.T) {
			root := filepath.Join(sandbox(t), "node_modules")
			write(t, filepath.Join(root, "@sveltejs/kit/package.json"), `{"name":"@sveltejs/kit","version":"1","files":["/Libraries","src","bin"]}`)
			write(t, filepath.Join(root, "@sveltejs/kit/bin/app.js"), "export {}")
			f := filepath.Join(root, tc.rel)
			write(t, f, "#!/bin/sh\nbasedir=$(dirname \"$0\")\nexec node \"$basedir/../../bin/app.js\" \"$@\"\n")
			old := time.Now().Add(-time.Hour)
			if err := os.Chtimes(f, old, old); err != nil {
				t.Fatal(err)
			}
			if got := protectionFor(t, root, Dependency); (got == "") != tc.allow {
				t.Errorf("%q", got)
			}
		})
	}
}
func TestNestedRecordedEnv(t *testing.T) {
	h := sandbox(t)
	root := filepath.Join(h, ".tox")
	write(t, filepath.Join(root, "py/pyvenv.cfg"), "virtualenv = 20")
	site := filepath.Join(root, "py/lib/site-packages")
	write(t, filepath.Join(site, "demo/.env"), "secret")
	write(t, filepath.Join(site, "demo.dist-info/RECORD"), "demo/.env,,6\ndemo.dist-info/RECORD,,\n")
	if protectionFor(t, root, TestOutput) == "" {
		t.Fatal("lost .env in nested environment")
	}
}
func TestManifestOwnsBuild(t *testing.T) {
	h := sandbox(t)
	write(t, filepath.Join(h, "Demo.csproj"), "")
	root := filepath.Join(h, "bin")
	db := filepath.Join(root, "Debug/net9.0/store.db")
	write(t, db, "initial")
	write(t, filepath.Join(h, "obj/Demo.FileListAbsolute.txt"), db+"\n")
	if reason := protectionFor(t, root, Build); reason != "" {
		t.Fatal(reason)
	}
	staged := filepath.Join(h, ".bin.ajk-deleting-AAAAAAAAAAAAAAAAAAAAAAAAAA")
	if err := os.Rename(root, staged); err != nil {
		t.Fatal(err)
	}
	if reason := protectionFor(t, staged, Build); reason != "" {
		t.Fatal(reason)
	}
	write(t, filepath.Join(staged, "Debug/net9.0/mine.db"), "personal")
	if reason := protectionFor(t, staged, Build); reason == "" {
		t.Fatal("unlisted database accepted")
	}
}
func TestPackageClocks(t *testing.T) {
	var f, m syscall.Stat_t
	m.Birthtimespec.Sec = 100
	m.Mtimespec.Sec = 200
	f = m
	if !nearPackageTimes(&f, &m) {
		t.Fatal("simultaneous files")
	}
	for _, field := range []*syscall.Timespec{&f.Birthtimespec, &f.Mtimespec} {
		f = m
		field.Sec += 3
		if nearPackageTimes(&f, &m) {
			t.Fatal("did not check both clocks")
		}
		field.Sec = 0
		if nearPackageTimes(&f, &m) {
			t.Fatal("missing timestamp")
		}
	}
}

// Use a real age difference. Package aliases and the files field alone
// cannot establish when a source file was added.
func installedPackage(t *testing.T, dir, manifest string) {
	t.Helper()
	path := filepath.Join(dir, "package.json")
	write(t, path, manifest)
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
}

func TestUnclaimedScripts(t *testing.T) {
	for _, rel := range []string{"pkg/save.py", "pkg/private.sh", "pkg/photo.jpg", "pkg/images/tour.webp", "pkg/doc.pdf", "pkg/scripts/notes.rb", "pkg/unpublished.ts", "bad/store.bin", "bad/nested/data.txt", "empty/readme.txt"} {
		t.Run(rel, func(t *testing.T) {
			root := filepath.Join(sandbox(t), "node_modules")
			installedPackage(t, filepath.Join(root, "pkg"), `{"name":"pkg","version":"1","files":["lib/","index.js"]}`)
			if strings.HasPrefix(rel, "bad/") {
				installedPackage(t, filepath.Join(root, "bad"), `{"name":"unrelated","version":"1"}`)
			}
			if strings.HasPrefix(rel, "empty/") {
				write(t, filepath.Join(root, "empty/package.json"), `{"name":" ","version":" "}`)
			}
			write(t, filepath.Join(root, rel), "user")
			if protectionFor(t, root, Dependency) == "" {
				t.Error("unclaimed file")
			}
		})
	}
}
func TestUnownedAssets(t *testing.T) {
	for _, rel := range []string{"photos/after-conference.jpg", "vacation-20261231.png", "assets/product-abc.jpg", "notes-exported.pdf", "personal/1234-abcdef78.mp4"} {
		root := filepath.Join(sandbox(t), "dist")
		write(t, filepath.Join(root, rel), "unique")
		if protectionFor(t, root, Build) == "" {
			t.Error(rel)
		}
	}
}
func TestInstalledBrowser(t *testing.T) {
	for _, prefix := range []string{"node_modules/playwright-core", ".venv/lib/python3.14/site-packages/playwright/driver/package"} {
		for _, file := range []string{"pw_run.sh", "Playwright.app/Contents/MacOS/Playwright", "Playwright.app/Contents/Resources/icon.png", "private.db", "notes.sh", "auth.json"} {
			t.Run(prefix+"/"+file, func(t *testing.T) {
				h := sandbox(t)
				root := filepath.Join(h, strings.Split(prefix, "/")[0])
				kind := Dependency
				pkg := filepath.Join(h, prefix)
				write(t, filepath.Join(pkg, "package.json"), `{"name":"playwright-core","version":"1","files":["lib"]}`)
				if strings.HasPrefix(prefix, ".venv") {
					write(t, filepath.Join(h, ".venv/lib/python3.14/site-packages/playwright-1.dist-info/RECORD"), "playwright/driver/package/package.json,,\nplaywright-1.dist-info/RECORD,,\n")
				}
				browser := filepath.Join(pkg, ".local-browsers/webkit-2001")
				p := filepath.Join(browser, file)
				write(t, p, "fixture")
				if err := os.Chmod(p, 0755); err != nil {
					t.Fatal(err)
				}
				write(t, filepath.Join(browser, "INSTALLATION_COMPLETE"), "")
				allowed := file == "pw_run.sh" || strings.Contains(file, ".app/")
				if got := protectionFor(t, root, kind); (got == "") != allowed {
					t.Errorf("allow=%t got %q", allowed, got)
				}
				if file == "pw_run.sh" {
					if err := os.Remove(filepath.Join(browser, "INSTALLATION_COMPLETE")); err != nil {
						t.Fatal(err)
					}
					if protectionFor(t, root, kind) == "" {
						t.Error("unverified installation")
					}
				}
			})
		}
	}
}

func TestOpenCodeBundledFiles(t *testing.T) {
	h := sandbox(t)
	for _, name := range []string{"node_modules", ".node_modules.ajk-deleting-AAAAAAAAAAAAAAAAAAAAAAAAAA"} {
		root := filepath.Join(h, ".cache/opencode", name)
		write(t, filepath.Join(root, "pkg/package.json"), `{"name":"pkg","version":"1"}`)
		check := func(want bool) {
			r := Result{Items: []Item{{Kind: AgentCache, Path: root, Agent: "opencode", Project: Project{Root: h}}}}
			measure(&r, func(int) {})
			if reason := r.Items[0].Protected; (reason != "") != want {
				t.Errorf("%s blocked=%t: %s", name, want, reason)
			}
		}
		check(false)
		write(t, filepath.Join(root, "personal/demo.webm"), "keep")
		write(t, filepath.Join(h, "unrelated/demo.webm"), "keep")
		check(true)
	}
}
