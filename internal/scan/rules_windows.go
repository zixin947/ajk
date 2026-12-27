package scan

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func init() {
	platformItem, platformValid = windowsItem, windowsValid
	platformOwnership = windowsOwnership
	platformEntry = windowsEntry
	rules["venv"], rules["env"] = rules[".venv"], rules[".venv"]
	for name, markers := range map[string][]string{
		"build":   {"build.gradle.kts"},
		".gradle": {"build.gradle.kts", "settings.gradle", "settings.gradle.kts"},
	} {
		r := rules[name]
		r.markers = append(slices.Clone(r.markers), markers...)
		rules[name] = r
	}
}

// artifact is a build folder. manual leaves the choice to the user, and the
// notice says why.
type artifact struct {
	manual            bool
	notice, protected string
}

// noBasis is what a dependency without a manifest has as Restore. Such items
// are never chosen for the user.
const noBasis = "none"

func windowsItem(s *scanner, dir, path string) bool {
	a, ok := windowsArtifact(path)
	if !ok {
		return false
	}
	root, err := project(dir)
	if err != nil {
		s.warn(err)
		a.protected = "unknown project"
	}
	if root == "" {
		root = s.looseProject(dir)
	}
	item := Item{
		ID:   fmt.Sprintf("%x", sha256.Sum256([]byte(path))),
		Path: path, Project: Project{Root: root, Name: filepath.Base(root), Agents: append([]string{}, s.projects[root]...)},
		Agent: s.owner(path), Kind: Build,
		Rebuildable: true, DeleteMode: Permanent,
		Notice: a.notice, Protected: a.protected,
	}
	if a.manual {
		item.Restore = noBasis
	}
	s.add(item)
	return true
}

// windowsValid looks at the folder again. A new file, a source that is gone or
// a list that no longer fits stops the cleaning.
func windowsValid(i Item) (valid, known bool) {
	name := filepath.Base(i.Path)
	if i.Kind != Build || !named(strings.ToLower(name)) {
		return false, false
	}
	if r, ok := rules[name]; ok && (&scanner{}).matches(i.Path, r) {
		return true, true
	}
	if k, ok := output(i.Path); ok {
		return k == i.Kind, true
	}
	a, ok := windowsArtifact(i.Path)
	return ok && (!a.manual || i.Restore == noBasis) && (a.protected == "" || i.Protected != ""), true
}

// windowsOwnership replaces the shared answer where that one does not know the
// folder, or compares names by case and takes satellite libraries for strangers.
func windowsOwnership(ctx context.Context, i Item) (notice, block string, known bool) {
	if i.Kind == Dependency && rules[filepath.Base(i.Path)].inside {
		return "", venvStranger(i.Path), true
	}
	if i.Kind != Build {
		return "", "", false
	}
	parent := filepath.Dir(i.Path)
	switch strings.ToLower(filepath.Base(i.Path)) {
	case "bin":
		if noRepo(parent) {
			notice = looseOutput
		}
		return notice, unlisted(i.Path), true
	case "dist":
		block = ownSource(ctx, i.Path)
		return "", block, block != ""
	case "build":
		if marker(parent, "build.gradle") {
			return "", "", false
		}
		if marker(parent, "package.json") {
			block = ownSource(ctx, i.Path)
			return "", block, block != ""
		}
		if marker(parent, "build.gradle.kts") {
			return "", "", true
		}
		a, ok := windowsArtifact(i.Path)
		return a.notice, a.protected, ok
	}
	return "", "", false
}

// ownSource says that a folder git does not ignore holds source files, which no
// bundler writes. What git ignores is taken for the work of one.
func ownSource(ctx context.Context, path string) string {
	found := false
	err := filepath.WalkDir(path, func(_ string, d fs.DirEntry, err error) error {
		if err == nil {
			err = ctx.Err()
		}
		if err != nil || d.IsDir() {
			return err
		}
		switch name := strings.ToLower(d.Name()); filepath.Ext(name) {
		case ".ts", ".tsx", ".mts", ".cts", ".vue", ".svelte", ".jsx":
			if !strings.HasSuffix(name, ".d.ts") {
				found = true
				return fs.SkipAll
			}
		}
		return nil
	})
	switch {
	case err != nil:
		return "产物依据已变化"
	case !found:
		return ""
	}
	if _, ignored := gitIgnores(path); ignored {
		return ""
	}
	return "含源码文件"
}

