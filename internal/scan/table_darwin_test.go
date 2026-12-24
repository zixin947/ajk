package scan

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestLateEvidence(t *testing.T) {
	h, _ := filepath.EvalSymlinks(sandbox(t))
	d := filepath.Join(h, "code/project")
	write(t, filepath.Join(d, "file.txt"), "x")
	if err := exec.Command("git", "-C", d, "init", "-q").Run(); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(h, "session.jsonl")
	write(t, file, strings.Repeat("{}\n", 1500000)+`{"timestamp":"2026-10-01T00:00:00Z","message":{"content":[{"type":"tool_use","name":"Write","input":{"file_path":"file.txt"}}]}}`+"\n")
	for range 2 {
		s := newScanner()
		s.home = h
		s.result.Roots = []string{d}
		s.result.Items = []Item{{Kind: AgentSession, Project: Project{Root: d}, Path: file, Agent: "claudecode"}}
		s.evidence()
		if len(s.result.Items) != 2 || s.result.Items[1].DeleteMode != ReportOnly {
			t.Fatal("missing late write")
		}
	}
}

type cancelAfterLines struct {
	context.Context
	left   int
	cancel context.CancelFunc
}

func (c *cancelAfterLines) Err() error {
	c.left--
	if c.left <= 0 {
		c.cancel()
	}
	return c.Context.Err()
}
func TestResumeEvidence(t *testing.T) {
	path := filepath.Join(sandbox(t), "s.jsonl")
	write(t, path, strings.Repeat("{}\n", 100))
	rows := []Item{{Path: path, Agent: "codex"}}
	table := writeTable{Records: map[string]recordTable{}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	table.update(&cancelAfterLines{ctx, 12, cancel}, rows)
	n := table.Records[path].Read
	if n <= 0 || n >= 300 {
		t.Fatal(n)
	}
	read, _ := table.update(context.Background(), rows)
	if read != 300-n || table.Records[path].Read != 300 {
		t.Fatal(n, read)
	}
}
