package cli

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"unicode/utf8"

	"github.com/zixin947/ajk/internal/dupes"
	"github.com/zixin947/ajk/internal/scan"
	"golang.org/x/sys/windows"
)

const noReadAttrs = windows.FILE_ATTRIBUTE_REPARSE_POINT | windows.FILE_ATTRIBUTE_OFFLINE |
	windows.FILE_ATTRIBUTE_RECALL_ON_OPEN | windows.FILE_ATTRIBUTE_RECALL_ON_DATA_ACCESS |
	windows.FILE_ATTRIBUTE_SYSTEM | windows.FILE_ATTRIBUTE_HIDDEN

// Use a directory handle, then check the opened handle too. Avoid aliases,
// cloud hydration and files hard-linked to another location.
func localFile(base, rel string) (*os.File, error) {
	if !filepath.IsLocal(rel) || filepath.Clean(rel) != rel || !scan.LocalProject(base) {
		return nil, errUnavailable
	}
	dir, err := os.OpenRoot(base)
	if err != nil {
		return nil, errUnavailable
	}
	defer dir.Close()
	var before os.FileInfo
	var at string
	for _, name := range strings.Split(rel, `\`) {
		at = filepath.Join(at, name)
		st, err := dir.Lstat(at)
		if err != nil {
			return nil, errUnavailable
		}
		attr, ok := st.Sys().(*syscall.Win32FileAttributeData)
		if !ok || attr.FileAttributes&noReadAttrs != 0 {
			return nil, errUnavailable
		}
		if at == rel {
			before = st
			break
		}
		if !st.IsDir() {
			return nil, errUnavailable
		}
	}
	if !before.Mode().IsRegular() {
		return nil, errUnavailable
	}
	f, err := dir.Open(rel)
	if err != nil {
		return nil, errUnavailable
	}
	after, err := f.Stat()
	var info windows.ByHandleFileInformation
	if err != nil || !os.SameFile(before, after) || windows.GetFileInformationByHandle(windows.Handle(f.Fd()), &info) != nil ||
		info.NumberOfLinks != 1 || info.FileAttributes&noReadAttrs != 0 {
		f.Close()
		return nil, errUnavailable
	}
	return f, nil
}

func (i *investigation) open(path string) (*os.File, error) {
	e, err := i.entry(path)
	if err != nil || e.Dir {
		return nil, errUnavailable
	}
	o, err := dupes.Settings()
	if err != nil || scan.Protected(o.Config.Protect, scan.Item{Path: filepath.Join(i.project.root, e.Path)}) {
		return nil, errUnavailable
	}
	f, err := localFile(i.project.root, e.Path)
	if err != nil {
		return nil, err
	}
	st, err := f.Stat()
	if err != nil || st.ModTime().Unix() != e.Written || st.Size() != e.Bytes || i.project.check() != nil {
		f.Close()
		return nil, errUnavailable
	}
	return f, nil
}

var sensitiveLine = regexp.MustCompile(`(?i)(?:api[_-]?key|password|passwd|secret|access[_-]?key|token|authorization|cookie|bearer|private key|密码|密钥|令牌|[a-z]+://[^ /:]+:[^ /]+@|sk-[a-z0-9_-]{12,}|gh[pousr]_[a-z0-9_]{12,}|[a-z0-9+/_=-]{48,})`)
var absoluteDrive = regexp.MustCompile(`(?i)(?:[a-z]:[\\/]|\\\\)[^\r\n"<>|]+`)

func excerpt(text, root string) string {
	if strings.Contains(strings.ToUpper(text), "PRIVATE KEY") {
		return "[已隐藏]"
	}
	// A sibling can share the whole root prefix. Leave its drive intact
	// for the absolute-path filter below.
	for _, prefix := range []string{root, filepath.ToSlash(root)} {
		for _, sep := range []string{`\`, `/`} {
			text = strings.ReplaceAll(text, prefix+sep, "."+sep)
		}
	}
	lines := strings.Split(text, "\n")
	for n, line := range lines {
		if sensitiveLine.MatchString(line) {
			lines[n] = "[已隐藏]"
		} else {
			lines[n] = absoluteDrive.ReplaceAllString(line, "[本机路径]")
		}
	}
	return strings.Join(lines, "\n")
}

var readableText = strings.Fields(".txt .md .rst .log .csv .tsv .json .jsonl .ndjson .yaml .yml .toml .xml .ini .js .mjs .cjs .ts .tsx .jsx .vue .html .css .go .py .pyi .rs .java .kt .c .h .cc .cpp .hpp .cs .rb .php .lua .gd .bat .cmd .sh .ps1 .ffconcat")

type textResult struct {
	Path    string `json:"path"`
	Text    string `json:"text"`
	Next    int    `json:"nextOffset,omitempty"`
	Clipped bool   `json:"clipped"`
}

func readText(_ context.Context, s *evidenceSnapshot, q pathQuery) (textResult, error) {
	if !slices.Contains(readableText, strings.ToLower(filepath.Ext(q.Path))) {
		return textResult{}, errUnavailable
	}
	f, err := s.index.open(q.Path)
	if err != nil {
		return textResult{}, err
	}
	defer f.Close()
	const maxText = 512 << 10
	b, err := io.ReadAll(io.LimitReader(f, maxText+1))
	if err != nil || bytes.IndexByte(b, 0) >= 0 || bytes.Contains(bytes.ToUpper(b), []byte("PRIVATE KEY")) {
		return textResult{}, errUnavailable
	}
	clipped := len(b) > maxText
	if clipped {
		end := bytes.LastIndexByte(b[:maxText], '\n')
		if end < 0 {
			return textResult{}, errUnavailable
		}
		b = b[:end]
	}
	if !utf8.Valid(b) {
		return textResult{}, errUnavailable
	}
	// Redact whole lines before slicing so offsets cannot skip a secret's label.
	text := []rune(excerpt(string(b), s.index.project.root))
	if q.Offset < 0 || q.Offset > len(text) {
		return textResult{}, errUnavailable
	}
	end := min(q.Offset+6000, len(text))
	out := textResult{Path: filepath.ToSlash(q.Path), Text: string(text[q.Offset:end]), Clipped: clipped}
	if end < len(text) {
		out.Next = end
	}
	return out, nil
}
