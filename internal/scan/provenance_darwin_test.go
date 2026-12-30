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
		{"node_modules", Dependency, "deploy.sh notes.md explore.ipynb .cache/snap.heic .pnpm/meeting.m4a .vite/tmp/custom.pdf pkg/images/clip.webm pkg/key.kdbx pkg/contract.pages pkg/src/me.sqlite-shm"},
		{".venv", Dependency, "lib/memo.docx lib/voice.wav lib/session.m4v lib/python3.14/site-packages/team.webp code.py lib64/users.ppk share/notes.pdf"},
		{"target", Build, "debug/deps/private.sqlite3 debug/build/foo/out/DSC01234.jpg debug/.fingerprint/saved.mov debug/incremental/code.pdf debug/talk.opus release/me.xlsx debug/auth.json debug/archive/data.duckdb debug/db.db3-wal debug/local.sqlite3-journal debug/profiles/Cookies"},
		{"dist", Build, "photos/after-conference.heic vacation-20261231.arw notes-exported.pdf personal/1234-abcdef78.mp4"},
		{".next", Build, "server/test.sqlite static/media/IMG_4321.webp standalone/.env static/data/session.json"},
		{"test-results", TestOutput, "film/clip.webm output/plan.ods nested/pic.tiff tail/meeting.aac"},
		{"playwright-report", TestOutput, "data/mine.mp4 data/" + strings.Repeat("a", 39) + ".webm data/extra/" + strings.Repeat("a", 40) + ".webm"},
		{"coverage", TestOutput, "extras/report.xlsx assets/voice.mp3"},
		{".target.ajk-deleting-AAAAAAAAAAAAAAAAAAAAAAAAAA", Build, "nested/run.xlsx nested/hold.sqlite3"},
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
func TestRetainedCopies(t *testing.T) {
	for _, tc := range []struct {
		file, other, data string
		allow             bool
	}{
		{".next/standalone/.env", ".env", "same", true},
		{".next/standalone/store/db.sqlite", "data/seed.sqlite", "same", true},
		{"target/debug/resources/IMG_4321.png", "resources/IMG_4321.png", "same", true},
		{"target/debug/resources/data.sqlite", "resources/seed.bin", "same", true},
		{"target/audio.opus", "media/sound.opus", "same", true},
		{"target/audio.opus", "vendor/sound.opus", "same", false},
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
// cannot establish when a personal file was added.
func installedPackage(t *testing.T, dir, manifest string) {
	t.Helper()
	path := filepath.Join(dir, "package.json")
	write(t, path, manifest)
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
}

func TestInstalledBrowser(t *testing.T) {
	for _, prefix := range []string{"node_modules/playwright-core", ".venv/lib/python3.14/site-packages/playwright/driver/package"} {
		for _, file := range []string{"Playwright.app/Contents/Resources/icon.png", "private.db", "auth.json"} {
			t.Run(prefix+"/"+file, func(t *testing.T) {
				h := sandbox(t)
				root := filepath.Join(h, strings.Split(prefix, "/")[0])
				kind := Dependency
				pkg := filepath.Join(h, prefix)
				installedPackage(t, pkg, `{"name":"playwright-core","version":"1","files":["lib"]}`)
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
				allowed := strings.Contains(file, ".app/")
				if got := protectionFor(t, root, kind); (got == "") != allowed {
					t.Errorf("allow=%t got %q", allowed, got)
				}
				if allowed {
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

func TestTauriRepositoryCopy(t *testing.T) {
	for _, tc := range []struct {
		other, data string
		allow       bool
	}{
		{"vendor/player/assets/theme.mp3", "same", true},
		{"vendor/player/assets/theme.mp3", "diff", false},
		{"public/theme.mp3", "same", true},
		{"node_modules/player/assets/theme.mp3", "same", false},
		{"other/dist/theme.mp3", "same", false},
		{"nested/vendor/player/assets/theme.mp3", "same", false},
		{"../vendor/player/assets/theme.mp3", "same", false},
	} {
		t.Run(tc.other, func(t *testing.T) {
			repo := filepath.Join(sandbox(t), "repo")
			project := filepath.Join(repo, "src-tauri")
			target := filepath.Join(project, "target")
			write(t, filepath.Join(project, "Cargo.toml"), "[package]")
			write(t, filepath.Join(target, "release/assets/theme.mp3"), "same")
			write(t, filepath.Join(repo, tc.other), tc.data)
			mkdir(t, filepath.Join(repo, "nested/.git"))
			if protectionFor(t, target, Build) == "" {
				t.Fatal("used a copy outside a non-Git project")
			}
			mkdir(t, filepath.Join(repo, ".git"))
			if got := protectionFor(t, target, Build); (got == "") != tc.allow {
				t.Fatalf("allow=%t reason=%q", tc.allow, got)
			}
			mkdir(t, filepath.Join(project, ".git"))
			if protectionFor(t, target, Build) == "" {
				t.Fatal("crossed the nearest repository boundary")
			}
		})
	}
}

func TestBuildAppResources(t *testing.T) {
	for _, tc := range []struct {
		base  string
		kind  Kind
		allow bool
	}{
		{"dist/mac-arm64/编辑器.app/Contents", Build, true},
		{"target/release/bundle/macos/App.app/Contents", Build, true},
		{"dist/app/Contents", Build, false},
		{"dist/.app/Contents", Build, false},
		{"dist/App.app/Other", Build, false},
		{"node_modules/pkg/App.app/Contents", Dependency, false},
		{".venv/lib/App.app/Contents", Dependency, false},
		{"coverage/App.app/Contents", TestOutput, false},
		{"dist/sub/node_modules/pkg/App.app/Contents", Build, false},
		{"dist/.venv/lib/App.app/Contents", Build, false},
	} {
		t.Run(tc.base, func(t *testing.T) {
			h := sandbox(t)
			root := filepath.Join(h, strings.Split(tc.base, "/")[0])
			contents := filepath.Join(h, tc.base)
			for _, file := range []string{"docx/templates/default.docx", "pptx/templates/default.pptx", "sounds/theme.mp3", "video/demo.mp4"} {
				write(t, filepath.Join(contents, "Resources/python", file), "sample")
			}
			check := func(want bool) {
				t.Helper()
				if got := protectionFor(t, root, tc.kind); (got == "") != want {
					t.Fatalf("want allowed=%t, got %q", want, got)
				}
			}
			check(false)
			marker := filepath.Join(contents, "Info.plist")
			if err := os.Symlink("Resources/python/docx/templates/default.docx", marker); err != nil {
				t.Fatal(err)
			}
			check(false)
			if err := os.Remove(marker); err != nil {
				t.Fatal(err)
			}
			write(t, marker, "<plist/>")
			check(tc.allow)
			if err := os.Remove(marker); err != nil {
				t.Fatal(err)
			}
			mkdir(t, filepath.Join(contents, "MacOS"))
			check(tc.allow)
			write(t, filepath.Join(contents, "Resources/.env"), "secret")
			check(false)
		})
	}
}

func TestAppBundlePersonalData(t *testing.T) {
	for _, name := range []string{"local.db", "local.db-wal", "local.db-shm", "login.json", "token.json", "user.key", "orders.csv", "data.tsv", "data.parquet", "numbers.xlsx", "IMG_1234.jpg", "photo.heic", "IMG_1234 copy.jpg", "_MG_1234.JPG", "IMG_1234 2.JPG", "_DSC1234.JPG", "_DSC1234 12.JPG"} {
		t.Run(name, func(t *testing.T) {
			root := filepath.Join(sandbox(t), "dist")
			app := filepath.Join(root, "Demo.app/Contents")
			write(t, filepath.Join(app, "Info.plist"), "<plist/>")
			write(t, filepath.Join(app, "Resources", name), "keep")
			if protectionFor(t, root, Build) == "" {
				t.Fatal("app marker hid personal data")
			}
		})
	}
}
