package scan

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
)

func init() { platformActivity = (*scanner).workActivity }

// ran is a session and the folder it was started in. One without a file of its
// own comes with the time it was last used.
type ran struct {
	path, agent, cwd string
	used             time.Time
}

// job is what all sessions of one project say together.
type job struct {
	// project is empty when the folder is gone or is none to scan, such as
	// the home. Everything written is then outside.
	project       string
	first, latest time.Time
	// folders were written into, until the given time at the latest.
	folders map[string]time.Time
	agents  map[string][]string
}

// outside looks for the folders agents wrote into away from the project they
// were started in, such as D:\work for a project on J:. With only, it asks
// the sessions of the projects below these folders and no others.
func (s *scanner) outside(home string, sessions []ran, only []string, add func(path, source string) (string, error)) int {
	if s.ctx.Err() != nil {
		return 0
	}
	real := map[string]string{}
	var projects []string
	for _, r := range sessions {
		if _, ok := real[r.cwd]; ok {
			continue
		}
		real[r.cwd] = ""
		if localDrive(r.cwd) {
			if p, err := windowsRoot(home, r.cwd); err == nil {
				real[r.cwd] = p
				projects = append(projects, p)
			}
		}
	}
	for _, r := range sessions {
		p := real[r.cwd]
		for _, root := range only {
			if p != "" && contains(root, p) {
				s.know(p, r.agent)
			} else if p != "" && contains(p, root) {
				// Only this part of the project is looked at.
				s.know(root, r.agent)
			}
		}
	}
	var records []ran
	var files []Item
	for _, r := range sessions {
		p := real[r.cwd]
		if only == nil || p != "" && slices.ContainsFunc(only, func(root string) bool { return contains(root, p) }) {
			records = append(records, r)
			if namesFiles(r.agent) {
				files = append(files, Item{Path: r.path, Agent: r.agent})
			}
		}
	}
	if len(records) == 0 {
		return 0
	}
	paths, err := appdir.Resolve()
	if err != nil {
		s.warn(err)
		return 0
	}
	table := loadTable(paths)
	read, waiting := table.update(s.ctx, files)
	if waiting > 0 {
		s.warn(fmt.Errorf("还有 %d 个会话没有读完，可能漏掉项目外的目录，再次扫描会继续", waiting))
	}
	if read > 0 {
		_ = table.save(paths)
	}

	jobs := map[string]*job{}
	touch := func(dir string, latest time.Time) {
		if s.outsides == nil {
			s.outsides = map[string]time.Time{}
		}
		if latest.After(s.outsides[dir]) {
			s.outsides[dir] = latest
		}
	}
	for _, r := range records {
		key := real[r.cwd]
		if key == "" {
			key = r.cwd
		}
		j := jobs[key]
		if j == nil {
			j = &job{project: real[r.cwd], folders: map[string]time.Time{}, agents: map[string][]string{}}
			jobs[key] = j
		}
		t := table.Records[r.path]
		if !namesFiles(r.agent) {
			// It still shows when the project was last worked on.
			t = recordTable{Modified: r.used}
			if r.path != "" {
				t.Modified = lastWritten(r.path)
			}
		}
		if !t.Started.IsZero() && (j.first.IsZero() || t.Started.Before(j.first)) {
			j.first = t.Started
		}
		if t.last().After(j.latest) {
			j.latest = t.last()
		}
		for _, folder := range t.Folders {
			if t.last().After(j.folders[folder]) {
				j.folders[folder] = t.last()
			}
			j.agents[folder] = addSource(j.agents[folder], r.agent)
		}
	}
	found := 0
	for _, j := range jobs {
		// The sessions themselves are listed only without --root.
		if j.project != "" {
			touch(j.project, j.latest)
		}
		for folder, until := range j.folders {
			work := j.work(home, folder, until)
			// Another project speaks for itself.
			if work == "" || slices.ContainsFunc(projects, func(p string) bool { return p != j.project && contains(p, work) }) {
				continue
			}
			for _, id := range j.agents[folder] {
				if s.addSession(work, id, add) {
					found++
					touch(work, j.latest)
				}
			}
		}
	}
	return found
}

// work returns the folder to scan for one an agent wrote into. An agent that
// needs room makes a folder, and builds end up anywhere in it, so this is the
// topmost folder that appeared while agents worked on the project. One that
// was there before stands for itself, or for the repository it is in.
func (j *job) work(home, folder string, until time.Time) string {
	folder = visible(folder)
	if !localDrive(folder) {
		return ""
	}
	gone := false
	for !isDir(folder) {
		if filepath.Dir(folder) == folder {
			return ""
		}
		folder, gone = filepath.Dir(folder), true
	}
	real, err := throughJunctions(folder)
	if err != nil || j.project != "" && contains(j.project, real) {
		return ""
	}
	made, repo := "", ""
	for dir, old := real, false; !contains(dir, home) && filepath.Dir(dir) != dir && (j.project == "" || !contains(dir, j.project)); dir = filepath.Dir(dir) {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil && repo == "" {
			repo = dir
		}
		born := created(dir)
		old = old || j.first.IsZero() || born.Before(j.first)
		// A folder copied here later is newer than the last word on it.
		if !old && !born.After(until) {
			made = dir
		}
	}
	switch {
	case repo != "" && (made == "" || contains(repo, made)):
		return repo
	case made != "":
		return made
	case gone || strings.EqualFold(filepath.Dir(real), home):
		// The desktop and the downloads hold more than an agent's work.
		return ""
	}
	return real
}

