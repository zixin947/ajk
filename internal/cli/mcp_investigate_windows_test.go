package cli

import (
	"bytes"
	"encoding/json"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/zixin947/ajk/internal/dupes"
	"github.com/zixin947/ajk/internal/leftover"
	"github.com/zixin947/ajk/internal/testenv"
)

func TestMCPProtectedAlias(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	private := filepath.Join(root, "private")
	if err := os.Mkdir(private, 0700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "alias")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, private).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	var o dupes.Options
	o.Config.Protect.Paths = []string{link}
	i := newInvestigation(&mcpProject{root: root}, nil, nil, o)
	if i.folder(private) != "" || i.visible(`private\notes.txt`) || !i.visible(`private-copy\notes.txt`) || !i.visible(".") {
		t.Fatal("junction protection must cover only the protected subtree")
	}
}

func TestMCPReplacedSession(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(t.TempDir(), "session.jsonl")
	if err := os.WriteFile(path, []byte("{}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	i := newInvestigation(&mcpProject{root: root}, nil, []leftover.Session{{Agent: "claudecode", Folder: root, Path: path}}, dupes.Options{})
	if len(i.sessions) != 1 {
		t.Fatal("session was not indexed")
	}
	if err := os.Rename(path, path+".old"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := readSession(t.Context(), &evidenceSnapshot{index: i}, excerptQuery{Session: i.sessions[0].Session}); err == nil {
		t.Fatal("old session ID accepted a replacement")
	}
}

func TestMCPExcerptBoundaries(t *testing.T) {
	const root = `D:\work\app`
	got := excerpt("D:\\work\\app\\open.txt\nD:/work/app/src\nD:\\work\\app-private\\notes.txt\nD:/work/application/notes.txt", root)
	if got != ".\\open.txt\n./src\n[本机路径]\n[本机路径]" {
		t.Fatal(got)
	}
}

func TestMCPReportRetry(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "report.html")
	if saveAnalysis(path, io.MultiReader(strings.NewReader("partial"), iotest.ErrReader(io.ErrUnexpectedEOF))) == nil {
		t.Fatal("accepted partial report")
	}
	if err := saveAnalysis(path, strings.NewReader("complete")); err != nil {
		t.Fatal(err)
	}
	if saveAnalysis(path, strings.NewReader("new")) == nil {
		t.Fatal("overwrote report")
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "complete" {
		t.Fatal(string(b), err)
	}
}

func TestMCPInvestigation(t *testing.T) {
	home := testenv.Home(t)
	root := testenv.Left(t, home)
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("main.py", "open('data.txt')\nAPI_KEY = 'hide-this'\n")
	write("data.txt", "report")
	write("README.md", "[demo](slide.png)")
	write(".env", "hide-this")
	write("credentials.json", "hide-this")
	if err := os.Link(filepath.Join(root, "data.txt"), filepath.Join(root, "alias.txt")); err != nil {
		t.Fatal(err)
	}
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, image.NewRGBA(image.Rect(0, 0, 800, 400))); err != nil {
		t.Fatal(err)
	}
	write("slide.png", pngData.String()+"hide-this")
	// Like the project root, the report directory must use its actual
	// on-disk name even when Windows supplies a short TEMP path.
	other, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sessions := filepath.Join(home, `.claude\projects\film`)
	foreign, _ := json.Marshal(map[string]any{"cwd": other, "type": "user", "message": map[string]string{"role": "user", "content": "hide-this"}})
	if err := os.WriteFile(filepath.Join(sessions, "00000000-0000-4000-8000-000000000002.jsonl"), foreign, 0600); err != nil {
		t.Fatal(err)
	}
	project, err := openProject(root)
	if err != nil {
		t.Fatal(err)
	}
	if project.enable("", filepath.Join(root, "report.html")) == nil {
		t.Fatal("accepted a report in the project")
	}
	report := filepath.Join(other, "report.html")
	if err := project.enable("", report); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	ct, st := mcp.NewInMemoryTransports()
	server := evidenceServer(project.scan, true)
	ss, err := server.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ss.Close()
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	tools, err := cs.ListTools(ctx, nil)
	if err != nil || len(tools.Tools) != 10 {
		t.Fatal(tools, err)
	}
	call := func(name string, in, dst any) {
		t.Helper()
		result, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "ajk_" + name, Arguments: in})
		raw, _ := json.Marshal(result)
		if bytes.Contains(raw, []byte("hide-this")) || bytes.Contains(raw, []byte("example.com")) {
			t.Fatalf("unexpected disclosure by %s", name)
		}
		if dst == nil {
			if err == nil && !result.IsError {
				t.Fatalf("%s allowed %v", name, in)
			}
			return
		}
		if err != nil || result.IsError {
			t.Fatal(name, err, string(raw))
		}
		if b, err := json.Marshal(result.StructuredContent); err != nil || json.Unmarshal(b, dst) != nil {
			t.Fatalf("%s: %s", name, b)
		}
	}
	var e evidencePage
	call("evidence", nil, &e)
	if e.Snapshot == "" {
		t.Fatal("no snapshot")
	}
	req := InspectRequest{e.Snapshot}
	path := func(rel string) pathQuery { return pathQuery{InspectRequest: req, Path: rel} }
	var dir directoryPage
	call("project_overview", path("."), &dir)
	if !dir.Filtered || dir.Entries.Total == 0 {
		t.Fatal(dir)
	}
	for _, item := range dir.Entries.Items {
		if item.Path == ".env" || item.Path == "credentials.json" {
			t.Fatal(item)
		}
	}
	var text textResult
	call("read_file", path("main.py"), &text)
	if !strings.Contains(text.Text, "data.txt") || !strings.Contains(text.Text, "[已隐藏]") {
		t.Fatal(text)
	}
	for _, bad := range []string{"../other.txt", `D:\other.txt`, ".env", "credentials.json", "alias.txt", "main.py:evil.txt", "x/../main.py"} {
		call("read_file", path(bad), nil)
	}
	var refs page[refItem]
	call("find_references", path("data.txt"), &refs)
	if len(refs.Items) == 0 || refs.Items[0].From != "main.py" {
		t.Fatal(refs)
	}
	var history historyPage
	call("file_history", path("temp/sdk.zip"), &history)
	if history.Created == "" || len(history.Events.Items) == 0 {
		t.Fatal(history)
	}
	var sessionsFound page[sessionInfo]
	call("list_sessions", sessionQuery{InspectRequest: req}, &sessionsFound)
	if sessionsFound.Total != 1 || sessionsFound.Items[0].Session != history.Events.Items[0].Session {
		t.Fatal(sessionsFound, history)
	}
	var excerpt transcript
	call("read_session", excerptQuery{InspectRequest: req, Session: sessionsFound.Items[0].Session}, &excerpt)
	if len(excerpt.Messages) != 2 || excerpt.Messages[0].Text != "做一个片头" {
		t.Fatal(excerpt)
	}
	call("read_session", excerptQuery{InspectRequest: req, Session: other}, nil)
	result, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "ajk_media_preview", Arguments: mediaQuery{InspectRequest: req, Path: "slide.png"}})
	if err != nil || result.IsError || len(result.Content) != 1 {
		t.Fatal(err, result)
	}
	img, ok := result.Content[0].(*mcp.ImageContent)
	if !ok || img.MIMEType != "image/jpeg" || bytes.Contains(img.Data, []byte("hide-this")) {
		t.Fatal(result)
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(img.Data))
	if err != nil || cfg.Width != 640 || cfg.Height != 320 {
		t.Fatal(cfg, err)
	}
	q := analysisQuery{InspectRequest: req, Goal: "<script>alert(1)</script>", Findings: []finding{{Path: "main.py", Role: "tool", Verdict: "delete", Reason: "reference", Doubt: "dynamic"}}}
	call("submit_analysis", q, nil)
	q.Findings[0].Verdict = "review"
	q.Findings[0].Path = "../other.txt"
	call("submit_analysis", q, nil)
	q.Findings[0].Path = "main.py"
	q.Findings[0].Role = "deliverable"
	q.Findings = append(q.Findings, finding{Path: "slide.png", Role: "intermediate", Verdict: "review", Reason: "preview", Doubt: "linked from documentation"})
	var advice analysisReport
	call("submit_analysis", q, &advice)
	if !advice.Saved || len(advice.Advice) != 2 || advice.Advice[0].Verdict != "保留" || advice.Advice[0].Suggested != "人工复核" || advice.Advice[0].Protection == "" ||
		advice.Advice[1].Verdict != "保留" || advice.Advice[1].Protection != protectionWords["retained"] {
		t.Fatal(advice)
	}
	call("submit_analysis", q, nil)
	b, err := os.ReadFile(report)
	if err != nil || bytes.Contains(b, []byte("<script>")) || !bytes.Contains(b, []byte("&lt;script&gt;")) {
		t.Fatal("unsafe or missing report", err)
	}
	write("main.py", "changed")
	call("read_file", path("main.py"), nil)
	call("evidence", listInput{Refresh: true}, &e)
	call("project_overview", path("."), nil)
}
