package scan

import (
	"encoding/json"
	"testing"
)

func TestWrappedPatch(t *testing.T) {
	for _, q := range []string{"'", "\"", "\x60"} {
		var e evidence
		e.Payload.Type = "custom_tool_call"
		e.Payload.Name = "exec"
		e.Payload.Input = "await tools.apply_patch(" + q + "*** Begin Patch\\n*** Add File: kept.ts\\n*** End Patch" + q + ")"
		b, _ := json.Marshal(e)
		json.Unmarshal(b, &e)
		if got := e.writes("codex"); len(got) != 1 || got[0] != "kept.ts" {
			t.Error("missing patch", q)
		}
	}
}

func TestPatchHeaders(t *testing.T) {
	var e evidence
	e.Payload.Type = "custom_tool_call"
	e.Payload.Name = "exec"
	e.Payload.Input = "tools.apply_patch('*** Add File: keep.ts\\n' + body); tools.apply_patch(\x60*** Add File: ${unknown}\\n\x60)"
	if v := e.writes("codex"); len(v) != 1 || v[0] != "keep.ts" {
		t.Fatal(v)
	}
}
