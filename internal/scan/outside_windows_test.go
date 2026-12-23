package scan

import (
	"encoding/json"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
	"golang.org/x/sys/windows"

	"github.com/zixin947/ajk/internal/appdir"
)

func at(hour int) time.Time { return morning.Add(time.Duration(hour) * time.Hour) }

// born sets when folders were created.
func born(t *testing.T, when time.Time, dirs ...string) {
	t.Helper()
	for _, dir := range dirs {
		name, err := windows.UTF16PtrFromString(dir)
		if err != nil {
			t.Fatal(err)
		}
		h, err := windows.CreateFile(name, windows.FILE_WRITE_ATTRIBUTES, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
		if err != nil {
			t.Fatal(dir, err)
		}
		stamp := windows.NsecToFiletime(when.UnixNano())
		err = windows.SetFileTime(h, &stamp, nil, nil)
		windows.CloseHandle(h)
		if err != nil {
			t.Fatal(dir, err)
		}
	}
}

// call is a line of a Codex record.
func call(t *testing.T, hour int, kind, name, field, text string) string {
	return jsonLine(t, map[string]any{"timestamp": at(hour), "payload": map[string]string{"type": kind, "name": name, field: text}})
}

func TestFoldersNamedInRecords(t *testing.T) {
	quoted := func(v any) string {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	const patch = "*** Begin Patch\n*** Add File: D:\\new\\notes\\run.py\n+x\n+*** Add File: D:\\content\\no.py\n*** Update File: E:/old/a b/中文.md\n*** Move to: F:\\moved\\c.md\n@@\n-y\n*** Delete File: G:\\gone\\d.md\n*** Add File: relative\\e.py\n*** End Patch"
	want := []string{`D:\new\notes`, `E:\old\a b`, `F:\moved`}
	claude := func(tool, field, path string) string {
		return jsonLine(t, map[string]any{"timestamp": at(1), "message": map[string]any{"content": []any{map[string]any{"type": "tool_use", "name": tool, "input": map[string]string{field: path}}}}})
	}
	for _, c := range []struct {
		name, owner, line string
		want              []string
	}{
		{"patch", "codex", call(t, 1, "custom_tool_call", "apply_patch", "input", patch), want},
		{"script", "codex", call(t, 1, "custom_tool_call", "exec", "input", "text(await tools.apply_patch("+quoted(patch)+"))"), want},
		{"template", "codex", call(t, 1, "custom_tool_call", "exec", "input", "tools.apply_patch(`"+strings.ReplaceAll(patch, `\`, `\\`)+"`)"), want},
		{"command", "codex", call(t, 1, "function_call", "exec_command", "arguments", quoted(map[string]string{"cmd": "apply_patch <<'EOF'\n" + patch + "\nEOF"})), want},
		{"command list", "codex", call(t, 1, "function_call", "shell", "arguments", quoted(map[string]any{"command": []string{"apply_patch", patch}})), want},
		{"output", "codex", call(t, 1, "custom_tool_call_output", "", "input", patch), nil},
		{"network", "codex", call(t, 1, "custom_tool_call", "apply_patch", "input", "*** Add File: \\\\server\\share\\a"), nil},
		{"write", "claudecode", claude("Write", "file_path", `D:\new\a.py`), []string{`D:\new`}},
		{"edit", "claudecode", claude("Edit", "file_path", `D:\new\a.py`), []string{`D:\new`}},
		{"notebook", "claudecode", claude("NotebookEdit", "notebook_path", `D:\new\a.ipynb`), []string{`D:\new`}},
		{"read", "claudecode", claude("Read", "file_path", `D:\new\a.py`), nil},
	} {
		var r recordTable
		r.parse(c.owner, []byte(c.line))
		slices.Sort(r.Folders)
		if !slices.Equal(r.Folders, c.want) || !r.Started.Equal(at(1)) {
			t.Errorf("%s: got %q, want %q, started %s", c.name, r.Folders, c.want, r.Started)
		}
	}
}

// A forked session opens with the time of the fork.
func TestForkedSessionStartsWithItsHistory(t *testing.T) {
	path := session(sandbox(t), 1)
	records := []Item{{Path: path, Agent: "claudecode"}}
	table := writeTable{Records: map[string]recordTable{}}
	line := func(hour int) string { return jsonLine(t, map[string]any{"timestamp": at(hour)}) }
	body := "{}\n" + line(9) + line(2) + line(3)
	for range 2 {
		write(t, path, body)
		table.update(t.Context(), records)
		if got := table.Records[path].Started; !got.Equal(at(2)) {
			t.Fatal(got)
		}
		// What is added later is no start.
		body += line(10)
	}
}

func TestWorkFolder(t *testing.T) {
	home, err := filepath.EvalSymlinks(sandbox(t))
	if err != nil {
		t.Fatal(err)
	}
	disk := filepath.Join(home, "disk")
	in := func(parts ...string) string { return filepath.Join(append([]string{disk}, parts...)...) }
	for _, dir := range []string{in("project", "sub"), in("made", "src", "deep"), in("made", "build"), in("old", "mine"), in("old", "new", "x"), in("copied", "a"), in("repo", "lib"), in("around", "repo", "lib"), in("tools", ".hidden", "x"), filepath.Join(home, "Desktop"), filepath.Join(home, "fresh")} {
		mkdir(t, dir)
	}
	for _, dir := range []string{in("repo"), in("around", "repo")} {
		runGit(t, dir, "init", "-q")
	}
	err = filepath.WalkDir(home, func(path string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			born(t, at(-100), path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	// The sessions ran from 0 to 10.
	born(t, at(1), in("made"), in("around"), filepath.Join(home, "fresh"))
	born(t, at(2), in("made", "src"), in("old", "new"), in("around", "repo"), in("around", "repo", "lib"))
	born(t, at(3), in("made", "src", "deep"), in("old", "new", "x"))
	born(t, at(500), in("copied"), in("copied", "a"), in("made", "build"))
	j := job{project: in("project"), first: at(0)}
	for folder, want := range map[string]string{
		in("project", "sub"):              "",
		in("made", "src", "deep"):         in("made"),
		in("made", "src", "deep", "gone"): in("made"),
		// Built again after the last word.
		in("made", "build"):                 in("made"),
		in("old", "mine"):                   in("old", "mine"),
		in("old", "mine", "gone"):           "",
		in("old", "new", "x"):               in("old", "new"),
		in("copied", "a"):                   in("copied", "a"),
		in("repo", "lib"):                   in("repo"),
		in("around", "repo", "lib"):         in("around"),
		in("tools", ".hidden", "x"):         in("tools"),
		filepath.Join(home, "Desktop"):      "",
		filepath.Join(home, "fresh"):        filepath.Join(home, "fresh"),
		filepath.Join(home, ".claude", "x"): home,
		`Q:\gone\x`:                         "",
		`\\localhost\none\x`:                "",
	} {
		if got := j.work(home, folder, at(10)); got != want {
			t.Errorf("%s: got %q, want %q", folder, got, want)
		}
	}
	// Without a project everything is outside of it.
	if got := (&job{first: at(0)}).work(home, in("project", "sub"), at(10)); got != in("project", "sub") {
		t.Error("no project", got)
	}
}

// Packing a Codex record sets its file back to when the session began. What the
// session made after that is still its work.
func TestPackedSessionEndsWithItsLastLine(t *testing.T) {
	home, err := filepath.EvalSymlinks(sandbox(t))
	if err != nil {
		t.Fatal(err)
	}
	withAgents(t)
	project, work := filepath.Join(home, "disk", "project"), filepath.Join(home, "disk", "work")
	mkdir(t, project)
	mkdir(t, filepath.Join(work, "src"))
	write(t, filepath.Join(work, "tool.py"), "x")
	write(t, filepath.Join(work, "__pycache__", "tool.cpython-312.pyc"), "x")
	line := func(hour int, payload map[string]string) string {
		return `{"timestamp":"` + at(hour).Format(time.RFC3339Nano) + `","payload":` + strings.TrimSpace(jsonLine(t, payload)) + "}\n"
	}
	enc, err := zstd.NewWriter(nil)
	if err != nil {
		t.Fatal(err)
	}
	path := session(home, 1) + ".zst"
	write(t, path, string(enc.EncodeAll([]byte(line(0, map[string]string{"cwd": project})+
		line(2, map[string]string{"type": "custom_tool_call", "name": "apply_patch", "input": "*** Add File: " + filepath.Join(work, "src", "a.cs")})+
		line(5, map[string]string{"type": "message"})), nil)))
	if err := os.Chtimes(path, at(0), at(0)); err != nil {
		t.Fatal(err)
	}
	born(t, at(-100), filepath.Join(home, "disk"), project)
	born(t, at(1), work, filepath.Join(work, "src"))
	roots, warnings := ListRoots(home, appdir.Config{})
	if len(roots) != 2 || roots[1].Path != work || len(warnings) != 0 {
		t.Error(roots, warnings)
	}
}

// Without a repository, everything below the folder agents worked in is one
// project. A repository inside keeps its own.
func TestLooseFoldersBelongToTheirProject(t *testing.T) {
	home, err := filepath.EvalSymlinks(sandbox(t))
	if err != nil {
		t.Fatal(err)
	}
	withAgents(t)
	project := filepath.Join(home, "disk", "project")
	part, repo, inner := filepath.Join(project, "temp"), filepath.Join(project, "repo"), filepath.Join(project, "inner")
	for _, dir := range []string{filepath.Join(part, "a", "deep"), filepath.Join(part, "b"), filepath.Join(repo, "src"), filepath.Join(inner, "c")} {
		write(t, filepath.Join(dir, "tool.py"), "x")
		write(t, filepath.Join(dir, "__pycache__", "tool.cpython-312.pyc"), "x")
	}
	write(t, filepath.Join(part, "web", "package.json"), "{}")
	mkdir(t, filepath.Join(part, "web", "node_modules"))
	runGit(t, repo, "init", "-q")
	write(t, session(home, 1), meta(t, project))
	write(t, session(home, 2), meta(t, inner))
	check := func(name string, roots []string, want map[string]string) {
		t.Helper()
		got := map[string]string{}
		for _, i := range Run(home, appdir.Config{}, roots).Items {
			if i.Kind == Build || i.Kind == Dependency {
				rel, _ := filepath.Rel(project, filepath.Dir(i.Path))
				got[filepath.ToSlash(rel)] = i.Project.Root
				if !slices.Equal(i.Project.Agents, []string{"codex"}) && i.Project.Root != repo {
					t.Errorf("%s: %s has agents %q", name, rel, i.Project.Agents)
				}
			}
		}
		if !maps.Equal(got, want) {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}
	all := map[string]string{"temp/a/deep": project, "temp/b": project, "temp/web": project, "repo/src": repo, "inner/c": inner}
	check("default", nil, all)
	check("--root", []string{project}, all)
	check("a part of it", []string{part}, map[string]string{"temp/a/deep": part, "temp/b": part, "temp/web": part})
}

// Builds in a folder an agent made on another drive are found with the project,
// and with no other one.
func TestScanFollowsAgentsOutside(t *testing.T) {
	home, err := filepath.EvalSymlinks(sandbox(t))
	if err != nil {
		t.Fatal(err)
	}
	withAgents(t)
	in := func(parts ...string) string { return filepath.Join(append([]string{home, "disk"}, parts...)...) }
	project, other, work := in("project"), in("other"), in("work")
	for _, dir := range []string{project, other, work} {
		for _, f := range []string{"tool.py", "__pycache__/tool.cpython-312.pyc"} {
			write(t, filepath.Join(dir, "scripts", f), "x")
		}
	}
	mkdir(t, filepath.Join(work, "src"))
	private := filepath.Join(home, ".claude", "projects", "memory")
	mkdir(t, private)
	body := meta(t, project) +
		call(t, 1, "custom_tool_call", "exec", "input", `tools.apply_patch("*** Begin Patch\n*** Add File: `+strings.ReplaceAll(filepath.Join(work, "src", "a.cs"), `\`, `\\`)+`\n+x")`) +
		added(t, 2, filepath.Join(other, "scripts", "b.py"), filepath.Join(private, "c.md"))
	write(t, session(home, 1), body)
	write(t, session(home, 2), meta(t, other)+added(t, 1, "d"))
	stamp := func(when time.Time) {
		t.Helper()
		for _, n := range []int{1, 2} {
			if err := os.Chtimes(session(home, n), when, when); err != nil {
				t.Fatal(err)
			}
		}
	}
	err = filepath.WalkDir(in(), func(path string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			born(t, at(-100), path)
		}
		if err == nil {
			err = os.Chtimes(path, at(0), at(0))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	born(t, at(1), work, filepath.Join(work, "src"), filepath.Join(work, "scripts"))
	stamp(at(3))
	check := func(name string, roots []string, discover, selected bool, want ...string) {
		t.Helper()
		r := RunWithDiscovery(home, appdir.Config{}, roots, discover)
		got := []string{}
		for _, i := range r.Items {
			if i.Kind != Build {
				continue
			}
			folder := filepath.Dir(filepath.Dir(i.Path))
			got = append(got, folder)
			if i.DefaultSelected != selected {
				t.Errorf("%s: %s: selected is %v", name, i.Path, i.DefaultSelected)
			}
			if !discover {
				folder = filepath.Dir(i.Path)
			}
			if i.Project.Root != folder || i.Project.Name != filepath.Base(folder) {
				t.Errorf("%s: %s belongs to %q", name, i.Path, i.Project)
			}
		}
		slices.Sort(got)
		if !slices.Equal(got, want) || len(r.Warnings) != 0 {
			t.Errorf("%s: got %q, want %q, warnings %q", name, got, want, r.Warnings)
		}
	}
	// The first scan reads the records, the second one the table.
	for range 2 {
		check("default", nil, true, true, other, project, work)
		check("--root", []string{project}, true, true, project, work)
		check("the other project", []string{other}, true, true, other)
		check("no sessions", []string{project}, false, true, project)
	}
	// The project is being worked on, although nothing changed out there.
	stamp(time.Now())
	check("in use", nil, true, false, other, project, work)
	check("in use, --root", []string{project}, true, false, project, work)
	// What was left outside outlives the project.
	stamp(at(3))
	if err := os.RemoveAll(project); err != nil {
		t.Fatal(err)
	}
	check("project gone", nil, true, true, other, work)
}
