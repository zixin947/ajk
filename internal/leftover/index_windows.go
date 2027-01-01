package leftover

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"path/filepath"
	"slices"
	"strings"
)

// A detached capture can outlive the shell call. Its index is a different,
// weaker kind of evidence: the same completed task wrote a script with a
// frame template and a named JSON writer, then produced that list on disk.
// Never extend a command's execution interval to cover the task.
type indexEntry struct {
	script, index *node
	task          span
}

var concatInput = compile(`['"]-f['"]\s*,\s*['"]concat['"]\s*,\s*(?:['"]-safe['"]\s*,\s*['"][01]['"]\s*,\s*)?['"]-i['"]\s*,\s*str\((\w+)\)`)
var listAssignment = compile(`\b(\w+)\s*=\s*(\w+)\s*/\s*['"]([\pL\pN_.-]+\.(?:txt|ffconcat))['"]`)
var localDir = compile(`(?m)^(\w+)[ \t]*=[ \t]*path\(__file__\)(?:\.resolve\(\))?\.parent(?:[ \t]*/[ \t]*['"]([\pL\pN_-]+)['"])?[ \t]*\r?$`)
var localImport = compile(`(?m)^from[ \t]+(\w+)[ \t]+import[ \t]+([\w, \t]+)\r?$`)

func (i *scriptInfo) readConcat(text string) {
	input := concatInput.FindAllStringSubmatch(text, 2)
	if len(input) != 1 || !strings.Contains(text, input[0][1]+".write_text(") {
		return
	}
	for _, m := range listAssignment.FindAllStringSubmatch(text, 64) {
		if m[1] == input[0][1] {
			if i.concat != "" {
				i.concat = ""
				return
			}
			i.concatDir, i.concat = strings.Clone(m[2]), strings.Clone(m[3])
		}
	}
	for _, m := range localImport.FindAllStringSubmatch(text, 64) {
		if slices.Contains(strings.Fields(strings.ReplaceAll(m[2], ",", " ")), i.concatDir) {
			if i.concatModule != "" {
				i.concat = ""
				return
			}
			i.concatModule = m[1] + ".py"
		}
	}
}

// A concat list alone names inputs, not outputs. The agent must have written
// a renderer with a matching template. Only new clips from the confirmed
// command interval, finished before its new list, can be intermediate parts.
func (s *scene) concatParts(ctx context.Context, finished func(span) (span, bool), eligible func(*node) bool) map[*node]indexEntry {
	out := map[*node]indexEntry{}
	budget := int64(noteRoom)
	lists := map[tie]*node{}
	for _, t := range s.ties {
		info := s.scriptHints[t.from]
		if info != nil && info.concat != "" && info.concatModule == "" && strings.EqualFold(t.to.name, info.concat) {
			lists[t] = nil
		}
	}
	// Resolve one explicit sibling import of a script-relative directory.
	// Do not search the tree for other lists with the same basename.
	for src, info := range s.scriptHints {
		if info.concat == "" || info.concatModule == "" {
			continue
		}
		helper := src.parent.kids[info.concatModule]
		if next := s.scriptHints[helper]; next != nil {
			child := next.localDirs[info.concatDir]
			dir := src.parent
			if child != "." {
				dir = dir.kids[child]
			}
			if dir != nil {
				lists[tie{src, dir.kids[info.concat]}] = helper
			}
		}
	}
	for t, helper := range lists {
		src, index := t.from, t.to
		info := s.scriptHints[src]
		if index == nil || index.dir || !s.top.holds(index) || index.shed() == nil || index.bytes > noteSize || index.bytes > budget ||
			index.write > index.born+slack || !eligible(index) || ctx.Err() != nil {
			continue
		}
		for _, r := range s.reviewRuns(src) {
			task, ok := finished(r)
			if !ok || !task.has(src.born) || src.write > r.from+slack || !r.has(index.born) || !r.has(index.write) ||
				!wroteIn(src, task, r.from) || index.bytes > budget || helper != nil && max(helper.born, helper.write) > r.from+slack {
				continue
			}
			budget -= index.bytes
			f, err := s.open(index)
			if err != nil {
				continue
			}
			b, err := io.ReadAll(io.LimitReader(f, index.bytes+1))
			f.Close()
			if err != nil || int64(len(b)) != index.bytes {
				continue
			}
			for line := range strings.Lines(string(b)) {
				name, ok := strings.CutPrefix(strings.TrimSpace(line), "file '")
				if !ok || !strings.HasSuffix(name, "'") || strings.ContainsAny(name, `/\:`) {
					continue
				}
				name = strings.ToLower(strings.TrimSuffix(name, "'"))
				n := index.parent.kids[name]
				if n == nil || n.dir || !slices.Contains([]string{".mp4", ".mov", ".webm", ".mkv", ".avi", ".m4v"}, filepath.Ext(name)) ||
					!info.matches(name) || !r.has(n.born) || !r.has(n.write) || max(n.born, n.write) > index.born+slack {
					continue
				}
				hit := indexEntry{src, index, r}
				if old, ok := out[n]; ok && old != hit {
					hit.script = nil
				}
				out[n] = hit
			}
		}
	}
	return out
}

func (s *scene) indexedFrames(ctx context.Context, finished func(span) (span, bool)) map[*node]indexEntry {
	out := map[*node]indexEntry{}
	seen := map[tie]bool{}
	budget := int64(noteRoom)
	for _, t := range s.ties {
		info := s.scriptHints[t.from]
		if info == nil || info.index == "" || !t.to.dir || seen[t] || !s.top.holds(t.to) || t.to.shed() == nil {
			continue
		}
		seen[t] = true
		src, index := t.from, t.to.kids[info.index]
		if index == nil || index.dir || index.far || index.bytes <= 0 || index.bytes > noteSize || index.bytes > budget ||
			index.alien != 0 || index.stays(true) || index.write > index.born+slack || ctx.Err() != nil {
			continue
		}
		var task span
		for _, m := range src.said {
			if m.voice != wrote || !m.exact || m.at > index.born {
				continue
			}
			candidate, ok := finished(span{by: m.session, from: m.at, to: index.write})
			if !ok || !candidate.has(src.born) || src.write > index.born+slack {
				continue
			}
			for _, r := range src.orders {
				if r.by == m.session && r.from > m.at && r.from >= src.write-slack && r.from <= index.born && !r.failed && !r.wait && r.reviewTo >= 0 {
					task = candidate
					task.from = r.from
					break
				}
			}
		}
		if task.to == 0 {
			continue
		}
		budget -= index.bytes
		f, err := s.open(index)
		if err != nil {
			continue
		}
		b, err := io.ReadAll(io.LimitReader(f, index.bytes+1))
		f.Close()
		if err != nil || int64(len(b)) != index.bytes || !json.Valid(b) {
			continue
		}
		d := json.NewDecoder(bytes.NewReader(b))
		for {
			token, err := d.Token()
			if err != nil {
				break
			}
			text, ok := token.(string)
			if !ok || len(text) > nameLimit {
				continue
			}
			name := strings.ToLower(text)
			n := t.to.kids[name]
			if n == nil || n.dir || kindOf(name) != picture || !info.matches(name) || n.born < src.write-slack ||
				n.write > index.born+slack || n.born > index.born+slack || !task.has(n.born) || !task.has(n.write) {
				continue
			}
			hit := indexEntry{src, index, task}
			if old, ok := out[n]; ok && old != hit {
				hit.script = nil
			}
			out[n] = hit
		}
	}
	return out
}
