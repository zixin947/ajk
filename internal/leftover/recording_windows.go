package leftover

import (
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// A recorder may vary multiple fields, e.g. take-{sequence:02}-{camera}.
// Match whole fields separated by the literal punctuation in the source;
// never interpret arbitrary expressions, paths or regular expressions.
var logTemplate = compile(`\bf['"]([\pL\pN_.-]*(?:\{\w+(?::0?\d+d?)?\}[-_.]){0,7}\{\w+(?::0?\d+d?)?\})([-_.][\pL\pN_-]+\.json)?['"]`)

type logName struct{ stem, suffix string }

func logNames(text string) []logName {
	var names []logName
	for _, m := range logTemplate.FindAllStringSubmatch(text, 64) {
		names = append(names, logName{strings.Clone(m[1]), strings.Clone(m[2])})
	}
	return names
}

func (l logName) matches(name string) bool {
	pattern := l.stem
	for pattern != "" {
		prefix, field, _ := strings.Cut(pattern, "{")
		var ok bool
		if name, ok = strings.CutPrefix(name, prefix); !ok {
			return false
		}
		token, rest, _ := strings.Cut(field, "}")
		_, format, numeric := strings.Cut(token, ":")
		width, _ := strconv.Atoi(strings.TrimSuffix(format, "d"))
		count := 0
		for len(name) > 0 {
			c, size := utf8.DecodeRuneInString(name)
			if !unicode.IsDigit(c) && (numeric || !unicode.IsLetter(c)) {
				break
			}
			name = name[size:]
			count++
		}
		if count < max(1, width) {
			return false
		}
		pattern = rest
	}
	return name == ""
}

func (i *scriptInfo) logSeries(stem string, check bool, side *node, eligible func(*node) bool) string {
	for _, name := range i.logNames {
		if check != (name.suffix != "") || !name.matches(stem) {
			continue
		}
		if check {
			// A validation script is not a writer. Require its separate
			// per-recording trace as well as the ordinary frame log.
			trace := side.parent.kids[stem+name.suffix]
			if trace == nil || trace.dir || trace.bytes > noteSize || !eligible(trace) ||
				trace.born < side.born-slack || trace.born > side.born+slack ||
				trace.write < side.write-slack || trace.write > side.write+slack {
				continue
			}
		}
		return name.stem + name.suffix
	}
	return ""
}

type launch struct {
	span
	launcher *node
}

type movieLink struct {
	launch
	src      *node
	evidence string
}

func wroteIn(src *node, task span, before int64) bool {
	return slices.ContainsFunc(src.said, func(m mention) bool {
		return m.voice == wrote && m.exact && m.session == task.by && m.at <= before && task.has(m.at)
	})
}

// A literal launch or a confirmed command associated with the script.
// Synthetic orders from source text and unconfirmed processes do not count.
func (s *scene) reviewRuns(src *node) []span {
	var runs []span
	add := func(r span) {
		if r.reviewTo < 0 || r.idle || r.works[copying] || r.works[fetch] || r.works[unpack] {
			return
		}
		r.to = max(r.to, r.reviewTo)
		if r.to >= r.from && r.to-r.from <= overlong && !slices.Contains(runs, r) {
			runs = append(runs, r)
		}
	}
	for _, r := range s.launches[src] {
		add(r)
	}
	for _, r := range src.orders {
		if r.reviewTo > 0 {
			add(r)
		}
	}
	return runs
}

// Script versions cannot be inferred from today's source. Keep the actual
// invocation intervals separate from weaker evidence of work in a new folder.
// Neither is an output order, nor does either extend a command to a whole turn.
func (s *scene) movieLinks(finished func(span) (span, bool), history map[*node][]launch) (map[*node][]movieLink, map[*node][]recordingTask) {
	links := map[*node][]movieLink{}
	tasks := map[*node][]recordingTask{}
	seen := map[tie]bool{}
	for _, t := range s.ties {
		src, dir := t.from, t.to
		info := s.scriptHints[src]
		if info == nil || !dir.dir || seen[t] || !s.top.holds(dir) || dir.shed() == nil {
			continue
		}
		seen[t] = true
		for _, r := range history[src] {
			links[dir] = append(links[dir], movieLink{r, src, "history"})
		}
		if !info.loggedVideo && !info.checksVideo || src.shed() == nil || src.far || src.late || library(src) {
			continue
		}
		// A computed tool argument does not prove an invocation. We can
		// still identify a task working on the recordings if it created
		// the directory, wrote the source and addressed both explicitly.
		for _, r := range s.reviewRuns(src) {
			task, ok := finished(r)
			if !ok || !task.has(dir.born) || src.born > r.from+slack || !wroteIn(src, task, r.from) {
				continue
			}
			if !slices.ContainsFunc(dir.said, func(m mention) bool {
				return m.voice == command && m.exact && m.session == r.by && task.has(m.at)
			}) {
				continue
			}
			// A later edit rules out applying today's output template to an
			// earlier run. A contemporaneous list can still identify inputs.
			key := recordingTask{src, task}
			if info.loggedVideo && !slices.Contains(tasks[dir], key) {
				tasks[dir] = append(tasks[dir], key)
			}
			if !task.has(src.write) {
				continue
			}
			if info.checksVideo && src.write <= r.from+slack {
				// A verifier can check previously made inputs. Report the
				// association only, never claim that it made those inputs.
				links[dir] = append(links[dir], movieLink{launch{r, nil}, src, "check"})
			} else if info.loggedVideo {
				links[dir] = append(links[dir], movieLink{launch{r, nil}, src, "activity"})
			}
		}
	}
	return links, tasks
}

// For retakes Windows can preserve the original creation times. Both files
// must have been born together under the same source, and both must have
// finished writing together under it. A lone later edit proves neither.
func linkedMovie(film, side *node, links []movieLink) (movieLink, bool) {
	if !synchronous(film, side) {
		return movieLink{}, false
	}
	type source struct {
		script, via *node
		by          int
		evidence    string
	}
	key := func(l movieLink) source { return source{l.src, l.launcher, l.by, l.evidence} }
	birth := map[source]bool{}
	for _, l := range links {
		if l.has(film.born) && l.has(side.born) {
			birth[key(l)] = true
		}
	}
	var hit movieLink
	for _, l := range links {
		if l.evidence == "check" {
			if film.born < film.parent.born-slack || max(film.write, side.write) > l.to+slack ||
				max(film.born, side.born) > l.to+slack || film.write > side.born+slack || side.write > side.born+slack {
				continue
			}
		} else if !birth[key(l)] || !l.has(film.write) || !l.has(side.write) {
			continue
		}
		if hit.to != 0 && key(hit) != key(l) {
			return movieLink{}, false
		}
		if l.to > hit.to {
			hit = l
		}
	}
	return hit, hit.to != 0
}

func synchronous(film, side *node) bool {
	return side.write >= film.write-slack && side.write <= film.write+slack && side.born >= film.born-slack &&
		film.write >= film.born-slack && side.write >= side.born-slack
}
