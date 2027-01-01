package leftover

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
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
