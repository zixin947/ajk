package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zixin947/ajk/internal/dupes"
	"github.com/zixin947/ajk/internal/leftover"
	"github.com/zixin947/ajk/internal/testenv"
)

func TestMCPProject(t *testing.T) {
	home := testenv.Home(t)
	root := testenv.Takes(t, home)
	for _, args := range [][]string{
		nil, {"--root", "."}, {"--root", `\\server\share`}, {"--root", home},
		{"--root", root, "--root", root}, {"--root", root, "--yes"}, {"--root", root, "--id", "x"},
	} {
		if runMCP(args, io.Discard) == 0 {
			t.Fatalf("accepted %q", args)
		}
	}
	p, err := openProject(root)
	if err != nil {
		t.Fatal(err)
	}
	s, err := p.scan(t.Context())
	if err != nil || len(s.groups) != 1 || s.groups[0].Source != "candidate" || s.groups[0].Path != "temp" {
		t.Fatalf("%+v %v", s, err)
	}
	data, _ := json.Marshal(s.groups)
	for _, unsafe := range []string{"做一个片头", "gdigrab", "成片/a.mp4", `"id":`, ":\\"} {
		if strings.Contains(string(data), unsafe) {
			t.Fatal(string(data))
		}
	}
	unread, err := openProject(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(root, root+"-old"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := p.scan(t.Context()); err == nil {
		t.Fatal("followed a replacement directory")
	}
	if _, err := unread.scan(t.Context()); err == nil {
		t.Fatal("followed a replacement before first scan")
	}
}

func TestMCPEvidence(t *testing.T) {
	const root = `D:\game`
	r := &dupes.Report{
		Review: []leftover.Review{
			{Path: root + `\tmp`, Kind: "recordings", Script: root + `\record.py`, Index: `D:\elsewhere\private.txt`,
				Evidence: "inputs", Referenced: true, Protection: "ancestor"},
			{Path: root + `\tmp`, Names: []string{`..\private.txt`}},
			{Path: root + `-backup\private.txt`},
		},
		Warnings: []string{"private session"},
	}
	for i := range 51 {
		r.Review[0].Names = append(r.Review[0].Names, fmt.Sprintf("clip-%d.mp4", i))
	}
	for i := range 12 {
		r.Units = append(r.Units, &dupes.Unit{Path: root + fmt.Sprintf(`\trial%d`, i), ID: "private id", Mentions: []string{"private name"}})
	}
	scans := 0
	server := evidenceServer(func(context.Context) (*evidenceSnapshot, error) {
		scans++
		if scans == 3 {
			return nil, errors.New("private session path")
		}
		return projectEvidence(root, r, 0), nil
	}, false)
	ctx := t.Context()
	ct, st := mcp.NewInMemoryTransports()
	ss, err := server.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ss.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	cs, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	tools, err := cs.ListTools(ctx, nil)
	if err != nil || len(tools.Tools) != 2 {
		t.Fatal(tools, err)
	}
	for _, tool := range tools.Tools {
		if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
			t.Fatalf("not read-only: %v", tool)
		}
	}
	prompt, err := cs.GetPrompt(ctx, &mcp.GetPromptParams{Name: "ajk_review"})
	if err != nil || len(prompt.Messages) != 1 || scans != 0 {
		t.Fatal(prompt, err, scans)
	}
	call := func(tool string, args, dst any) {
		t.Helper()
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
		raw, _ := json.Marshal(res)
		if strings.Contains(string(raw), "private") || strings.Contains(string(raw), "D:") {
			t.Fatal("leaked local data:", string(raw))
		}
		if dst == nil {
			if err == nil && !res.IsError {
				t.Fatal("unexpected success:", string(raw))
			}
			return
		}
		if err != nil || res.IsError {
			t.Fatal(err, string(raw))
		}
		b, err := json.Marshal(res.StructuredContent)
		if err != nil || json.Unmarshal(b, dst) != nil {
			t.Fatal(string(b), err)
		}
	}
	call("ajk_evidence", map[string]string{"root": `C:\other`}, nil)
	call("ajk_clean", nil, nil)
	call("ajk_group_files", filesInput{Group: "../outside"}, nil)
	if scans != 0 {
		t.Fatal("invalid calls triggered a scan")
	}
	var first, last evidencePage
	call("ajk_evidence", nil, &first)
	if first.Warnings == 0 || first.Total != 13 || len(first.Groups) != 12 || first.NextCursor == "" {
		t.Fatalf("%+v", first)
	}
	g := first.Groups[0]
	if g.Source != "review" || g.Protection != "ancestor" || !g.Referenced || g.Script != "record.py" || g.Evidence != "inputs" || !g.HasList {
		t.Fatalf("%+v", g)
	}
	call("ajk_evidence", listInput{Cursor: first.NextCursor}, &last)
	if len(last.Groups) != 1 || last.NextCursor != "" || last.Groups[0].HasList {
		t.Fatal(last)
	}
	var files, tail filePage
	call("ajk_group_files", filesInput{Group: g.Group}, &files)
	call("ajk_group_files", filesInput{Group: g.Group, Offset: files.NextOffset}, &tail)
	if len(files.Names) != 50 || len(tail.Names) != 1 || tail.Names[0] != "clip-50.mp4" || scans != 1 {
		t.Fatal(files, tail, scans)
	}
	call("ajk_group_files", filesInput{Group: g.Group, Offset: -1}, nil)
	call("ajk_group_files", filesInput{Group: last.Groups[0].Group}, nil)
	call("ajk_evidence", listInput{Refresh: true}, &evidencePage{})
	call("ajk_group_files", filesInput{Group: g.Group}, nil)
	call("ajk_evidence", listInput{Cursor: first.NextCursor}, nil)
	call("ajk_evidence", listInput{Refresh: true}, nil)
}
