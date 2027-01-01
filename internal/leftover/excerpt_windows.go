package leftover

import (
	"encoding/json"
	"strings"
	"time"
)

// ExcerptLine projects only the conversation's visible text. Do not pass
// tool I/O, developer instructions, summaries or reasoning to the client.
func ExcerptLine(agent string, line []byte) (at time.Time, cwd, role, text string) {
	type part struct{ Type, Text string }
	var e struct {
		Type, Cwd                             string
		Timestamp                             time.Time
		Time                                  int64
		IsMeta, IsSidechain, IsCompactSummary bool
		Origin                                json.RawMessage
		Message                               struct {
			Role    string
			Content json.RawMessage
		}
		Payload struct {
			Type, Role, Cwd string
			Content         []part
		}
		Data struct {
			Source  struct{ Kind string }
			Content []dshPart
			Message struct{ Content []dshPart }
		}
	}
	if json.Unmarshal(line, &e) != nil {
		return
	}
	at, cwd = e.Timestamp, e.Cwd
	var parts []part
	switch agent {
	case "claudecode":
		if e.IsMeta || e.IsSidechain || e.IsCompactSummary || !human(e.Origin) || e.Type != e.Message.Role {
			return
		}
		role = e.Type
		if json.Unmarshal(e.Message.Content, &text) != nil && json.Unmarshal(e.Message.Content, &parts) != nil {
			return at, cwd, "", ""
		}
	case "codex":
		if e.Type == "session_meta" || e.Type == "turn_context" {
			cwd = e.Payload.Cwd
		}
		if e.Type != "response_item" || e.Payload.Type != "message" {
			return
		}
		role, parts = e.Payload.Role, e.Payload.Content
	case "dsh":
		at = time.UnixMilli(e.Time)
		switch e.Type {
		case "user/message":
			if e.Data.Source.Kind != "user" && e.Data.Source.Kind != "goal" {
				return
			}
			role = "user"
			text, _ = dshText(e.Data.Content)
			if e.Data.Source.Kind == "goal" {
				text = aim(text)
			}
		case "assistant/message":
			role = "assistant"
			text, _ = dshText(e.Data.Message.Content)
		}
	}
	if role != "user" && role != "assistant" {
		return at, cwd, "", ""
	}
	var b strings.Builder
	b.WriteString(text)
	for _, p := range parts {
		if p.Type == "text" || p.Type == "input_text" || p.Type == "output_text" {
			b.WriteString(p.Text)
			b.WriteByte('\n')
		}
	}
	text = b.String()
	if role == "user" {
		text = typed(text)
	}
	return at, cwd, role, strings.TrimSpace(text)
}
