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
// roots lead to it.
func Behind(ctx context.Context, o Options, roots []string, items []scan.Item) (*Report, error) {
	places := []string{}
	for _, r := range roots {
		real, err := scan.ValidateRoot(o.Home, r)
		if err == nil && !agent.Holds(o.Home, real) && !agent.Private(o.Home, real) {
			places = append(places, long(real))
		}
	}
	slices.SortFunc(places, func(a, b string) int { return cmp.Or(cmp.Compare(len(a), len(b)), cmp.Compare(a, b)) })
	outer := []string{}
	for _, p := range places {
		if !slices.ContainsFunc(outer, func(o string) bool { return under(strings.ToLower(o), strings.ToLower(p)) }) {
			outer = append(outer, p)
		}
	}
	look := func(ctx context.Context, items []scan.Item) (*leftover.View, error) {
		sessions, err := talks(o.Home, items)
		if err != nil {
			return nil, err
		}
		view, err := leftover.Look(ctx, outer, sessions)
		if err == nil && view.Deaf() > 0 {
			err = fmt.Errorf("有 %d 个会话读不出来", view.Deaf())
		}
		return view, err
	}
	seen, err := look(ctx, items)
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	if err != nil {
		// What was not read may say that something is to stay.
		all := Join()
		all.Warnings = append(all.Warnings, err.Error()+"，这次什么也没有列出")
		return all, nil
	}
	var notes []string
	var reports []*Report
	for _, root := range outer {
		r, err := Quick(ctx, root, o, items, seen)
		if e := ctx.Err(); e != nil {
			return nil, e
		}
		if err != nil {
			notes = append(notes, fmt.Sprintf("%s: %v", root, err))
			continue
		}
		reports = append(reports, r)
	}
	all := Join(reports...)
	all.Warnings = append(all.Warnings, notes...)
	all.again = func(ctx context.Context) (Seen, error) {
		// New sessions count too, so they are looked for anew.
		return look(ctx, scan.RunWithDiscovery(o.Home, o.Config, nil, true).Items)
	}
	return all, nil
}

// ownHome are the settings that say where an agent keeps its things.
var ownHome = map[string]string{"claudecode": "CLAUDE_CONFIG_DIR", "codex": "CODEX_HOME"}

// talks lists all sessions there are: those a scan found, and the rest, such as
// those of helpers. Claude keeps these in a folder named like the session. What
// cannot be listed is an error, and so is a link, since a scan does not follow
// it.
func talks(home string, items []scan.Item) (out []leftover.Session, err error) {
	folders := map[string]string{}
	home = scanned(home, items)
	for _, i := range items {
		if i.Kind == scan.AgentSession && (i.Agent == "codex" || i.Agent == "claudecode") {
			folders[strings.ToLower(i.Path)] = i.Project.Root
			out = append(out, leftover.Session{Path: i.Path, Agent: i.Agent, Folder: i.Project.Root})
		}
	}
	for _, p := range agent.All() {
		if p.ID != "codex" && p.ID != "claudecode" {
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
				return nil, errDeaf
			}
			if !ok || slices.ContainsFunc(places[:i], func(p place) bool { return strings.EqualFold(filepath.Join(p.base, p.dir), dir) }) {
				continue
			}
			err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
				switch {
				case errors.Is(err, fs.ErrNotExist): // it went meanwhile
					return nil
				case err != nil:
					return err
				case !d.IsDir() && !d.Type().IsRegular():
					return errDeaf
				}
				low := strings.ToLower(path)
				if _, known := folders[low]; known || d.IsDir() || !strings.HasSuffix(low, ".jsonl") && !strings.HasSuffix(low, ".jsonl.zst") {
					return nil
				}
				// A helper works where the one that sent it does.
				folder := ""
				for up := filepath.Dir(low); folder == "" && len(up) > len(dir); up = filepath.Dir(up) {
					folder = folders[up+".jsonl"]
				}
				out = append(out, leftover.Session{Path: path, Agent: p.ID, Folder: folder})
				return nil
			})
			if err != nil {
				return nil, errDeaf
			}
		}
	}
	return out, nil
}

// scanned is home by the name the scan has for it. It may be given by another, a
// short one or that of a link, and then each session would be heard twice.
func scanned(home string, items []scan.Item) string {
	names := []string{home}
	if real, err := filepath.EvalSymlinks(home); err == nil {
		names = append(names, real)
	}
	if real, err := finalPath(home); err == nil {
		names = append(names, strings.TrimPrefix(real, `\\?\`))
	}
	for _, name := range names {
		if slices.ContainsFunc(items, func(i scan.Item) bool {
			return i.Kind == scan.AgentSession && under(strings.ToLower(name), strings.ToLower(i.Path))
		}) {
			return name
		}
	}
	return home
}

var errDeaf = errors.New("有些会话文件夹读不出来")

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
			return "", false, errDeaf
		}
	}
	return dir, true, nil
}
