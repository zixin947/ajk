package leftover

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
)

// A launcher can return before it finishes. Never give it credit for a
// subsequent sleep or an unrelated process. Only read the tool envelope.
func (h *hearer) processResult(call string, output json.RawMessage, failed bool) {
	idx, known := h.open[call]
	if !known || h.polls[call] == 0 && !bytes.Contains(output, []byte("Process running with session ID ")) {
		return
	}
	var text string
	if json.Unmarshal(output, &text) != nil {
		return
	}
	running, done := 0, false
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if line == "Output:" {
			break
		}
		if id, ok := strings.CutPrefix(line, "Process running with session ID "); ok {
			running, _ = strconv.Atoi(id)
		}
		if line == "Process exited with code 0" || line == "Exit code: 0" {
			done = true
		}
	}
	if id, ok := h.polls[call]; ok {
		delete(h.polls, call)
		orig, ok := h.pending[id]
		if !ok || !failed && running == id {
			return
		}
		delete(h.pending, id)
		if !failed && done && running == 0 && orig >= 0 {
			r := &h.t.runs[orig]
			if h.now >= r.from && h.now-r.from <= overlong {
				r.reviewTo = h.now
			}
		}
		return
	}
	if !failed && !h.t.runs[idx].wait && running > 0 {
		h.t.runs[idx].reviewTo = -1
		if h.pending == nil {
			h.pending = map[int]int{}
		}
		if _, exists := h.pending[running]; exists {
			idx = -1
		}
		h.pending[running] = idx
	}
}
