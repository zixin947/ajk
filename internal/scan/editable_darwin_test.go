package scan

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEditableSource(t *testing.T) {
	for _, tc := range []struct {
		mode  string
		block bool
	}{
		{"uv", false}, {"poetry", false}, {"pip", false}, {"finder", false}, {"finder-cache", false}, {"finder-unowned", false}, {"finder-foreign-cache", true}, {"finder-mismatch", true}, {"finder-orphan", true}, {"staged-poetry", false}, {"outside-sibling", false},
		{"internal", true}, {"same", true}, {"missing", true}, {"empty", true}, {"remote", true}, {"relative-url", true},
		{"alias-in", true}, {"encoded-in", true}, {"unlisted", true}, {"missing-record", true}, {"added-script", true},
		{"conflict", true}, {"unknown-hook", true}, {"other-dist", true}, {"poetry-absolute-in", true},
		{"egg", false}, {"egg-path", false}, {"egg-hook", true}, {"egg-relative", false}, {"egg-second", false}, {"egg-second-in", true}, {"pip-relative", false}, {"egg-inside", true}, {"egg-broken", true}, {"egg-link-symlink", true}, {"egg-script", true},
		{"staged", true}, {"tox-sibling", true},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			h := sandbox(t)
			root := filepath.Join(h, ".venv")
			dir := root
			kind := Dependency
			if tc.mode == "staged" || tc.mode == "staged-poetry" {
				dir = filepath.Join(h, "..venv.ajk-deleting-AAAAAAAAAAAAAAAAAAAAAAAAAA")
				kind = Build
			}
			if tc.mode == "tox-sibling" {
				dir = filepath.Join(h, ".tox", "py")
				kind = TestOutput
				write(t, filepath.Join(dir, "pyvenv.cfg"), "uv = 0.7")
			}
			site := filepath.Join(dir, "lib/python3.14/site-packages")
			mkdir(t, site)
			src := filepath.Join(h, "source #1")
			inside := filepath.Join(root, "lib", "vendor")
			mkdir(t, src)
			mkdir(t, inside)
			path := src
			switch tc.mode {
			case "same":
				path = root
			case "internal", "staged", "encoded-in":
				path = inside
			case "missing":
				path = filepath.Join(h, "gone")
			case "outside-sibling":
				path = filepath.Join(h, ".venv-src")
				mkdir(t, path)
			case "alias-in":
				path = filepath.Join(h, "alias")
				if err := os.Symlink(inside, path); err != nil {
					t.Fatal(err)
				}
			case "tox-sibling":
				path = filepath.Join(h, ".tox", "src")
				mkdir(t, path)
			}
			location := (&url.URL{Scheme: "file", Path: path}).String()
			switch tc.mode {
			case "encoded-in":
				location = strings.Replace(location, ".venv", "%2evenv", 1)
			case "remote":
				location = "file://example.invalid" + path
			case "relative-url":
				location = "file:src"
			case "empty":
				location = ""
			}
			if strings.HasPrefix(tc.mode, "egg") {
				link := filepath.Join(site, "demo.egg-link")
				switch tc.mode {
				case "egg-path":
					write(t, filepath.Join(site, "easy-install.pth"), path+"\n")
				case "egg-hook":
					write(t, filepath.Join(site, "easy-install.pth"), "import unsafe\n")
				case "egg-relative":
					path, _ = filepath.Rel(site, src)
				case "egg-inside":
					path = inside
				case "egg-broken":
					path = ""
				case "egg-script":
					write(t, filepath.Join(dir, "bin/mine"), "keep")
				}
				second := "."
				if tc.mode == "egg-second" {
					second = ".."
				}
				if tc.mode == "egg-second-in" {
					second, _ = filepath.Rel(src, inside)
				}
				if tc.mode == "egg-link-symlink" {
					if err := os.Symlink(src, link); err != nil {
						t.Fatal(err)
					}
				} else {
					write(t, link, path+"\n"+second+"\n")
				}
			} else {
				dist := "demo-1.dist-info"
				meta, _ := json.Marshal(map[string]any{"url": location, "dir_info": map[string]bool{"editable": true}})
				write(t, filepath.Join(site, dist, "direct_url.json"), string(meta))
				record := dist + "/RECORD,,\n" + dist + "/direct_url.json,,\n"
				name, content := "__editable__.demo-1.pth", path
				switch tc.mode {
				case "pip-relative":
					content, _ = filepath.Rel(site, path)
				case "uv":
					name = "_editable_impl_demo.pth"
				case "poetry", "poetry-absolute-in", "staged-poetry":
					name = "demo.pth"
				case "conflict":
					content = inside
				case "added-script":
					write(t, filepath.Join(dir, "bin/mine.py"), "keep")
				case "unknown-hook":
					content = "import unknown"
				case "finder", "finder-cache", "finder-unowned", "finder-foreign-cache", "finder-mismatch", "finder-orphan":
					content = "import __editable___demo_1_finder; __editable___demo_1_finder.install()"
					write(t, filepath.Join(site, "__editable___demo_1_finder.py"), "finder")
					if tc.mode != "finder-orphan" {
						record += "__editable___demo_1_finder.py,,\n"
					}
					if strings.HasPrefix(tc.mode, "finder-") {
						cache := "__pycache__/__editable___demo_1_finder.cpython-314.pyc"
						if tc.mode == "finder-mismatch" || tc.mode == "finder-foreign-cache" {
							cache = strings.Replace(cache, "demo_1", "demo_2", 1)
						}
						write(t, filepath.Join(site, cache), "cache")
						if tc.mode != "finder-unowned" && tc.mode != "finder-foreign-cache" {
							record += cache + ",,\n"
						}
					}
				}
				write(t, filepath.Join(site, name), content+"\n")
				if tc.mode == "poetry" || tc.mode == "poetry-absolute-in" {
					name = filepath.Join(site, name)
					if tc.mode == "poetry-absolute-in" {
						name = filepath.Join(h, "elsewhere")
					}
				}
				if tc.mode == "staged-poetry" {
					original := strings.Replace(site, dir, root, 1)
					record = strings.ReplaceAll(record, dist+"/", original+"/"+dist+"/")
					name = filepath.Join(original, name)
				}
				if tc.mode == "other-dist" {
					write(t, filepath.Join(site, "other-1.dist-info/RECORD"), "other-1.dist-info/RECORD,,\n"+name+",,\n")
				} else if tc.mode != "unlisted" {
					record += name + ",,\n"
				}
				if tc.mode != "missing-record" {
					write(t, filepath.Join(site, dist, "RECORD"), record)
				}
			}
			if kind == TestOutput {
				dir = filepath.Dir(dir)
			}
			r := Result{Items: []Item{{Path: dir, Kind: kind}}}
			measure(&r, func(int) {})
			if reason := r.Items[0].Protected; (reason != "") != tc.block || strings.Contains(reason, h) {
				t.Fatalf("blocked=%v, reason %q", tc.block, reason)
			}
		})
	}
}
