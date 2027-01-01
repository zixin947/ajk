package safety

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
)

// pip makes its folder, and reports it, in lower case. Older ones made Cache.
func TestWindowsPipCache(t *testing.T) {
	for _, name := range []string{"cache", "Cache"} {
		for _, reported := range []string{"own", "other", "failed"} {
			t.Run(name+" "+reported, func(t *testing.T) {
				home, err := filepath.EvalSymlinks(testenv.Home(t))
				must(t, err)
				path := filepath.Join(home, "AppData", "Local", "pip", name)
				must(t, os.MkdirAll(filepath.Join(path, "http"), 0700))
				must(t, os.WriteFile(filepath.Join(path, "http", "a"), []byte("content"), 0600))
				other := filepath.Join(home, "elsewhere")
				must(t, os.Mkdir(other, 0700))
				answer := strings.ToLower(path)
				if reported == "other" {
					answer = other
				}
				bin := filepath.Join(home, "tools")
				must(t, os.Mkdir(bin, 0700))
				query := "if \"%2\"==\"dir\" echo " + answer
				if reported == "failed" {
					query = "if \"%2\"==\"dir\" exit /b 1"
				}
				must(t, os.WriteFile(filepath.Join(bin, "pip.bat"), []byte("@echo off\r\n"+query+"\r\nif \"%2\"==\"purge\" rd /s /q \""+filepath.Join(path, "http")+"\"\r\n"), 0600))
				t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

				r := scan.RunWithDiscovery(home, appdir.Config{}, nil, false)
				if len(r.Items) != 1 || r.Items[0].Tool != "pip" || r.Items[0].Path != path || r.Items[0].DefaultSelected || r.Items[0].Protected != "" {
					t.Fatalf("%+v", r.Items)
				}
				got := Policy{Home: home, Roots: r.Roots}.Delete(t.Context(), r.Items[0])
				_, err = os.Lstat(filepath.Join(path, "http"))
				if reported == "failed" {
					if !strings.Contains(got.Error, "无法读取工具报告的缓存路径") || err != nil {
						t.Fatal(got, err)
					}
				} else if reported == "other" {
					if !strings.Contains(got.Error, "不匹配") || err != nil {
						t.Fatal(got, err)
					}
				} else if got.Error != "" || got.Bytes != 7 || !os.IsNotExist(err) {
					t.Fatal(got, err)
				}
			})
		}
	}
}

func TestWindowsSamePathAcceptsJunctionAlias(t *testing.T) {
	root := filepath.Join(t.TempDir(), "cache")
	must(t, os.Mkdir(root, 0700))
	alias := filepath.Join(t.TempDir(), "alias")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", alias, root).CombinedOutput(); err != nil {
		t.Fatalf("create junction: %v: %s", err, out)
	}
	t.Cleanup(func() { _ = os.Remove(alias) })
	if !samePath(alias, root) || samePath(alias, filepath.Dir(root)) {
		t.Fatal("samePath did not compare directory identity")
	}
}
