package safety

import (
	"os"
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
		for _, reported := range []string{"own", "other"} {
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
				must(t, os.WriteFile(filepath.Join(bin, "pip.bat"), []byte("@echo off\r\nif \"%2\"==\"dir\" echo "+answer+"\r\nif \"%2\"==\"purge\" rd /s /q \""+filepath.Join(path, "http")+"\"\r\n"), 0600))
				t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

				r := scan.RunWithDiscovery(home, appdir.Config{}, nil, false)
				if len(r.Items) != 1 || r.Items[0].Tool != "pip" || r.Items[0].Path != path || r.Items[0].DefaultSelected || r.Items[0].Protected != "" {
					t.Fatalf("%+v", r.Items)
				}
				got := Policy{Home: home, Roots: r.Roots}.Delete(t.Context(), r.Items[0])
				_, err = os.Lstat(filepath.Join(path, "http"))
				if reported == "other" {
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
