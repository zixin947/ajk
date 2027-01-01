package leftover

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// A later analysis may be the first command to name a trace. In that case
// require a separate, completed task working in its exact output directory
// at creation. Neither the reader nor that task is credited as the writer.
func (s *scene) logTask(n *node, finished func(span) (span, bool)) span {
	if n.write < n.born-slack {
		return span{}
	}
	later := false
	for _, a := range s.touches[n] {
		t, ok := a.confirmed(finished)
		if !ok {
			continue
		}
		if t.has(n.born) && t.has(n.write) {
			return t
		}
		if a.from >= n.write && a.from-n.write <= day {
			later = true
		}
	}
	if later && n.parent != s.top {
		for _, a := range s.touches[n.parent] {
			t, ok := a.confirmed(finished)
			a.to = max(a.to, a.reviewTo)
			if ok && a.has(n.born) && t.has(n.write) {
				return t
			}
		}
	}
	return span{}
}

func (s *scene) sample(n *node, limit int, room *int) []byte {
	size := int(min(n.bytes, int64(limit)))
	if size <= 0 || *room < size {
		return nil
	}
	*room -= size
	f, err := s.open(n)
	if err != nil {
		return nil
	}
	defer f.Close()
	b := make([]byte, size)
	if _, err := io.ReadFull(f, b); err != nil {
		return nil
	}
	return b
}

// Check only a bounded prefix. No recorded values, rows or column names
// escape into a report. Ignore an incomplete final line at the read limit.
func (s *scene) traceSample(n *node, room *int) bool {
	b := s.sample(n, 64<<10, room)
	if int64(len(b)) < n.bytes {
		b = b[:bytes.LastIndexByte(b, '\n')+1]
	}
	b = bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))
	if len(b) == 0 || !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
		return false
	}
	ext := strings.ToLower(filepath.Ext(n.name))
	if ext == ".csv" || ext == ".tsv" {
		r := csv.NewReader(bytes.NewReader(b))
		if ext == ".tsv" {
			r.Comma = '\t'
		}
		header, err := r.Read()
		if err != nil || !traceFields(header) {
			return false
		}
		for range 3 {
			if _, err := r.Read(); err != nil {
				return false
			}
		}
		return true
	}
	records := 0
	for line := range bytes.Lines(b) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}
		if ext == ".log" && line[0] != '{' {
			if !logLine(string(line)) {
				return false
			}
		} else {
			var object map[string]json.RawMessage
			if json.Unmarshal(line, &object) != nil {
				return false
			}
			fields := make([]string, 0, len(object))
			for k := range object {
				fields = append(fields, k)
			}
			if !traceFields(fields) {
				return false
			}
		}
		records++
		if records == 3 {
			return true
		}
	}
	return false
}

// A generic table with an ID or a date is not a log. Look for independent
// ordering and event fields, or frame numbers paired with a clock.
func traceFields(fields []string) bool {
	var clock, sequence, event bool
	for _, key := range fields {
		k := strings.ToLower(strings.TrimSpace(key))
		switch k {
		case "timestamp", "ts", "time", "time_ms", "time_s", "elapsed_ms", "elapsed", "datetime", "时间戳":
			clock = true
		case "seq", "sequence", "frame", "frame_id", "frame_index", "step", "序号", "帧号":
			sequence = true
		case "event", "event_type", "level", "severity", "method", "message", "phase", "duration_ms", "action", "事件", "级别":
			event = true
		default:
			clock = clock || strings.HasSuffix(k, "_time_s") || strings.HasSuffix(k, "_time_ms")
		}
	}
	return (clock || sequence) && event || clock && sequence
}

func logLine(line string) bool {
	if len(line) < 24 {
		return false
	}
	stamp := strings.Replace(line[:19], "T", " ", 1)
	if _, err := time.Parse("2006-01-02 15:04:05", stamp); err != nil {
		return false
	}
	parts := strings.Fields(line[19:])
	for _, part := range parts[:min(2, len(parts))] {
		switch strings.Trim(strings.ToUpper(part), "[]:") {
		case "DEBUG", "INFO", "WARN", "WARNING", "ERROR", "TRACE":
			return true
		}
		if _, err := strconv.Atoi(strings.Trim(part, ".,Z")); err != nil && part != "Z" {
			break
		}
	}
	return false
}
