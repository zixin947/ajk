package leftover

import (
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// dshFormat is the one sessions of DeepSeek Harness are known in. Another may
// call things by other names, and then nothing would be heard, and nobody told.
const dshFormat = 4

// errForeign is a session in a format nobody here knows.
var errForeign = errors.New("unknown format")

// aim is the goal in what a round of one starts with. The rest are orders for the
// agent, the same each time.
func aim(text string) string {
	for _, line := range strings.Split(text, "\n") {
		if goal, ok := strings.CutPrefix(line, "Objective: "); ok {
			_ = json.Unmarshal([]byte(goal), &goal)
			return goal
		}
	}
	return text
}

type dshPart struct{ Type, Text string }

func dshText(parts []dshPart) (text string, picture bool) {
	var b strings.Builder
	for _, p := range parts {
		if p.Type == "text" {
			b.WriteString(p.Text)
			b.WriteByte('\n')
		}
		picture = picture || p.Type == "image"
	}
	return b.String(), picture
}

// dsh hears a line of DeepSeek Harness.
func (h *hearer) dsh(line []byte) bool {
	var e struct {
		Type    string
		Time    int64
		Cwd     string
		Origin  string
		Version int
		Data    struct {
			ID        string
			Name      string
			CallID    string
			SubCallID string
			IsError   bool
			Outcome   string
			Reason    json.RawMessage
			Arguments json.RawMessage
			Content   []dshPart
			Source    struct{ Kind string }
			Message   struct {
				Content    []dshPart
				ToolCallID string
				IsError    bool
			}
		}
	}
	if !read(line, &e) {
		return false
	}
	if e.Time > 0 {
		h.stamp(time.UnixMilli(e.Time))
	}
	d := e.Data
	switch e.Type {
	case "session":
		if e.Cwd != "" {
			h.cwd = e.Cwd
		}
		if e.Version != dshFormat {
			h.t.err = errForeign
			return true
		}
		h.person = h.person && e.Origin != "subagent"
	case "turn/start":
		h.begin()
	case "turn/end":
		if h.presents != "" {
			h.last, h.lastAt, h.presents = h.last+"\n"+h.presents, h.now, ""
		}
		h.handOver()
		var reason struct{ Kind string }
		if json.Unmarshal(d.Reason, &reason) == nil && reason.Kind == "completed" {
			h.complete()
		} else {
			h.end(h.now)
		}
	case "user/message":
		h.dshUser(d.Source.Kind, d.Content)
	case "assistant/message":
		if text, _ := dshText(d.Message.Content); strings.TrimSpace(text) != "" {
			h.says(strings.ToLower(text))
		}
	case "tool/call", "tool/ptc-dispatch-start": // the second one comes from a script of the agent
		input := map[string]any{}
		var text string
		if json.Unmarshal(d.Arguments, &text) == nil {
			_ = json.Unmarshal([]byte(text), &input)
		} else {
			_ = json.Unmarshal(d.Arguments, &input)
		}
		h.dshTool(d.CallID+d.SubCallID, d.Name, input)
	case "tool/result":
		id := d.Message.ToolCallID
		h.back(id, d.Message.IsError)
		if asked := h.questions[id]; asked != nil {
			text, _ := dshText(d.Message.Content)
			said := strings.ToLower(dshAnswers(text, asked))
			h.words(user, said)
			h.chosen(said)
		}
	case "tool/ptc-dispatch":
		h.back(d.SubCallID, d.IsError)
	case "approval/asked":
		if h.approvals == nil {
			h.approvals = map[string]string{}
		}
		h.approvals[d.ID] = d.CallID
	case "approval/decided":
		if !strings.HasPrefix(d.Outcome, "allow") {
			h.refused(h.approvals[d.ID])
		}
	}
	return true
}

// dshUser hears a message to the agent. Most of them a program puts in: the
// time, the state of the computer, the skills there are.
func (h *hearer) dshUser(kind string, content []dshPart) {
	text, picture := dshText(content)
	defer func(person, alone bool) { h.person, h.alone = person, alone }(h.person, h.alone)
	switch kind {
	case "user", "":
		text = typed(text)
	case "goal":
		h.alone = true // it goes on by itself
		text = aim(text)
	case "agent-message":
		h.person = false
	default:
		return
	}
	if strings.TrimSpace(text) != "" {
		h.handOver()
		h.words(user, strings.ToLower(text))
	} else if picture {
		h.present()
	}
}

func (h *hearer) dshTool(id, name string, input map[string]any) {
	h.last = ""
	h.latest(func(w *remark) { w.looked = true })
	if h.turn == 0 {
		h.turn = h.now
	}
	if h.file(name, input) {
		return
	}
	str := func(key string) string { s, _ := input[key].(string); return s }
	switch {
	case name == "apply_patch":
		h.patch(str("input"))
	case str("command") != "":
		h.run(id, str("command"), str("workdir"), false)
	case str("code") != "":
		h.run(id, str("code"), "", true)
	case name == "job_output":
		h.waits(id)
	case name == "present":
		// The user gets these as they are, whatever is said of them.
		files, _ := input["files"].([]any)
		for _, f := range files {
			if f, _ := f.(map[string]any); f != nil {
				path, _ := f["path"].(string)
				h.presents += strings.ToLower(path) + "\n"
			}
		}
	case name == "ask_user_question":
		asked := map[string]string{}
		list, _ := input["questions"].([]any)
		for _, q := range list {
			if q, _ := q.(map[string]any); q != nil {
				key, _ := q["id"].(string)
				asked[key], _ = q["question"].(string)
			}
		}
		if h.questions == nil {
			h.questions = map[string]map[string]string{}
		}
		h.questions[id] = asked
	default:
		h.tool(name, input)
	}
}

// dshAnswers writes the answers as chosen reads them.
func dshAnswers(text string, asked map[string]string) string {
	var a struct {
		Answers []struct {
			ID, Custom string
			Selected   []string
		}
	}
	if json.Unmarshal([]byte(text), &a) != nil {
		return text
	}
	var b strings.Builder
	flat := strings.NewReplacer(`"`, "'", "\n", " ")
	for _, x := range a.Answers {
		b.WriteString(`"` + flat.Replace(asked[x.ID]) + `"="` + flat.Replace(strings.TrimSpace(strings.Join(x.Selected, ", ")+" "+x.Custom)) + "\"\n")
	}
	return b.String()
}
