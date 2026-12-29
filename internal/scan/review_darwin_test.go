package scan

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func protectionFor(t *testing.T, path string, kind Kind) string {
	t.Helper()
	r := Result{Items: []Item{{Path: path, Kind: kind, Rebuildable: true}}}
	measure(&r, func(int) {})
	if r.Items[0].Protected != "" && r.Items[0].DefaultSelected {
		t.Fatal("protected item preselected")
	}
	return r.Items[0].Protected
}

func TestReviewedNodeFiles(t *testing.T) {
	for _, tc := range []struct {
		path string
		want bool
	}{
		{"demo/credentials.js", false}, {"demo/src/credentials.ts", false}, {"demo/dist/credentials.d.ts", false},
		{"demo/dist/credentials.mjs.map", false}, {"demo/credentials.cjs", false}, {"demo/credentials.d.mts", false},
		{"bad/credentials.js", true}, {"bad/test/example.pem", true}, {"demo/credentials", true}, {"demo/credentials.csv", true}, {"demo/credentials.yaml", true}, {"demo/credentials.json", true}, {"demo/credentials.ini", true},
		{"demo/examples/.env", true}, {"demo/.env.example", false}, {"demo/.env.sample", false},
		{"bad/.env.example", true}, {"demo/not-example/.env.sample", true},
		{".cache/webpack-dev-server/server.pem", false}, {".cache/webpack-dev-server/personal.pem", true},
		{".cache/mine.pem", true}, {".cache/customer.log", false}, {".cache/nx/d/daemon.log", false}, {".cache/nx/daemon.log", false},
		{"deploy.js", true}, {"notes.txt", true}, {"package.json", true}, {".hidden", true}, {".package-lock.json", false}, {".modules.yaml", false}, {".yarn-integrity", false}, {".yarn-state.yml", false},
	} {
		t.Run(tc.path, func(t *testing.T) {
			root := filepath.Join(sandbox(t), "node_modules")
			for _, name := range []string{"demo", "bad"} {
				if name == "bad" && !strings.HasPrefix(tc.path, "bad/") {
					continue
				}
				manifest := `{"name":"demo","version":"1.0"}`
				if name == "bad" {
					manifest = `{"name":"demo"}`
				}
				write(t, filepath.Join(root, name, "package.json"), manifest)
			}
			write(t, filepath.Join(root, tc.path), "sample")
			if r := protectionFor(t, root, Dependency); (r != "") != tc.want {
				t.Errorf("expected protection %v, got %q", tc.want, r)
			}
		})
	}
}

