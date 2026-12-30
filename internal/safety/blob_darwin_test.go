package safety

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/agent"
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
	"github.com/zixin947/ajk/internal/usage"
)

func init() {
	agent.Register(agent.Plugin{ID: "cursor", Storage: []agent.Storage{{Kind: "blob", Path: "Library/Application Support/Cursor/blob_storage", Note: "fixture"}}})
}

const uuidDir = "aaaa1111-2222-4333-8444-555555555555"

func blobFixture(t *testing.T) (string, string) {
	h, e := filepath.EvalSymlinks(testenv.Home(t))
	must(t, e)
	root := filepath.Join(h, "Library/Application Support/Cursor/blob_storage")
	must(t, os.MkdirAll(filepath.Join(root, uuidDir), 0700))
	must(t, os.WriteFile(filepath.Join(root, uuidDir, "0"), []byte("abc"), 0600))
	return h, root
}
func cursorFixture(t *testing.T, h, version string) {
	t.Helper()
	dir := filepath.Join(h, "Applications/Cursor.app/Contents")
	put := func(name, text string) {
		p := filepath.Join(dir, name)
		must(t, os.MkdirAll(filepath.Dir(p), 0700))
		must(t, os.WriteFile(p, []byte(text), 0700))
	}
	put("Info.plist", `<plist version="1.0"><dict><key>CFBundleIdentifier</key><string>com.todesktop.230313mzl4w4u92</string><key>CFBundleExecutable</key><string>Cursor</string></dict></plist>`)
	put("MacOS/Cursor", "fixture")
	const fw = "Frameworks/Electron Framework.framework/Versions/A/"
	put(fw+"Resources/Info.plist", `<plist version="1.0"><dict><key>CFBundlePackageType</key><string>FMWK</string><key>CFBundleExecutable</key><string>Electron Framework</string><key>CFBundleVersion</key><string>`+version+`</string></dict></plist>`)
	put(fw+"Electron Framework", "fixture")
}
func measuredBlob(t *testing.T, h string) scan.Item {
	t.Helper()
	r := scan.Run(h, appdir.Config{}, nil)
	if len(r.Items) != 1 || r.TotalBytes != 3 || r.ReclaimableBytes != 0 || r.Items[0].DefaultSelected {
		t.Fatal(r.Items)
	}
	if x := usage.New(&r, "id", time.Now(), true); x.Summary.Bytes != 3 || x.Summary.SessionFiles != 0 {
		t.Fatal(x.Summary)
	}
	return r.Items[0]
}
func TestBlobGate(t *testing.T) {
	h, root := blobFixture(t)
	if i := measuredBlob(t, h); i.Kind != scan.AgentStorage {
		t.Fatal(i)
	}
	for _, v := range []string{"39.9.9", "44.0.0", "43.0.0-beta", "43", "40.0.0", "41.1.0", "42.9.1", "43.8.9"} {
		cursorFixture(t, h, v)
		i := measuredBlob(t, h)
		ok := v == "40.0.0" || v == "41.1.0" || v == "42.9.1" || v == "43.8.9"
		if (i.Kind == scan.AgentCache) != ok || scan.AgentAllowed(h, i, "") != ok {
			t.Fatal(v, i)
		}
		if ok {
			fake := i
			fake.StorageKind = ""
			if scan.AgentAllowed(h, fake, "") {
				t.Fatal("missing blob kind")
			}
		}
	}
	i := measuredBlob(t, h)
	cursorFixture(t, h, "44.1.0")
	if scan.AgentAllowed(h, i, "") {
		t.Fatal("version changed")
	}
	cursorFixture(t, h, "43.0.0")
	for _, name := range []string{".DS_Store", "123", "notes", "aaaa1111-2222-1333-8444-555555555555", uuidDir + "/.DS_Store", uuidDir + "/auth.json", uuidDir + "/extra", uuidDir + "/1.db", uuidDir + "/link", uuidDir + "/2", uuidDir + "/3"} {
		p := filepath.Join(root, name)
		switch name {
		case uuidDir + "/2":
			must(t, os.Link(filepath.Join(root, uuidDir, "0"), p))
		case uuidDir + "/link":
			must(t, os.Symlink("0", p))
		case uuidDir + "/3", "aaaa1111-2222-1333-8444-555555555555":
			must(t, os.Mkdir(p, 0700))
		default:
			must(t, os.WriteFile(p, nil, 0600))
		}
		r := scan.Run(h, appdir.Config{}, nil)
		if len(r.Items) != 1 || r.Items[0].DeleteMode != scan.ReportOnly || r.Items[0].Protected == "" || r.Items[0].Rebuildable {
			t.Fatal(name, r.Items)
		}
		must(t, os.Remove(p))
	}
}
func TestBlobStage(t *testing.T) {
	old := blobRunning
	defer func() { blobRunning = old }()
	for _, mode := range []string{"ready", "running", "busy", "unknown", "protected", "write", "regenerate", "restart", "changed", "upgrade"} {
		t.Run(mode, func(t *testing.T) {
			h, root := blobFixture(t)
			cursorFixture(t, h, "43.8.9")
			running := mode == "running"
			blobRunning = func(context.Context) string {
				if running {
					return "Cursor 正在运行"
				}
				return ""
			}
			i := measuredBlob(t, h)
			policy := Policy{Home: h}
			ins := &Inspector{Policy: policy, paths: map[string]bool{root: mode == "busy"}, unknown: mode == "unknown"}
			if mode == "protected" {
				i.Protected = "白名单"
			}
			i.Protected = ins.Inspect(t.Context(), i)
			ins.Attach(&i)
			switch mode {
			case "running", "busy", "unknown", "protected":
				if i.BlobState != mode || i.DeleteMode != scan.ReportOnly || i.Protected == "" || i.Rebuildable {
					t.Fatal(i)
				}
				return
			}
			if i.BlobState != "ready" || i.DeleteMode != scan.Permanent {
				t.Fatal(i)
			}
			if mode == "changed" {
				must(t, os.WriteFile(filepath.Join(root, uuidDir, "1"), []byte("late"), 0600))
			}
			b := policy.NewBatch()
			b.read = func(context.Context, Policy) *Inspector { return ins }
			b.rename = func(r *os.Root, from, to string) error {
				if e := r.Rename(from, to); e != nil {
					return e
				}
				switch mode {
				case "write":
					must(t, r.WriteFile(filepath.Join(to, uuidDir, "private"), []byte("late"), 0600))
				case "restart":
					running = true
				case "regenerate":
					must(t, r.Mkdir(from, 0700))
				case "upgrade":
					cursorFixture(t, h, "44.0.0")
				}
				return nil
			}
			v := policy.applyBatch(t.Context(), i, (*os.Root).RemoveAll, b, func(Result) error { return nil })
			if mode == "ready" {
				if _, e := os.Stat(root); v.Error != "" || !os.IsNotExist(e) {
					t.Fatal(v)
				}
				return
			}
			if v.Error == "" {
				t.Fatal(mode)
			}
			if mode == "regenerate" {
				root = v.StagingPath
				if root == "" {
					t.Fatal(v)
				}
			}
			_, e := os.Stat(filepath.Join(root, uuidDir, "0"))
			must(t, e)
			if mode == "write" {
				_, e = os.Stat(filepath.Join(root, uuidDir, "private"))
				must(t, e)
			}
		})
	}
}

func TestFrameworkAliasAndHelpers(t *testing.T) {
	for _, name := range []string{"Cursor", "Cursor Helper (GPU)", "/Applications/Cursor.app/Contents/Frameworks/Cursor Helper (Renderer).app/Contents/MacOS/Cursor Helper (Renderer)"} {
		if !matchesProcess(name, "Cursor") {
			t.Fatal(name)
		}
	}
	h, _ := blobFixture(t)
	cursorFixture(t, h, "42.0.1")
	versions := filepath.Join(h, "Applications/Cursor.app/Contents/Frameworks/Electron Framework.framework/Versions")
	must(t, os.Symlink("B", filepath.Join(versions, "Current")))
	if i := measuredBlob(t, h); i.Kind != scan.AgentStorage {
		t.Fatal("non-active framework")
	}
}
