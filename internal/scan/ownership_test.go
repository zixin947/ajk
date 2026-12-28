package scan

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestBinEvidence(t *testing.T) {
	root, e := filepath.EvalSymlinks(sandbox(t))
	if e != nil {
		t.Fatal(e)
	}
	dir := filepath.Join(root, "bin")
	i := Item{Kind: Build, Path: dir}
	write(t, filepath.Join(root, "App.csproj"), "")
	test := func(want string) {
		t.Helper()
		_, s := i.Ownership(t.Context())
		if (want == "" && s != "") || !strings.Contains(s, want) {
			t.Fatalf("want %q got %q", want, s)
		}
	}
	deps := filepath.Join(dir, "App.deps.json")
	write(t, deps, `{"targets":{"net":{"app":{"runtime":{"lib/net/Lib.dll":{}}}}}}`)
	test(missingList)
	write(t, filepath.Join(root, "obj/App.csproj.FileListAbsolute.txt"), "\ufeff"+deps+"\r\n")
	for _, n := range []string{"Lib.dll", "Lib.pdb", "Lib.xml", "publish/App"} {
		write(t, filepath.Join(dir, n), "")
	}
	test("publish")
	write(t, filepath.Join(root, "obj/PublishOutputs.abc.txt"), filepath.Join(dir, "publish/App"))
	test("")
	write(t, filepath.Join(dir, "publish/.DS_Store"), "")
	if runtime.GOOS == "darwin" {
		write(t, filepath.Join(dir, "publish/.localized"), "")
	}
	test("")
	if e := os.Symlink(deps, filepath.Join(dir, "alias")); e == nil {
		test("alias")
	}
}
func TestPackagingResources(t *testing.T) {
	h, err := filepath.EvalSymlinks(sandbox(t))
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(h, "package.json"), "{}")
	i := Item{Kind: Build, Path: filepath.Join(h, "build")}
	write(t, filepath.Join(i.Path, "sub/file.icns"), "")
	if notice, block := i.Ownership(t.Context()); notice == "" || block != "" {
		t.Fatal(notice, block)
	}
	for _, name := range []string{"ICON.ICNS", "Entitlements.Mac.PLIST", "setup.NSH"} {
		p := filepath.Join(i.Path, name)
		write(t, p, "")
		if _, s := i.Ownership(t.Context()); s != "含打包资源" {
			t.Fatal(s)
		}
		if e := os.Remove(p); e != nil {
			t.Fatal(e)
		}
	}
	write(t, filepath.Join(h, "build.gradle"), "")
	if n, s := i.Ownership(t.Context()); s+n != "" {
		t.Fatal(n, s)
	}
}
