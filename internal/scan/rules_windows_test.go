package scan

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// tree writes files, all of them idle. "@" in a body is the folder itself.
func tree(t *testing.T, files map[string]string) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(sandbox(t))
	if err != nil {
		t.Fatal(err)
	}
	for name, body := range files {
		write(t, filepath.Join(root, filepath.FromSlash(name)), strings.ReplaceAll(body, "@", root))
	}
	idle(t, root)
	return root
}

func idle(t *testing.T, root string) {
	t.Helper()
	old := time.Now().Add(-720 * time.Hour)
	if err := filepath.WalkDir(root, func(path string, _ os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		return os.Chtimes(path, old, old)
	}); err != nil {
		t.Fatal(err)
	}
}

const (
	list    = "obj/Debug/net9.0/app.csproj.FileListAbsolute.txt"
	listed  = "@\\bin\\Debug\\net9.0\\app.dll\r\n@\\bin\\Debug\\net9.0\\app.deps.json\r\n@\\obj\\Debug\\net9.0\\app.dll\r\n"
	depends = `{"targets":{"net9.0":{"app/1.0":{"runtime":{"app.dll":{}}},"Lib/2.0":{"runtime":{"lib/net9.0/Lib.dll":{}},"resources":{"lib/net9.0/de/Lib.resources.dll":{}},"runtimeTargets":{"runtimes/win-x64/native/e.dll":{}}}}}}`
)

func with(files map[string]string, more ...string) map[string]string {
	out := map[string]string{}
	for name, body := range files {
		out[name] = body
	}
	for i := 0; i < len(more); i += 2 {
		out[more[i]] = more[i+1]
	}
	return out
}

func TestWindowsRules(t *testing.T) {
	sdk := map[string]string{"app.csproj": "", list: listed, "bin/Debug/net9.0/app.dll": "", "bin/Debug/net9.0/app.deps.json": depends}
	custom := map[string]string{
		"src/app.csproj": "", list: "@\\build\\Debug\\app.dll\r\n", "build/Debug/app.dll": "", "build/Debug/app.pdb": "",
		"obj/Debug/net9.0/app.GeneratedMSBuildEditorConfig.editorconfig": "is_global = true\r\nbuild_property.ProjectDir = @\\src\\\r\n",
	}
	cache := "# This is the CMakeCache file.\nCMAKE_HOME_DIRECTORY:INTERNAL=@"
	for name, c := range map[string]struct {
		files map[string]string
		// The folder's path, then "selected", "manual", or why it is protected.
		want map[string]string
	}{
		"bytecode in a package":   {map[string]string{"pyproject.toml": "", "src/pkg/a.py": "", "src/pkg/__pycache__/a.cpython-312.pyc": ""}, map[string]string{"src/pkg/__pycache__": "selected"}},
		"bytecode of a script":    {map[string]string{"a.py": "", "test_b.py": "", "__pycache__/a.cpython-312.pyc": "", "__pycache__/test_b.cpython-312-pytest-8.1.1.pyc": ""}, map[string]string{"__pycache__": "selected"}},
		"bytecode without source": {map[string]string{"a.py": "", "__pycache__/a.cpython-312.pyc": "", "__pycache__/gone.cpython-312.pyc": ""}, map[string]string{"__pycache__": "manual"}},
		"more than bytecode":      {map[string]string{"a.py": "", "__pycache__/a.cpython-312.pyc": "", "__pycache__/notes.txt": ""}, nil},
		"venv":                    {map[string]string{"requirements.txt": "", "venv/pyvenv.cfg": ""}, map[string]string{"venv": "selected"}},
		"env":                     {map[string]string{"requirements.txt": "", "env/pyvenv.cfg": ""}, map[string]string{"env": "selected"}},
		"venv nobody can restore": {map[string]string{"venv/pyvenv.cfg": ""}, map[string]string{"venv": "manual"}},
		"env of settings":         {map[string]string{"requirements.txt": "", "env/prod.json": ""}, nil},
		"gradle in Kotlin":        {map[string]string{"build.gradle.kts": "", "build/libs/a.jar": "", ".gradle/8.0/x": ""}, map[string]string{"build": "selected", ".gradle": "selected"}},
		"gradle settings":         {map[string]string{"settings.gradle.kts": "", ".gradle/8.0/x": "", "build/x": ""}, map[string]string{".gradle": "selected"}},
		"cmake":                   {map[string]string{"CMakeLists.txt": "", "build/CMakeCache.txt": cache, "build/a.obj": ""}, map[string]string{"build": "manual"}},
		"cmake presets":           {map[string]string{"CMakeLists.txt": "", "out/build/x64-Debug/CMakeCache.txt": cache, "out/build/x64-Release/CMakeCache.txt": cache}, map[string]string{"out/build": "manual"}},
		"cmake in CLion":          {map[string]string{"CMakeLists.txt": "", "cmake-build-debug/CMakeCache.txt": cache}, map[string]string{"cmake-build-debug": "manual"}},
		"cmake beside others":     {map[string]string{"CMakeLists.txt": "", "build/debug/CMakeCache.txt": cache, "build/release.md": ""}, nil},
		"cmake without source":    {map[string]string{"build/CMakeCache.txt": cache}, nil},
		"cmake in its source":     {map[string]string{"build/CMakeLists.txt": "", "build/CMakeCache.txt": cache + "\\build"}, nil},
		"dotnet":                  {sdk, map[string]string{"bin": "manual", "obj": "manual"}},
		"dotnet references":       {with(sdk, "bin/Debug/net9.0/Lib.dll", "", "bin/Debug/net9.0/Lib.pdb", "", "bin/Debug/net9.0/de/Lib.resources.dll", "", "bin/Debug/net9.0/runtimes/win-x64/native/e.dll", ""), map[string]string{"bin": "manual", "obj": "manual"}},
		"dotnet with own file":    {with(sdk, "bin/Debug/net9.0/result.json", ""), map[string]string{"bin": "result.json", "obj": "manual"}},
		"dotnet without a list":   {map[string]string{"app.csproj": "", "bin/Debug/net9.0/app.deps.json": depends, "obj/project.assets.json": "{}"}, map[string]string{"bin": "清单", "obj": "manual"}},
		"dotnet framework":        {map[string]string{"app.csproj": "", "obj/Debug/app.csproj.FileListAbsolute.txt": "@\\bin\\Debug\\app.exe", "bin/Debug/app.exe": "", "bin/Debug/app.pdb": ""}, map[string]string{"bin": "manual", "obj": "manual"}},
		"dotnet elsewhere":        {custom, map[string]string{"build": "manual", "obj": "manual"}},
		"dotnet source is gone":   {map[string]string{list: "@\\build\\Debug\\app.dll", "build/Debug/app.dll": ""}, nil},
		"dotnet names only":       {map[string]string{"app.csproj": "", "bin/tool.exe": "", "obj/model.obj": ""}, nil},
		"dotnet moved":            {map[string]string{"app.csproj": "", "obj/Debug/app.csproj.FileListAbsolute.txt": "Q:\\old\\bin\\Debug\\app.exe", "bin/Debug/app.exe": ""}, map[string]string{"obj": "manual"}},
	} {
		t.Run(name, func(t *testing.T) {
			root := tree(t, c.files)
			got := map[string]string{}
			for _, i := range scanRoot(root).Items {
				if i.Kind == Build && (i.Restore == noBasis) != (i.Notice != "") {
					t.Errorf("%s: no reason to show: %q %q", i.Path, i.Restore, i.Notice)
				}
				rel, _ := filepath.Rel(root, i.Path)
				state := "manual"
				if i.Protected != "" {
					state = i.Protected
				} else if i.DefaultSelected {
					state = "selected"
				}
				if i.Protected == "" && !i.OutputValid() {
					t.Error(rel, "is not valid right after the scan")
				}
				got[filepath.ToSlash(rel)] = state
			}
			if len(got) != len(c.want) {
				t.Fatalf("got %q, want %q", got, c.want)
			}
			for path, want := range c.want {
				if state, ok := got[path]; !ok || !strings.Contains(state, want) {
					t.Errorf("%s: got %q, want %q", path, state, want)
				}
			}
		})
	}
}

