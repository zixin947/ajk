package cli

import (
	"bufio"
	"cmp"
	"context"
	"crypto/rand"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/zixin947/ajk/internal/leftover"
	"github.com/zixin947/ajk/internal/scan"
)

type sessionInfo struct {
	Session  string `json:"session"`
	Agent    string `json:"agent"`
	Folder   string `json:"folder"`
	Modified string `json:"modified"`
}
type sessionRef struct {
	sessionInfo
	path string
	info os.FileInfo
}

func (i *investigation) folder(path string) string {
	if !scan.LocalProject(path) {
		return ""
	}
	rel, err := filepath.Rel(i.project.root, path)
	if err != nil || !i.visible(rel) {
		return ""
	}
	return filepath.ToSlash(rel)
}

func (i *investigation) indexSessions(sessions []leftover.Session) {
	i.sessionIDs = map[int]string{}
	for n, s := range sessions {
		// Inferred proximity or mentioning a project from elsewhere is
		// evidence for a veto, never permission to disclose that session.
		rel := i.folder(s.Folder)
		if rel == "" || !scan.LocalProject(s.Path) || !leftover.Hears(s.Agent) {
			continue
		}
		low := strings.ToLower(s.Path)
		if !strings.HasSuffix(low, ".jsonl") && !strings.HasSuffix(low, ".jsonl.zst") && !strings.HasSuffix(low, ".jsonl.zstd") {
			continue
		}
		f, err := localFile(filepath.Dir(s.Path), filepath.Base(s.Path))
		if err != nil {
			continue
		}
		// Pin the file ID now, before a first read can see a replacement.
		st, err := f.Stat()
		f.Close()
		if err != nil || !st.Mode().IsRegular() || st.Size() == 0 {
			continue
		}
		id := rand.Text()
		i.sessionIDs[n] = id
		i.sessions = append(i.sessions, sessionRef{sessionInfo{id, s.Agent, rel, timestamp(st.ModTime().Unix())}, s.Path, st})
	}
	slices.SortStableFunc(i.sessions, func(a, b sessionRef) int { return cmp.Compare(b.Modified, a.Modified) })
}

type sessionQuery struct {
	InspectRequest
	Offset int `json:"offset,omitempty"`
}

func listSessions(_ context.Context, s *evidenceSnapshot, q sessionQuery) (page[sessionInfo], error) {
	sessions := s.index.sessions
	items := make([]sessionInfo, len(sessions))
	for n, ref := range sessions {
		items[n] = ref.sessionInfo
	}
	return window(items, q.Offset, 24)
}

type excerptQuery struct {
	InspectRequest
	Session string `json:"session" jsonschema:"来自会话列表或文件历史，不能传路径"`
	Offset  int    `json:"offset,omitempty"`
}
type messageExcerpt struct {
	Role      string `json:"role"`
	At        string `json:"at,omitempty"`
	Text      string `json:"text"`
	Truncated bool   `json:"truncated,omitempty"`
}
type transcript struct {
	Messages []messageExcerpt `json:"messages"`
	Next     int              `json:"nextOffset,omitempty"`
	Limited  bool             `json:"limited,omitempty"`
}

func readSession(ctx context.Context, s *evidenceSnapshot, q excerptQuery) (transcript, error) {
	i := s.index
	n := slices.IndexFunc(i.sessions, func(v sessionRef) bool { return v.Session == q.Session })
	if n < 0 || q.Offset < 0 {
		return transcript{}, errUnavailable
	}
	ref := i.sessions[n]
	f, err := localFile(filepath.Dir(ref.path), filepath.Base(ref.path))
	if err != nil {
		return transcript{}, errUnavailable
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !os.SameFile(ref.info, st) || st.Size() < ref.info.Size() {
		return transcript{}, errUnavailable
	}
	r, done, err := scan.RecordReader(f)
	if err != nil {
		return transcript{}, errUnavailable
	}
	defer done()
	if r == f {
		r = io.LimitReader(f, ref.info.Size())
	}
	const budget = 64 << 20
	limited := &io.LimitedReader{R: r, N: budget}
	lines := bufio.NewScanner(limited)
	lines.Buffer(nil, 4<<20)
	out := transcript{Messages: []messageExcerpt{}}
	seen := 0
	for lines.Scan() {
		if ctx.Err() != nil {
			return transcript{}, errUnavailable
		}
		at, cwd, role, text := leftover.ExcerptLine(ref.Agent, lines.Bytes())
		if cwd != "" && i.folder(cwd) == "" {
			// A conversation can switch workspaces midway.
			out.Limited = true
			return out, nil
		}
		if text == "" {
			continue
		}
		if seen < q.Offset {
			seen++
			continue
		}
		if len(out.Messages) == 8 {
			out.Next = seen
			return out, nil
		}
		seen++
		rs := []rune(excerpt(text, i.project.root))
		out.Messages = append(out.Messages, messageExcerpt{role, timestamp(at.Unix()), string(rs[:min(len(rs), 1600)]), len(rs) > 1600})
	}
	out.Limited = limited.N == 0 || lines.Err() != nil
	if q.Offset > seen {
		return transcript{}, errUnavailable
	}
	return out, nil
}
