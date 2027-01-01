package leftover

import (
	"context"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

// A list describes inputs, not the command that made them. A new working
// directory can be tied to a task that wrote a recorder and worked with it.
// For an existing directory require two independently identified recordings
// in this very list, from the same recorder and completed task.
type recordingTask struct {
	src  *node
	task span
}

// Accept only a complete local list. Unsupported directives, broken paths
// and repeated clips cannot supply additional evidence for a batch.
func (s *scene) localInputs(index *node) []*node {
	f, err := s.open(index)
	if err != nil {
		return nil
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, index.bytes+1))
	if err != nil || int64(len(b)) != index.bytes || !utf8.Valid(b) {
		return nil
	}
	var clips []*node
	seen := map[*node]bool{}
	for line := range strings.Lines(strings.TrimPrefix(string(b), "\uFEFF")) {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		name, ok := strings.CutPrefix(line, "file '")
		if !ok || !strings.HasSuffix(name, "'") {
			return nil
		}
		name = strings.ToLower(strings.TrimSuffix(name, "'"))
		if strings.ContainsAny(name, "'/\\:\r\n\x00") || !slices.Contains([]string{".mp4", ".mov", ".m4v"}, filepath.Ext(name)) {
			return nil
		}
		n := index.parent.kids[name]
		if n == nil || n.dir || seen[n] || len(clips) >= 4096 {
			return nil
		}
		seen[n] = true
		clips = append(clips, n)
	}
	return clips
}

// Examine only numbered lists alongside a known recorder's outputs, after
// stronger evidence has had first use of the movie budget. No time interval
// is extended and no list is treated as an output order.
func (s *scene) listedInputs(ctx context.Context, tasks map[*node][]recordingTask, anchors map[*node]recordingTask,
	eligible func(*node) bool, budget *movieBudget) map[*node]indexEntry {
	for n := range anchors {
		if _, ok := tasks[n.parent]; !ok {
			tasks[n.parent] = nil
		}
	}
	out := map[*node]indexEntry{}
	left, room := 1024, int64(noteRoom)
	for dir, fresh := range tasks {
		for low, index := range dir.kids {
			if ctx.Err() != nil || left == 0 || budget.files == 0 {
				return out
			}
			ext := filepath.Ext(low)
			id := strings.TrimSuffix(low, ext)
			if index.dir || (ext != ".txt" && ext != ".ffconcat") || !strings.ContainsAny(id, "0123456789") ||
				index.bytes > noteSize || index.bytes > room || index.write < index.born-slack || !eligible(index) {
				continue
			}
			left--
			room -= index.bytes
			clips := s.localInputs(index)
			if len(clips) < 2 {
				continue
			}
			verified := map[*node]*node{}
			counts := map[recordingTask]int{}
			for _, n := range clips {
				if ctx.Err() != nil {
					return nil
				}
				name := strings.ToLower(n.name)
				stem := strings.TrimSuffix(name, filepath.Ext(name))
				tail, ok := strings.CutPrefix(stem, id)
				side := dir.kids[stem+".json"]
				if !ok || len(tail) < 2 || !strings.ContainsRune("-_.", rune(tail[0])) || side == nil || side.dir ||
					n.born < dir.born-slack || !synchronous(n, side) || max(n.write, side.write) > index.write+slack ||
					!eligible(n) || !eligible(side) || !budget.agrees(s, n, side) {
					continue
				}
				verified[n] = side
				if a, ok := anchors[n]; ok {
					counts[a]++
				}
			}
			match := func(a recordingTask, newDir bool) {
				task := a.task
				if !task.has(index.born) || !task.has(index.write) {
					return
				}
				for n, side := range verified {
					if !task.has(n.write) || !task.has(side.write) || newDir && (!task.has(n.born) || !task.has(side.born)) {
						continue
					}
					hit := indexEntry{a.src, index, task}
					if prev, exists := out[n]; exists && prev != hit {
						hit.script = nil
					}
					out[n] = hit
				}
			}
			for _, a := range fresh {
				match(a, true)
			}
			for a, count := range counts {
				if count >= 2 {
					match(a, false)
				}
			}
		}
	}
	return out
}
