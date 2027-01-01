package dupes

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/zixin947/ajk/internal/agent"
	"github.com/zixin947/ajk/internal/leftover"
	"github.com/zixin947/ajk/internal/scan"
)

// Behind takes a quick look at every project a scan went to. items is all the
// scan found, sessions included. Each project is looked at once, however many
// roots lead to it. It is an error if nothing could be said about any of them.
func Behind(ctx context.Context, o Options, roots []string, items []scan.Item) (*Report, error) {
	places := []string{}
	cache := cacheLocation(o.Paths.Cache)
	if cache == "" {
		o.Paths.Cache = ""
	}
	for _, r := range roots {
		if real, err := Whereabouts(o.Home, r); err == nil {
			places = append(places, real)
			// One project's index must not be written into a different
			// project in the same scan, even if it is visited later.
			if under(strings.ToLower(real), cache) {
				o.Paths.Cache = ""
			}
		}
	}
	for {
		all, large, err := behind(ctx, o, outermost(places), items)
		if err != nil {
			return nil, err
		}
		// One conversation in a folder of projects makes one of them all. Where
		// that is too much, each is looked at by itself.
		inner := slices.DeleteFunc(slices.Clone(places), func(p string) bool { return slices.Contains(large, p) })
		if len(large) == 0 || !slices.ContainsFunc(inner, func(p string) bool {
			return slices.ContainsFunc(large, func(l string) bool { return under(strings.ToLower(l), strings.ToLower(p)) })
		}) {
			return all, nil
		}
		places = inner
	}
}

// outermost leaves out folders that lie in another one of them.
func outermost(places []string) []string {
	places = slices.Clone(places)
	slices.SortFunc(places, func(a, b string) int { return cmp.Or(cmp.Compare(len(a), len(b)), cmp.Compare(a, b)) })
	outer := []string{}
	for _, p := range places {
		if !slices.ContainsFunc(outer, func(o string) bool { return under(strings.ToLower(o), strings.ToLower(p)) }) {
			outer = append(outer, p)
		}
	}
	return outer
}

// behind looks at projects of which none lies in another. large are those with
// too many files.
func behind(ctx context.Context, o Options, roots []string, items []scan.Item) (all *Report, large []string, err error) {
	defer leftover.Caught(&err)
	look := func(ctx context.Context, items []scan.Item) (*leftover.View, error) {
		sessions, err := talks(o.Home, items)
		if err != nil {
			return nil, err
		}
		view, err := leftover.Look(ctx, roots, sessions)
		if err == nil && o.Observe != nil {
			o.Observe(view, sessions)
		}
		return view, err
	}
	view, err := look(ctx, items)
	o.Observe = nil // a later cleaning recheck cannot replace the snapshot
	if err != nil {
		return nil, nil, err // what was not read may say that something is to stay
	}
	seen := &careful{View: view, o: o, items: items, left: map[string][]string{}}
	var notes []string
	var reports []*Report
	var deaf error
	for _, root := range roots {
		// Copies are not listed either: one of them may have been promised.
		if err := seen.Deaf(root); err != nil {
			if deaf = err; !slices.Contains(notes, err.Error()) {
				notes = append(notes, err.Error())
			}
			continue
		}
		r, err := Quick(ctx, root, o, items, seen)
		if e := ctx.Err(); e != nil {
			return nil, nil, e
		}
		switch {
		case errors.Is(err, errCrowd):
			large = append(large, root)
			notes = append(notes, fmt.Sprintf("%v: %s", err, root))
		case err != nil:
			notes = append(notes, fmt.Sprintf("没能检查这个项目: %s；%v", root, err))
		default:
			if names := seen.left[root]; names != nil {
				notes = append(notes, fmt.Sprintf("有 AI 的对话没读全，只列了有另一份的: %s；用过 %s", root, strings.Join(names, "、")))
			}
			reports = append(reports, r)
		}
	}
	if deaf != nil && len(reports) == 0 {
		return nil, nil, deaf
	}
	all = Join(reports...)
	all.Warnings = append(all.Warnings, notes...)
	all.again = func(ctx context.Context) (_ Seen, err error) {
		defer leftover.Caught(&err)
		// New sessions count too, so they are looked for anew.
		now, o := scan.RunWithDiscovery(o.Home, o.Config, nil, true), o
		view, err := look(ctx, now.Items)
		if err != nil {
			return nil, err
		}
		o.Worked = Worked(now.Found)
		return &careful{View: view, o: o, items: now.Items, left: map[string][]string{}}, nil
	}
	return all, large, nil
}

// careful lists no leftovers where an agent worked that was not heard to the end.
// It may have been told to keep them. Of a copy another one stays.
type careful struct {
	*leftover.View
	o     Options
	items []scan.Item
	left  map[string][]string // the projects that lost something by it, and to whom
}

func (c *careful) Find(ctx context.Context, root string, skip func(path string) bool) ([]leftover.Leaf, error) {
	leaves, err := c.View.Find(ctx, root, skip)
	if len(leaves) > 0 {
		if names := strangers(c.o, root, c.items, c.View); len(names) > 0 {
			c.left[root], leaves = names, nil
		}
	}
	return leaves, err
}

// strangers are the agents that worked in a project and that nobody here can
// hear, or not to the end. T3 runs others, which keep what was said there.
func strangers(o Options, root string, items []scan.Item, seen *leftover.View) []string {
	out := seen.Foreign(root)
	add := func(folder string, names ...string) {
		if folder == "" || !leftover.Related(root, folder) {
			return
		}
		for _, id := range names {
			if known := func(p agent.Plugin) bool { return p.ID == id }; id != "t3" && !leftover.Hears(id) && !slices.Contains(out, id) && slices.ContainsFunc(agent.All(), known) {
				out = append(out, id)
			}
		}
	}
	for folder, names := range o.Worked {
		add(folder, names...)
	}
	for _, i := range items {
		add(i.Project.Root, i.Project.Agents...)
		if i.Kind == scan.AgentSession {
			add(i.Project.Root, i.Agent)
		}
	}
	slices.Sort(out)
	return out
}

