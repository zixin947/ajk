package leftover

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
)

// A wrapper may compute its arguments. It can confirm a task-level activity
// interval, but it can't establish which script was executed. Only the
// literal command parser can do that. Never associate a multi-call result.
var wrappedPoll = compile(`^\s*text\(\s*await\s+tools\.write_stdin\(\s*\{\s*session_id\s*:\s*(\d+)\s*(?:,\s*\w+\s*:\s*(?:\d+|""|''))*\s*,?\s*\}\s*\)\s*\)\s*;?\s*$`)

func (h *hearer) watchWrapper(call, input string) {
	if len(input) > 2<<20 {
		return
	}
	if len(h.pending) > 0 && strings.Count(input, "session_id") == 1 {
		if m := wrappedPoll.FindStringSubmatch(input); m != nil {
			if id, err := strconv.Atoi(m[1]); err == nil && id > 0 {
				if h.polls == nil {
					h.polls = map[string]int{}
				}
				h.polls[call] = id
			}
		}
	}
	if h.polls[call] > 0 || strings.Count(input, "tools.exec_command(") == 1 && !strings.Contains(input, "tools.write_stdin(") {
		if h.wrapped == nil {
			h.wrapped = map[string]bool{}
		}
		h.wrapped[call] = true
	}
}

func wrappedResult(raw json.RawMessage) (running int, done bool) {
	var parts []struct{ Type, Text string }
	if len(raw) > 2<<20 || json.Unmarshal(raw, &parts) != nil {
		return 0, false
	}
	for _, part := range parts {
		var result struct {
			ID      string `json:"chunk_id"`
			Session int    `json:"session_id"`
			Exit    *int   `json:"exit_code"`
			Output  *string
		}
		if part.Type != "input_text" || !strings.HasPrefix(part.Text, "{") || json.Unmarshal([]byte(part.Text), &result) != nil || result.ID == "" || result.Output == nil {
			continue
		}
		if running != 0 || done || result.Session > 0 && result.Exit != nil {
			return 0, false
		}
		if result.Exit != nil {
			if *result.Exit != 0 {
				return 0, false
			}
			done = true
		} else if result.Session > 0 {
			running = result.Session
		} else {
			return 0, false
		}
	}
	return running, done
}

// A launcher can return before it finishes. Never give it credit for a
// subsequent sleep or an unrelated process. Only read the tool envelope.
func (h *hearer) processResult(call string, output json.RawMessage, failed bool) {
	idx, known := h.open[call]
	wrapped := h.wrapped[call]
	delete(h.wrapped, call)
	if !known || !wrapped && h.polls[call] == 0 && !bytes.Contains(output, []byte("Process running with session ID ")) {
		return
	}
	running, done := 0, false
	if wrapped && len(output) > 0 && output[0] == '[' {
		running, done = wrappedResult(output)
		h.t.runs[idx].reviewTo = -1
		if done && !failed && h.polls[call] == 0 {
			h.t.runs[idx].reviewTo = h.now
		}
	} else {
		running, done = processHeader(output)
		if wrapped && done && !failed && running == 0 && h.polls[call] == 0 {
			h.t.runs[idx].reviewTo = h.now
		}
	}
	h.processEnd(call, idx, running, done, failed)
}

func processHeader(output json.RawMessage) (running int, done bool) {
	var text string
	if json.Unmarshal(output, &text) != nil {
		return 0, false
	}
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
	return running, done
}

func (h *hearer) processEnd(call string, idx, running int, done, failed bool) {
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
