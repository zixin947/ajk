package leftover

import (
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Whether they are ticked for the user goes by days on which the user spoke with
// an agent and nobody used them. A few days away from the computer count for
// nothing. A project nobody came back to has no such days, and goes by the calendar.
const (
	settled   = 3       // days of work on the project
	forgotten = 7 * day // or without any
)

// calm is how long nobody has used the takes of a film.
type calm struct {
	since  int64 // when they were used last, or the user last asked for more of the film
	days   int   // on which the user worked on the project after that
	enough bool  // to tick them
	undone bool  // no film came of them, and the project was dropped
}

// rested counts the days of work on the project after since, and says whether
// that is enough. It is as well when nobody came back to the project.
func (s *scene) rested(n *node, c cut, since, now int64) (days int, enough bool) {
	days = s.days(n, c, since, now)
	return days, days >= settled || dropped(max(since, s.worked(n, c, now)), now)
}

// dropped says that nobody came back to a project after since.
func dropped(since, now int64) bool { return now-since >= forgotten }

func date(at int64) string { return time.Unix(at, 0).Format(time.DateOnly) }

// days counts those after since on which the user said something to an agent that
// made the film, or to any that works where n is: a new conversation is often
// opened for the same project. The day it was used on does not count.
func (s *scene) days(n *node, c cut, since, now int64) int {
	seen := map[string]bool{}
	s.working(n, c, now, func(at int64) {
		if d := date(at); d > date(since) {
			seen[d] = true
		}
	})
	return len(seen)
}

// worked is when the user was last there.
func (s *scene) worked(n *node, c cut, now int64) (last int64) {
	s.working(n, c, now, func(at int64) { last = max(last, at) })
	return last
}

// working lists when the user said something to one of these agents.
func (s *scene) working(n *node, c cut, now int64, found func(at int64)) {
	path := s.low + strings.ToLower(filepath.ToSlash(n.path())) + "/"
	for _, w := range s.words {
		home := s.homes[w.by]
		if w.there && w.from <= now && (c.makers[w.by] || strings.HasPrefix(home, s.low) && (strings.HasPrefix(path, home) || strings.HasPrefix(home, path))) {
			found(w.from)
		}
	}
}

// through is when an agent of the project last ran a script that names n, or
// what is in it, or that goes through a folder it is in, or wrote in one. It may
// have been started by another one. It need not have used n.
func (s *scene) through(n *node) (at int64) {
	for k := range s.scripts(n) {
		for _, m := range k.said {
			if m.at > at && s.homes[m.session] != "" && !s.tidy(m.session, m.at) && (m.voice == wrote || m.voice == command &&
				slices.ContainsFunc(s.runs, func(r span) bool { return r.by == m.session && r.from == m.at && !r.idle })) {
				at = m.at
			}
		}
	}
	return at
}

// tidy says that the user wanted room on the disk at the time.
func (s *scene) tidy(by int, at int64) bool {
	return slices.ContainsFunc(s.words, func(w remark) bool { return w.tidies && w.by == by && w.has(at) })
}

// made says that a command made a film then, or copied something.
func (s *scene) made(by int, at int64) bool {
	return slices.ContainsFunc(s.runs, func(r span) bool { return r.by == by && r.from == at && (r.works[render] || r.works[copying]) })
}