// In a repository git has to ignore the folder, as for the shared rules.
func TestWindowsRulesInRepository(t *testing.T) {
	files := map[string]string{
		"net/app.csproj": "", "net/obj/Debug/app.csproj.FileListAbsolute.txt": "@\\net\\bin\\Debug\\app.exe", "net/bin/Debug/app.exe": "", "net/bin/Debug/app.pdb": "",
		"cpp/CMakeLists.txt": "", "cpp/build/CMakeCache.txt": "CMAKE_HOME_DIRECTORY:INTERNAL=@/cpp\n",
	}
	root := tree(t, files)
	runGit(t, root, "init", "-q")
	if got := scanRoot(root).Items; len(got) != 0 {
		t.Fatal("not ignored", got)
	}
	write(t, filepath.Join(root, ".gitignore"), "bin/\nobj/\nbuild/\n")
	manual := map[string]bool{}
	for _, i := range scanRoot(root).Items {
		if i.Protected != "" {
			t.Error(i.Path, i.Protected)
		}
		manual[filepath.Base(i.Path)] = i.Restore == noBasis
		if (i.Restore == noBasis) != (i.Notice != "") {
			t.Errorf("%s: no reason to show: %q %q", i.Path, i.Restore, i.Notice)
		}
	}
	if len(manual) != 3 || manual["bin"] || manual["obj"] || !manual["build"] {
		t.Fatal(manual)
	}
	// Ignored by git does not mean that a build made it.
	write(t, filepath.Join(root, "net/bin/Debug/app.log"), "")
	for _, i := range scanRoot(root).Items {
		if own := filepath.Base(i.Path) == "bin"; own != strings.Contains(i.Protected, `"Debug\app.log"`) {
			t.Errorf("%s: %q", i.Path, i.Protected)
		}
	}
}