// Worked is what the folders a scan went to say of who worked there.
func Worked(found []scan.Root) map[string][]string {
	out := map[string][]string{}
	for _, r := range found {
		out[r.Path] = r.Sources
	}
	return out
}

// ownHome are the settings that say where an agent keeps its things.
var ownHome = map[string]string{"claudecode": "CLAUDE_CONFIG_DIR", "codex": "CODEX_HOME"}

// talks lists all sessions there are: those a scan found, and the rest, such as
// those of helpers. Claude keeps these in a folder named like the session. What
// cannot be listed is an error, and so is a link, since a scan does not follow
// it. Only its folder for notes holds no sessions, wherever that is.
func talks(home string, items []scan.Item) (out []leftover.Session, err error) {
	folders := map[string]string{}
	// Claude has a folder of sessions for each project. Some share one, as only
	// the Latin letters of a path are in its name, and then it tells nothing.
	near := map[string]string{}
	home = scanned(home, items)
	for _, i := range items {
		if i.Kind == scan.AgentSession && leftover.Hears(i.Agent) {
			folders[strings.ToLower(i.Path)] = i.Project.Root
			out = append(out, leftover.Session{Path: i.Path, Agent: i.Agent, Folder: i.Project.Root})
			if i.Agent == "claudecode" && i.Project.Root != "" {
				in := strings.ToLower(filepath.Dir(i.Path))
				if root, ok := near[in]; !ok {
					near[in] = i.Project.Root
				} else if !strings.EqualFold(root, i.Project.Root) {
					near[in] = ""
				}
			}
		}
	}
	for i, s := range out {
		if s.Folder == "" {
			out[i].Near = near[strings.ToLower(filepath.Dir(s.Path))]
		}
	}
	for _, p := range agent.All() {
		if !leftover.Hears(p.ID) {
			continue
		}
		type place struct{ base, dir string }
		var places []place
		for _, r := range p.Records {
			places = append(places, place{home, r.Dir})
			// They may be told to keep them elsewhere, and a scan does not know.
			if own := os.Getenv(ownHome[p.ID]); filepath.IsAbs(own) {
				if _, dir, ok := strings.Cut(filepath.ToSlash(r.Dir), "/"); ok {
					places = append(places, place{own, dir})
				}
			}
		}
		for i, r := range places {
			dir, ok, err := plainDir(r.base, r.dir)
			if err != nil {
				return nil, err
			}
			if !ok || slices.ContainsFunc(places[:i], func(p place) bool { return strings.EqualFold(filepath.Join(p.base, p.dir), dir) }) {
				continue
			}
			err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
				switch {
				case errors.Is(err, fs.ErrNotExist): // it went meanwhile
					return nil
				case err != nil:
					return deafTo(path)
				case strings.EqualFold(d.Name(), "memory"):
					if d.IsDir() {
						return fs.SkipDir
					}
					return nil
				case !d.IsDir() && !d.Type().IsRegular():
					return deafTo(path)
				}
				low := strings.ToLower(path)
				if _, known := folders[low]; known || d.IsDir() || !strings.HasSuffix(low, ".jsonl") && !strings.HasSuffix(low, ".jsonl.zst") && !strings.HasSuffix(low, ".jsonl.zstd") {
					return nil
				}
				// A helper works where the one that sent it does.
				folder, by := "", ""
				for up := filepath.Dir(low); folder == "" && len(up) > len(dir); up = filepath.Dir(up) {
					folder = folders[up+".jsonl"]
					by = cmp.Or(by, near[up])
				}
				out = append(out, leftover.Session{Path: path, Agent: p.ID, Folder: folder, Near: by})
				return nil
			})
			if err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// scanned is home by the name the scan has for it. It may be given by another, a
// short one or that of a link, and then each session would be heard twice.
func scanned(home string, items []scan.Item) string {
	for _, name := range homes(home) {
		if slices.ContainsFunc(items, func(i scan.Item) bool {
			return i.Kind == scan.AgentSession && under(strings.ToLower(name), strings.ToLower(i.Path))
		}) {
			return name
		}
	}
	return home
}

// homes are the names the home folder has: the one it was given by and those a
// path found on the disk may begin with.
func homes(home string) []string {
	names := []string{home}
	if real, err := filepath.EvalSymlinks(home); err == nil {
		names = append(names, real)
	}
	if real, err := finalPath(home); err == nil {
		names = append(names, strings.TrimPrefix(real, `\\?\`))
	}
	return names
}

// agents says that a folder belongs to an agent, or holds one that does.
func agents(home, path string) bool {
	return slices.ContainsFunc(homes(home), func(name string) bool { return agent.Private(name, path) || agent.Holds(name, path) })
}

func deafTo(path string) error {
	return fmt.Errorf("读不出会话，什么也没有列出: %s", path)
}

// plainDir joins a folder below home, unless a link is on the way.
func plainDir(home, rel string) (string, bool, error) {
	dir := home
	for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
		dir = filepath.Join(dir, part)
		i, err := os.Lstat(dir)
		if errors.Is(err, fs.ErrNotExist) {
			return "", false, nil
		}
		if err != nil || !i.IsDir() {
			return "", false, deafTo(dir)
		}
	}
	return dir, true, nil
}
