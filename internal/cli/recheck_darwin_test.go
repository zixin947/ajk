package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
)

func TestInteractiveRecheckBeforeYes(t *testing.T) {
	testenv.AgedDirectories(t, &scan.OutputDirectoryTime)
	f := setupClean(t)
	dir := f.add(".turbo", "app", true)
	var out bytes.Buffer
	input := beforeConfirm(func() {
		mustClean(t, os.WriteFile(filepath.Join(f.root, "package.json"), []byte("{}"), 0600))
	})
	if code := runClean([]string{"--root", f.root}, input, true, &out, &out); code != 0 || !strings.Contains(out.String(), "[x]") || !strings.Contains(out.String(), "项目有新活动") || strings.Contains(out.String(), "输入 yes") {
		t.Fatal(code, out.String())
	}
	f.exists(dir, true)
	f.exists(f.paths.HistoryFile(), false)
}

func TestFinderInteractiveOnly(t *testing.T) {
	testenv.AgedDirectories(t, &scan.OutputDirectoryTime)
	f := setupClean(t)
	dir := f.add(".turbo", "output", true)
	mustClean(t, os.Mkdir(filepath.Join(f.root, "quiet"), 0700))
	mustClean(t, os.Mkdir(filepath.Join(dir, "quiet"), 0700))
	old := time.Now().Add(-45 * 24 * time.Hour)
	mustClean(t, os.Chtimes(dir, old, old))
	mustClean(t, os.Chtimes(filepath.Join(dir, "quiet"), old, old))
	mustClean(t, os.WriteFile(filepath.Join(f.root, "quiet/.DS_Store"), []byte("finder"), 0600))
	f.clean(0, "", "--safe", "--yes")
	f.exists(dir, true)
	f.clean(0, "", "--yes")
	f.exists(dir, true)
	input := beforeConfirm(func() {
		mustClean(t, os.WriteFile(filepath.Join(dir, "quiet/.localized"), nil, 0600))
	})
	var out bytes.Buffer
	if code := runClean([]string{"--root", f.root}, input, true, &out, &out); code != 0 || !strings.Contains(out.String(), "[x]") {
		t.Fatal(code, out.String())
	}
	f.exists(dir, false)
}

func TestCertificatePlans(t *testing.T) {
	testenv.AgedDirectories(t, &scan.OutputDirectoryTime)
	normal, legacy := testenv.Certificates(t)
	for _, mode := range []string{"safe", "yes", "interactive"} {
		t.Run(mode, func(t *testing.T) {
			f := setupClean(t)
			at := time.Now().Add(-45 * 24 * time.Hour)
			for name, data := range map[string][]byte{".next": normal, ".turbo": legacy} {
				file := "roots.pem"
				if name == ".next" {
					file = "roots.crt"
				} // main already allowed .crt
				dir := f.add(name, file, true)
				path := filepath.Join(dir, file)
				mustClean(t, os.WriteFile(path, data, 0600))
				mustClean(t, os.Chtimes(path, at, at))
			}
			switch mode {
			case "safe":
				f.clean(0, "", "--safe", "--yes")
			case "yes":
				f.clean(0, "", "--yes")
			case "interactive":
				f.clean(0, "\nyes\n")
			}
			f.exists(filepath.Join(f.root, ".next"), false)
			f.exists(filepath.Join(f.root, ".turbo"), mode != "interactive")
		})
	}
}

func TestConfirmRecordsReadOnly(t *testing.T) {
	testenv.AgedDirectories(t, &scan.OutputDirectoryTime)
	f := setupClean(t)
	f.add("node_modules", ".package-lock.json", true)
	out := f.clean(0, "\nyes\n")
	if strings.Contains(out, "回收站") || !strings.Contains(out, "日志和会话不会清理") || !strings.Contains(out, "永久删除") {
		t.Fatal(out)
	}
}
