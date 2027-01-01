package leftover

import "testing"

func TestExcerptSharesOnlyVisibleMessages(t *testing.T) {
	for _, c := range []struct{ agent, line, want string }{
		{"codex", `{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"<environment_context>omit</environment_context>\n请交付成片"}]}}`, "请交付成片"},
		{"codex", `{"type":"response_item","payload":{"type":"message","role":"developer","content":[{"type":"input_text","text":"omit"}]}}`, ""},
		{"codex", `{"type":"response_item","payload":{"type":"reasoning","role":"assistant","content":[{"type":"text","text":"omit"}]}}`, ""},
		{"claudecode", `{"type":"assistant","message":{"role":"assistant","content":[{"type":"thinking","text":"omit"},{"type":"text","text":"已交付"},{"type":"tool_use","text":"omit"}]}}`, "已交付"},
		{"claudecode", `{"type":"user","message":{"role":"user","content":[{"type":"tool_result","content":"omit"}]}}`, ""},
		{"claudecode", `{"type":"user","isCompactSummary":true,"message":{"role":"user","content":"omit"}}`, ""},
		{"dsh", `{"type":"user/message","data":{"source":{"kind":"goal"},"content":[{"type":"text","text":"Objective: 演示视频\nomit"}]}}`, "演示视频"},
		{"dsh", `{"type":"user/message","data":{"source":{"kind":"agent-message"},"content":[{"type":"text","text":"omit"}]}}`, ""},
	} {
		if _, _, _, got := ExcerptLine(c.agent, []byte(c.line)); got != c.want {
			t.Errorf("%s: got %q want %q", c.agent, got, c.want)
		}
	}
}
