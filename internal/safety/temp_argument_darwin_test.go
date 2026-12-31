package safety

import (
	"github.com/zixin947/ajk/internal/scan"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTemporaryArgumentScope(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	alias := t.TempDir() + "/alias"
	if err := os.Symlink(root, alias); err != nil {
		t.Fatal(err)
	}
	resolved, unknown := map[string]bool{}, map[string]bool{}
	r, ok := newArgumentResolver()
	if !ok {
		t.Fatal("mounts")
	}
	r.record(alias+"/missing", resolved, unknown)
	if !unknown[strings.ToLower(root)] || resolved[strings.ToLower(root)] || unknown[strings.ToLower(t.TempDir())] {
		t.Fatal("unknown scope")
	}
	i := Inspector{commands: map[string]bool{"\x00" + root: true}}
	v := scan.Item{Kind: scan.Build, ActivityRoot: root}
	if i.ProjectBusy(v) {
		t.Fatal("unrelated build")
	}
	v.StorageKind = "agent-temp"
	if !i.ProjectBusy(v) || !strings.Contains(i.TempBusy(v), "未能解析") {
		t.Fatal("uncertain reference")
	}
}

func TestArgCountBoundary(t *testing.T) {
	buf := []byte("\x03\x00\x00\x00/bin/tool\x00\x00\x00\x00\x00\x00\x00tool\x00\x00--opt=/tmp/a b\x00FAKE=unused\x00")
	var got []string
	if !visitArguments(buf, func(s string) { got = append(got, s) }) || strings.Join(got, "|") != "tool||--opt=/tmp/a b" {
		t.Fatal("argv boundary")
	}
	if visitArguments(buf[:12], func(string) {}) {
		t.Fatal("truncated")
	}
}

func TestEmptyArgZero(t *testing.T) {
	buf := []byte("\x02\x00\x00\x00/bin/sh\x00\x00arg\x00FAKE=unused\x00")
	var got []string
	if !visitArguments(buf, func(a string) { got = append(got, a) }) || strings.Join(got, "|") != "|arg" {
		t.Fatal("empty first argument crossed argc")
	}
}

func TestRelativeUncertaintyAndRemote(t *testing.T) {
	unknown := map[string]bool{"relative:../demo-project/cache": true}
	if !unresolvedRelative("/private/tmp/demo-project", unknown) || unresolvedRelative("/private/tmp/demo", unknown) {
		t.Fatal("missing cwd scope")
	}
	dir := t.TempDir()
	target, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	alias := dir + "/alias"
	if e := os.Symlink(target, alias); e != nil {
		t.Fatal(e)
	}
	r := argumentResolver{map[string]bool{strings.ToLower(target): true}, map[string]bool{}}
	resolved := map[string]bool{}
	r.record(alias, resolved, unknown)
	if len(resolved) != 0 || r.dirs[target] {
		t.Fatal("crossed remote mount")
	}
}
