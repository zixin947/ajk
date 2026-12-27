package leftover

import (
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Nobody can get them back, so only the user ticks them, one by one. What is said of
// them goes by how long nobody used them or spoke of them. That the user goes on
// working on the project, or talking to the same agent about something else, is no
// use of them.
const (
	settled   = 3       // days on which the user worked on the project without them
	untouched = 7 * day // or a week by the calendar, whatever the user did
)

// calm is how long nobody has used the takes of a film.
type calm struct {
	since  int64  // when they were used last, or the user last asked for more of the film
	days   int    // on which the user worked on the project after that
	enough bool   // for them to go
	undone bool   // no film came of them, or not the last one
	why    string // the sign that says why it is not enough, whatever the days say
}

// rested counts the days of work on the project after since, when they were used
// last, and says whether they were left alone for long enough.
func (s *scene) rested(n *node, c cut, since, now int64) (days int, enough bool) {
	days = s.days(n, c, since, now)
	return days, days >= settled || now-since >= untouched
}

func date(at int64) string { return time.Unix(at, 0).Format(time.DateOnly) }

// days counts those after since on which the user said something to an agent that
// made the film, or to any that works where n is: a new conversation is often
// opened for the same project. The day it was used on does not count.
func (s *scene) days(n *node, c cut, since, now int64) int {
	path, seen := s.low+strings.ToLower(filepath.ToSlash(n.path()))+"/", map[string]bool{}
	for _, w := range s.words {
		home, d := s.homes[w.by], date(w.from)
		if w.there && w.from <= now && d > date(since) && (c.makers[w.by] || strings.HasPrefix(home, s.low) && (strings.HasPrefix(path, home) || strings.HasPrefix(home, path))) {
			seen[d] = true
		}
	}
	return len(seen)
}

// through is when an agent of the project last ran a script that names n, or
// what is in it, or that goes through a folder it is in, or wrote in one. It may
// have been started by another one. It need not have used n.
func (s *scene) through(c cut) (at int64) {
	for k := range c.scripts {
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

// glanced says that a command only looked at what is there.
func (s *scene) glanced(by int, at int64) bool {
	return slices.ContainsFunc(s.runs, func(r span) bool { return r.by == by && r.from == at && r.idle })
}

// made says that a command made a film then, or copied something.
func (s *scene) made(by int, at int64) bool {
	return slices.ContainsFunc(s.runs, func(r span) bool { return r.by == by && r.from == at && (r.works[render] || r.works[copying]) })
}
