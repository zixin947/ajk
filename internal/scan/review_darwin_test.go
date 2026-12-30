package scan

import (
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
		{"bad/credentials.js", false}, {"bad/test/example.pem", true}, {"demo/credentials", true}, {"demo/credentials.csv", true}, {"demo/credentials.yaml", true}, {"demo/credentials.json", true}, {"demo/credentials.ini", true},
		{"demo/examples/.env", true}, {"demo/.env.example", false}, {"demo/.env.sample", false},
		{"bad/.env.example", true}, {"demo/not-example/.env.sample", true},
		{".vite/basic-ssl/_cert.pem", false}, {".vite/basic-ssl/custom.pem", true}, {"other/.vite/basic-ssl/_cert.pem", true}, {".cache/webpack-dev-server/server.pem", false}, {".cache/webpack-dev-server/personal.pem", true},
		{".cache/mine.pem", true}, {".cache/customer.log", false}, {".cache/nx/d/daemon.log", false}, {".cache/nx/daemon.log", false},
		{"deploy.js", true}, {"notes.txt", false}, {"package.json", false}, {".hidden", false}, {".package-lock.json", false}, {".modules.yaml", false}, {".yarn-integrity", false}, {".yarn-state.yml", false},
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
		{"size", "demo/size.py,,2\ndemo.dist-info/RECORD,,\n", false},
		{"self", "demo/self.py,,1\n", false},
		{".env", "demo/.env,,1\ndemo.dist-info/RECORD,,\n", true},
		{"_virtualenv.py", "demo.dist-info/RECORD,,\n", false},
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
	for _, stmt := range []string{"API_KEY=sample\nexport API_KEY", "TOKEN=x", "foo_SECRET=x", "db_password=x", "export API_KEY=sample", " export ACCESS_TOKEN='sample'", "export mySecret=sample", "export DB_PASSWORD=sample", "export KEY=sample", "export -x API_TOKEN=sample", "export PATH=x CLIENT_SECRET=x"} {
		t.Run(strings.Split(stmt, "=")[0], func(t *testing.T) {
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
				write(t, filepath.Join(dir, "lib/python3.12/site-packages/demo.dist-info/RECORD"), "demo/cert.pem,"+recordDigest("x")+",1\ndemo.dist-info/RECORD,,\n")
			}
			write(t, filepath.Join(dir, tc.child), "x")
			if r := protectionFor(t, dir, Build); (r != "") != tc.want {
				t.Fatalf("expected protection %v, got %q", tc.want, r)
			}
		})
	}
	dir := filepath.Join(sandbox(t), "..venv.ajk-deleting-AAAAAAAAAAAAAAAAAAAAAAAAAA")
	write(t, filepath.Join(dir, "lib/demo.sqlite"), "keep")
	if r := protectionFor(t, dir, Build); !strings.Contains(r, "上次") || !strings.Contains(r, "手动") {
		t.Errorf("unhelpful message: %s", r)
	}
}