// windowsEntry looks for data and models in what a build wrote. They may have
// taken days to make, or a long download.
func windowsEntry(i *Item, path string) string {
	if !i.Kind.BuildLike() {
		return ""
	}
	switch ext := strings.ToLower(filepath.Ext(path)); ext {
	case ".duckdb", ".safetensors", ".gguf", ".ckpt", ".pt", ".pth", ".onnx":
		// A package in an environment of tox brings its own, and .pth files are
		// how Python finds some of them.
		if !strings.Contains(strings.ToLower(path), `\site-packages\`) {
			return "含数据或模型文件"
		}
	}
	return ""
}

func named(name string) bool {
	switch name {
	case "__pycache__", "build", "out", "bin", "obj":
		return true
	}
	return strings.HasPrefix(name, "cmake-build-")
}

// windowsArtifact is asked about folders the shared rules do not recognise.
func windowsArtifact(path string) (artifact, bool) {
	name := strings.ToLower(filepath.Base(path))
	switch {
	case !named(name):
		return artifact{}, false
	case name == "__pycache__":
		return bytecode(path)
	case name != "bin" && name != "obj" && cmakeTree(path):
		inside, ignored := gitIgnores(path)
		return artifact{manual: true, notice: "删除后需要按原来的参数重新运行 cmake，请先确认里面没有自己的文件"}, !inside || ignored
	case strings.HasPrefix(name, "cmake-build-"):
		return artifact{}, false
	}
	return dotnetOutput(path, name)
}

// gitIgnores says whether the folder is inside a repository, and ignored there.
func gitIgnores(path string) (inside, ignored bool) {
	parent := filepath.Dir(path)
	if noRepo(parent) {
		return false, false
	}
	_, err := git(context.Background(), parent, "check-ignore", "-q", "--", filepath.Base(path)+"/")
	return true, err == nil
}

// bytecode accepts a __pycache__ holding nothing but compiled modules. One
// whose source is gone may be the last copy, so it is not chosen for the user.
func bytecode(path string) (artifact, bool) {
	entries, err := os.ReadDir(path)
	if err != nil || len(entries) == 0 || !realDir(path) {
		return artifact{}, false
	}
	beside, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		return artifact{}, false
	}
	sources := map[string]bool{}
	for _, e := range beside {
		if e.Type().IsRegular() {
			sources[strings.ToLower(e.Name())] = true
		}
	}
	a := artifact{}
	for _, e := range entries {
		name := strings.ToLower(e.Name())
		if !e.Type().IsRegular() || filepath.Ext(name) != ".pyc" {
			return artifact{}, false
		}
		module, _, _ := strings.Cut(name, ".")
		if !sources[module+".py"] && !sources[module+".pyw"] {
			a.manual, a.notice = true, "部分字节码找不到源文件"
		}
	}
	return a, true
}

// cmakeTree accepts a build tree, or a folder of nothing but build trees.
func cmakeTree(path string) bool {
	if !realDir(path) {
		return false
	}
	if cmakeCache(path) {
		return true
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !e.IsDir() || !cmakeCache(filepath.Join(path, e.Name())) {
			return false
		}
	}
	return len(entries) > 0
}

// cmakeCache wants the source the tree was made from to exist outside of it.
func cmakeCache(dir string) bool {
	for _, line := range textLines(filepath.Join(dir, "CMakeCache.txt")) {
		if source, ok := strings.CutPrefix(line, "CMAKE_HOME_DIRECTORY:INTERNAL="); ok {
			source = filepath.FromSlash(source)
			return filepath.IsAbs(source) && !contains(dir, source) && regular(filepath.Join(source, "CMakeLists.txt"))
		}
	}
	return false
}

func regular(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode().IsRegular()
}

const textLimit = 16 << 20

// textLines reads a file a build tool wrote, or nothing if it is not one.
func textLines(path string) []string {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > textLimit {
		return nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	lines := strings.Split(strings.TrimPrefix(string(b), "\ufeff"), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimSpace(line)
	}
	return lines
}

// dotnetEvidence is what the shared rule wants to see before it asks git.
func dotnetEvidence(path, name string) bool {
	if !hasFile(filepath.Dir(path), ".csproj", ".fsproj", ".vbproj") {
		return false
	}
	if name == "obj" {
		return marker(path, "project.assets.json")
	}
	for _, config := range []string{"Debug", "Release"} {
		d := filepath.Join(path, config)
		entries, _ := os.ReadDir(d)
		for _, v := range entries {
			if name == "bin" && v.IsDir() && hasFile(filepath.Join(d, v.Name()), ".deps.json") {
				return true
			}
		}
	}
	return false
}

// built is every file MSBuild says it wrote, by lower case path.
type built map[string]bool

func (b built) add(path string) {
	if filepath.IsAbs(path) {
		b[strings.ToLower(filepath.Clean(path))] = true
	}
}

const looseOutput = "不在 Git 仓库里，删前请确认能重新编译，也没有别的项目引用它"

// lists reads what the projects that may write to an output folder built.
func lists(path string) built {
	files := built{}
	for _, obj := range intermediates(filepath.Dir(path)) {
		files.read(obj, obj, 0)
	}
	return files
}

// unlisted says why an output folder may hold more than a build made.
func unlisted(path string) string {
	files := lists(path)
	if len(files) == 0 {
		return missingList
	}
	if other := files.stranger(path, path); other != "" {
		// %q would double the backslashes the user gets to see.
		return "含非编译生成的文件 \"" + other + "\""
	}
	if other := changedCopy(path); other != "" {
		return "含项目里没有同样内容的文件 \"" + other + "\""
	}
	return ""
}

// compiled says that a file is of a kind compilers and packages make, which no
// program writes to while it runs.
func compiled(path string) bool {
	name := strings.ToLower(filepath.Base(path))
	switch filepath.Ext(name) {
	case ".dll", ".exe", ".pdb", ".xml", ".winmd", ".pri", ".lib", ".exp", ".so", ".dylib", ".a":
		return true
	}
	for _, suffix := range []string{".deps.json", ".runtimeconfig.json", ".runtimeconfig.dev.json", ".staticwebassets.runtime.json", ".staticwebassets.endpoints.json"} {
		if strings.HasSuffix(name, suffix) {
			return true
		}
	}
	return name == ".ds_store"
}

// changedCopy returns the first file the project no longer has a copy of. The
// build lists settings and databases it copies here as well, and the program
// or the user may have changed them since.
func changedCopy(bin string) string {
	var projects []string
	for _, obj := range intermediates(filepath.Dir(bin)) {
		projects = append(projects, filepath.Dir(obj))
	}
	other := ""
	err := filepath.WalkDir(bin, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || compiled(path) {
			return err
		}
		rel, err := filepath.Rel(bin, path)
		if err != nil {
			return err
		}
		// Below bin come the configuration, the framework and maybe more
		// before the path the file has in the project.
		for _, project := range projects {
			// The launcher for other systems is called like its project.
			if marker(project, d.Name()+".csproj", d.Name()+".fsproj", d.Name()+".vbproj") {
				return nil
			}
			for rest, more := rel, true; more; {
				if sameFile(path, filepath.Join(project, rest)) {
					return nil
				}
				_, rest, more = strings.Cut(rest, `\`)
			}
		}
		other = rel
		return fs.SkipAll
	})
	if err != nil && other == "" {
		return filepath.Base(bin)
	}
	return other
}

// sameFile says that two different files hold the same bytes.
func sameFile(a, b string) bool {
	x, err := os.Lstat(a)
	if err != nil {
		return false
	}
	y, err := os.Lstat(b)
	if err != nil || !x.Mode().IsRegular() || !y.Mode().IsRegular() || x.Size() != y.Size() || os.SameFile(x, y) {
		return false
	}
	f, err := os.Open(a)
	if err != nil {
		return false
	}
	defer f.Close()
	g, err := os.Open(b)
	if err != nil {
		return false
	}
	defer g.Close()
	p, q := make([]byte, 64<<10), make([]byte, 64<<10)
	for {
		n, err := io.ReadFull(f, p)
		m, _ := io.ReadFull(g, q)
		if n != m || !bytes.Equal(p[:n], q[:m]) {
			return false
		}
		if err != nil {
			return err == io.EOF || err == io.ErrUnexpectedEOF
		}
	}
}

// dotnetOutput completes the shared rule for bin and obj, which needs git and
// the files of an SDK project. MSBuild leaves a list of what it wrote in obj.
// Without git to say that a folder is disposable, every file has to be on it.
func dotnetOutput(path, name string) (artifact, bool) {
	parent := filepath.Dir(path)
	if !realDir(path) {
		return artifact{}, false
	}
	shared := dotnetEvidence(path, name)
	found := false
	if name == "obj" {
		found = built{}.read(path, path, 0)
	} else {
		for file := range lists(path) {
			if contains(path, file) && regular(file) {
				found = true
				break
			}
		}
	}
	if !shared && !found {
		return artifact{}, false
	}
	a := artifact{}
	if noRepo(parent) {
		a.manual, a.notice = true, looseOutput
	} else {
		if shared {
			// The shared rule has asked git already, and the answer was no.
			return artifact{}, false
		}
		if _, ignored := gitIgnores(path); !ignored {
			return artifact{}, false
		}
	}
	if name != "obj" {
		a.protected = unlisted(path)
	}
	return a, true
}

// intermediates lists the obj folder beside an output folder, and those of the
// projects next to it, which may share the output folder.
func intermediates(parent string) []string {
	var out []string
	add := func(dir string) bool {
		info, err := os.Lstat(dir)
		if err == nil && info.IsDir() {
			out = append(out, dir)
			return true
		}
		return false
	}
	if add(filepath.Join(parent, "obj")) {
		return out
	}
	entries, _ := os.ReadDir(parent)
	for _, e := range entries {
		if e.IsDir() {
			add(filepath.Join(parent, e.Name(), "obj"))
		}
	}
	return out
}

// read adds the lists below an obj folder whose project still exists.
func (b built) read(obj, dir string, depth int) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	found := false
	for _, e := range entries {
		if e.IsDir() {
			if depth < 4 && b.read(obj, filepath.Join(dir, e.Name()), depth+1) {
				found = true
			}
			continue
		}
		if project, ok := strings.CutSuffix(e.Name(), ".FileListAbsolute.txt"); ok && projectExists(obj, dir, project, entries) {
			found = true
			for _, line := range textLines(filepath.Join(dir, e.Name())) {
				b.add(line)
			}
		}
	}
	if found {
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), "PublishOutputs.") {
				for _, line := range textLines(filepath.Join(dir, e.Name())) {
					b.add(line)
				}
			}
		}
	}
	return found
}

// projectExists looks beside obj, then where the compiler was told it is.
func projectExists(obj, dir, project string, entries []os.DirEntry) bool {
	switch strings.ToLower(filepath.Ext(project)) {
	case ".csproj", ".fsproj", ".vbproj":
	default:
		return false
	}
	if regular(filepath.Join(filepath.Dir(obj), project)) {
		return true
	}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".GeneratedMSBuildEditorConfig.editorconfig") {
			continue
		}
		for _, line := range textLines(filepath.Join(dir, e.Name())) {
			if folder, ok := strings.CutPrefix(line, "build_property.ProjectDir = "); ok && filepath.IsAbs(folder) && regular(filepath.Join(folder, project)) {
				return true
			}
		}
	}
	return false
}

// stranger returns the first file no build accounts for, relative to root.
func (b built) stranger(root, dir string) string {
	name := func(path string) string {
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return path
		}
		return rel
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return name(dir)
	}
	for _, e := range entries {
		if path := filepath.Join(dir, e.Name()); strings.HasSuffix(strings.ToLower(e.Name()), ".deps.json") && b[strings.ToLower(path)] {
			b.references(path)
		}
	}
	for _, e := range entries {
		path := filepath.Join(dir, e.Name())
		if e.IsDir() {
			if other := b.stranger(root, path); other != "" {
				return other
			}
			continue
		}
		// Finder leaves one in every folder it has shown, as on a shared disk.
		if e.Type().IsRegular() && e.Name() == ".DS_Store" {
			continue
		}
		low := strings.ToLower(path)
		// Symbols and documentation come along with their assembly.
		stem, side := strings.CutSuffix(low, ".pdb")
		if !side {
			stem, side = strings.CutSuffix(low, ".xml")
		}
		if !e.Type().IsRegular() || !b[low] && !(side && (b[stem+".dll"] || b[stem+".exe"])) {
			return name(path)
		}
	}
	return ""
}

// references adds the libraries a .deps.json names. An incremental build may
// leave them off its own list.
func (b built) references(path string) {
	type assets map[string]json.RawMessage
	var deps struct {
		Targets map[string]map[string]struct{ Runtime, Native, Resources, RuntimeTargets assets }
	}
	if json.Unmarshal([]byte(strings.Join(textLines(path), "\n")), &deps) != nil {
		return
	}
	dir := filepath.Dir(path)
	for _, libraries := range deps.Targets {
		for _, l := range libraries {
			for _, group := range []assets{l.Runtime, l.Native} {
				for file := range group {
					b.add(filepath.Join(dir, filepath.Base(filepath.FromSlash(file))))
				}
			}
			for file := range l.Resources {
				file = filepath.FromSlash(file)
				b.add(filepath.Join(dir, filepath.Base(filepath.Dir(file)), filepath.Base(file)))
			}
			for file := range l.RuntimeTargets {
				if local := filepath.FromSlash(file); filepath.IsLocal(local) {
					b.add(filepath.Join(dir, local))
				}
			}
		}
	}
}
