package scan

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/zixin947/ajk/internal/safety/check"
)

type testFiles struct {
	copies     *retainedFiles
	root, name string
	mu         sync.Mutex
	envs       map[string]*environmentFiles
}

var (
	mypyDB                = regexp.MustCompile(`^[0-9]+\.[0-9]+/cache(\.[0-9]+)?\.db(-wal|-shm|-journal)?$`)
	allureAttachment      = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}-attachment\.webm$`)
	playwrightReportAsset = regexp.MustCompile(`^data/[a-f0-9]{40}\.(webm|mp4|mov|wav|mp3)$`)
)

func (t *testFiles) generated(rel string) bool {
	switch t.name {
	case ".mypy_cache":
		return mypyDB.MatchString(rel)
	case "allure-results":
		return allureAttachment.MatchString(rel)
	case "playwright-report":
		return playwrightReportAsset.MatchString(rel)
	}
	return false
}

func (t *testFiles) environment(rel string) *environmentFiles {
	name, rest, ok := strings.Cut(rel, "/")
	if !ok {
		return nil
	}
	top, _, _ := strings.Cut(rest, "/")
	if top != "bin" && top != "lib" && top != "lib64" {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if v, ok := t.envs[name]; ok {
		return v
	}
	if t.envs == nil {
		t.envs = map[string]*environmentFiles{}
	}
	root := filepath.Join(t.root, name)
	var v *environmentFiles
	if marker(root, "pyvenv.cfg") {
		v = &environmentFiles{root: root, container: t.root, copies: t.copies}
	}
	t.envs[name] = v
	return v
}

func (t *testFiles) Entry(path string, d os.DirEntry, reason string) string {
	rel := strings.TrimPrefix(path, t.root+"/")
	if t.name == ".tox" || t.name == ".nox" {
		// A bundled certificate can be accounted for by RECORD. Directory,
		// link, recording and authentication protections remain unconditional.
		packageFile := !strings.EqualFold(d.Name(), ".env") && reason != "" && d.Type().IsRegular() && check.Entry(d.Name(), false) == "" && reason == check.Entry(d.Name(), true)
		if reason == "" || packageFile {
			if v := t.environment(rel); v != nil {
				return v.Entry(path, d, "")
			}
		}
	}
	if !d.Type().IsRegular() {
		return reason
	}
	name := strings.ToLower(d.Name())
	if reason == "" {
		reason = outputKind(name)
		if reason == databaseFile {
			reason = "测试产物含数据库或旁文件"
		}
	}
	if reason != "" && t.generated(rel) {
		return ""
	}
	return reason
}

func (t *testFiles) Finish(ctx context.Context) string {
	for _, env := range t.envs {
		if env != nil {
			if reason := env.Finish(ctx); reason != "" {
				return reason
			}
		}
	}
	return ""
}