func TestReviewedEnvironment(t *testing.T) {
	for _, tc := range []struct {
		name, record string
		want         bool
	}{
		{"credentials.py", "demo/credentials.py,,1\ndemo.dist-info/RECORD,,\n", false},
		{"size", "demo/size.py,,2\ndemo.dist-info/RECORD,,\n", true},
		{"self", "demo/self.py,,1\n", true},
		{".env", "demo/.env,,1\ndemo.dist-info/RECORD,,\n", true},
		{"_virtualenv.py", "demo.dist-info/RECORD,,\n", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := filepath.Join(sandbox(t), ".venv")
			site := filepath.Join(root, "lib/python3.12/site-packages")
			rel := filepath.Join("demo", tc.name)
			if tc.name == "size" || tc.name == "self" {
				rel += ".py"
			}
			if tc.name == "_virtualenv.py" {
				rel = tc.name
			}
			write(t, filepath.Join(site, rel), "x")
			write(t, filepath.Join(site, "demo.dist-info/RECORD"), tc.record)
			if r := protectionFor(t, root, Dependency); (r != "") != tc.want {
				t.Errorf("expected protection %v, got %q", tc.want, r)
			}
		})
	}
	for _, stmt := range []string{"export API_KEY=sample", " export ACCESS_TOKEN='sample'", "export mySecret=sample", "export DB_PASSWORD=sample", "export KEY=sample", "export -x API_TOKEN=sample", "export PATH=x CLIENT_SECRET=x"} {
		t.Run(strings.Fields(stmt)[1], func(t *testing.T) {
			root := filepath.Join(sandbox(t), ".venv")
			write(t, filepath.Join(root, "bin/activate"), "export VIRTUAL_ENV\n"+stmt+"\n")
			if r := protectionFor(t, root, Dependency); r == "" || strings.Contains(r, "sample") {
				t.Error("missing or unsafe activation warning")
			}
		})
	}
}
func TestRecoveredProtection(t *testing.T) {
	for _, tc := range []struct {
		name, child string
		want        bool
	}{
		{"test-results", "sub/.auth/user.json", true}, {"test-results", "sub/video.webm", true}, {"coverage", "sub/merge.py", true},
		{"node_modules", "pkg/.env.example", false}, {".venv", "lib/python3.12/site-packages/demo/cert.pem", false},
		{"test-results", "repro.py", false}, {"coverage", "sub/.env", true},
	} {
		t.Run(tc.name+"/"+tc.child, func(t *testing.T) {
			dir := filepath.Join(sandbox(t), "."+tc.name+".ajk-deleting-AAAAAAAAAAAAAAAAAAAAAAAAAA")
			switch tc.name {
			case "node_modules":
				write(t, filepath.Join(dir, "pkg/package.json"), `{"name":"pkg","version":"1"}`)
			case ".venv":
				write(t, filepath.Join(dir, "lib/python3.12/site-packages/demo.dist-info/RECORD"), "demo/cert.pem,,1\ndemo.dist-info/RECORD,,\n")
			}
			write(t, filepath.Join(dir, tc.child), "x")
			if r := protectionFor(t, dir, Build); (r != "") != tc.want {
				t.Fatalf("expected protection %v, got %q", tc.want, r)
			}
		})
	}
	dir := filepath.Join(sandbox(t), "..venv.ajk-deleting-AAAAAAAAAAAAAAAAAAAAAAAAAA")
	write(t, filepath.Join(dir, "lib/demo.py"), "keep")
	if r := protectionFor(t, dir, Build); !strings.Contains(r, "上次") || !strings.Contains(r, "手动") {
		t.Errorf("unhelpful message: %s", r)
	}
}

func TestEditableDirectoryIdentity(t *testing.T) {
	for _, alias := range []string{"unicode", "volume", "case", "symlink"} {
		t.Run(alias, func(t *testing.T) {
			h := sandbox(t)
			root := filepath.Join(h, "cafe\u0301", ".tox")
			src := filepath.Join(root, "py/src/app")
			mkdir(t, src)
			write(t, filepath.Join(root, "py/pyvenv.cfg"), "uv = 0.7")
			target := src
			switch alias {
			case "unicode":
				target = strings.Replace(src, "cafe\u0301", "café", 1)
			case "case":
				target = strings.Replace(src, ".tox", ".ToX", 1)
			case "volume":
				target = "/System/Volumes/Data" + src
			case "symlink":
				target = filepath.Join(h, "alias")
				if e := os.Symlink(src, target); e != nil {
					t.Fatal(e)
				}
			}
			a, e := os.Stat(src)
			if e != nil {
				t.Fatal(e)
			}
			b, e := os.Stat(target)
			if e != nil || !os.SameFile(a, b) {
				t.Skip("filesystem has no matching alias")
			}
			dist := filepath.Join(root, "py/lib/python3.12/site-packages/demo.dist-info")
			write(t, filepath.Join(dist, "direct_url.json"), fmt.Sprintf(`{"dir_info":{"editable":true},"url":%q}`, (&url.URL{Scheme: "file", Path: target}).String()))
			write(t, filepath.Join(dist, "RECORD"), "demo.dist-info/RECORD,,\n")
			if r := protectionFor(t, root, TestOutput); r == "" {
				t.Fatal("editable source inside target")
			}
		})
	}
}

func TestToolGeneratedLogs(t *testing.T) {
	for rel, blocked := range map[string]bool{
		".tox/py37/log/py37-0.log":                            false,
		".tox/py37/log/other-0.log":                           true,
		".tox/unit/log/unit-12.log":                           false,
		"allure-report/data/attachments/abc123456789abcd.log": false,
		"allure-report/data/attachments/abc123456789abc.log":  false,
		"allure-report/data/attachments/feed.log":             true,
	} {
		t.Run(rel, func(t *testing.T) {
			h := sandbox(t)
			write(t, filepath.Join(h, rel), "sample")
			got := protectionFor(t, filepath.Join(h, strings.Split(rel, "/")[0]), TestOutput)
			if (got != "") != blocked {
				t.Errorf("expected blocked %v, got %q", blocked, got)
			}
		})
	}
}