// visible cuts a path before its first hidden folder. These hold settings.
func visible(path string) string {
	for dir := path; filepath.Dir(dir) != dir; dir = filepath.Dir(dir) {
		if strings.HasPrefix(filepath.Base(dir), ".") {
			path = filepath.Dir(dir)
		}
	}
	return path
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func created(path string) time.Time {
	info, err := os.Lstat(path)
	if err != nil {
		return time.Time{}
	}
	data, ok := info.Sys().(*syscall.Win32FileAttributeData)
	if !ok {
		return time.Time{}
	}
	return time.Unix(0, data.CreationTime.Nanoseconds())
}

// workActivity adds the sessions of a project to its folder and to what lies
// outside of it. A project that is worked on still needs its tools there.
func (s *scanner) workActivity(root string, a *activity) {
	for work, latest := range s.outsides {
		if contains(work, root) || contains(root, work) {
			a.add(latest)
		}
	}
}

// The shared reader records Write and Add File. On Windows, keep Claude's
// explicit edit targets as report-only evidence too. Only absolute paths
// identify working folders outside the project.
func (r *recordTable) windowsTargets(owner string, line []byte) {
	var names []string
	switch owner {
	case "claudecode":
		if !bytes.Contains(line, []byte(`"tool_use"`)) {
			return
		}
		var event struct {
			Timestamp time.Time
			Message   struct{ Content json.RawMessage }
		}
		var blocks []struct {
			Type, Name string
			Input      struct {
				File     string `json:"file_path"`
				Notebook string `json:"notebook_path"`
			}
		}
		if json.Unmarshal(line, &event) != nil || json.Unmarshal(event.Message.Content, &blocks) != nil {
			return
		}
		for _, b := range blocks {
			if b.Type != "tool_use" {
				continue
			}
			var target string
			switch b.Name {
			case "Write", "Edit", "MultiEdit":
				target = b.Input.File
			case "NotebookEdit":
				target = b.Input.Notebook
			default:
				continue
			}
			if target != "" {
				names = append(names, target)
				if b.Name != "Write" && !event.Timestamp.IsZero() {
					r.add(agentWrite{target, event.Timestamp})
				}
			}
		}
	case "codex":
		if !bytes.Contains(line, []byte(" File: ")) {
			return
		}
		var event struct {
			Payload struct{ Type, Name, Input, Arguments string }
		}
		if json.Unmarshal(line, &event) != nil {
			return
		}
		p := event.Payload
		switch {
		case p.Type == "custom_tool_call":
			names = patched(p.Input, p.Name != "apply_patch")
		case p.Type == "function_call":
			var arguments any
			if json.Unmarshal([]byte(p.Arguments), &arguments) == nil {
				names = patchedIn(arguments)
			}
		}
	}
	for _, name := range names {
		if filepath.IsAbs(name) && len(filepath.VolumeName(name)) == 2 && !strings.ContainsAny(name, "\r\n\x00") {
			r.addFolder(filepath.Dir(filepath.Clean(name)))
		}
	}
}

func patchedIn(v any) []string {
	var out []string
	switch v := v.(type) {
	case string:
		return patched(v, false)
	case []any:
		for _, x := range v {
			out = append(out, patchedIn(x)...)
		}
	case map[string]any:
		for _, x := range v {
			out = append(out, patchedIn(x)...)
		}
	}
	return out
}

// patched lists the files named by the patches in text. In code a patch is
// written as a string, with its line ends and backslashes escaped.
func patched(text string, code bool) []string {
	var out []string
	for _, mark := range []string{"*** Add File: ", "*** Update File: ", "*** Move to: "} {
		for rest, at := text, 0; ; {
			n := strings.Index(rest, mark)
			if n < 0 {
				break
			}
			before := text[:at+n]
			at += n + len(mark)
			rest = text[at:]
			// A line of content starts with a sign.
			if before == "" || strings.HasSuffix(before, "\n") || code && strings.HasSuffix(before, `\n`) {
				out = append(out, patchName(rest, code))
			}
		}
	}
	return out
}

func patchName(text string, code bool) string {
	line, _, _ := strings.Cut(text, "\n")
	line = strings.TrimSuffix(line, "\r")
	if !code {
		return line
	}
	var name []byte
	for n := 0; n < len(line); n++ {
		if line[n] == '\\' && n+1 < len(line) {
			if n++; line[n] == 'n' || line[n] == 'r' {
				break
			}
		}
		name = append(name, line[n])
	}
	return string(name)
}
