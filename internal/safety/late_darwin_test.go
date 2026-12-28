package safety

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
)

func TestLateEvidence(t *testing.T) {
	for _, mode := range []string{"parent", "intent", "trash", "staged", "collision", "none", "unreadable", "venv"} {
		t.Run(mode, func(t *testing.T) {
			h, e := filepath.EvalSymlinks(testenv.Home(t))
			must(t, e)
			project := filepath.Join(h, "code", "project")
			target := filepath.Join(project, "node_modules")
			manifest := filepath.Join(project, "package.json")
			if mode == "venv" {
				target = filepath.Join(project, ".venv")
				must(t, os.MkdirAll(filepath.Join(target, "bin"), 0700))
				for _, name := range []string{"bin/python", "bin/activate", "pyvenv.cfg"} {
					must(t, os.WriteFile(filepath.Join(target, name), nil, 0600))
				}
			} else {
				must(t, os.MkdirAll(target, 0700))
				data := "{}"
				if mode == "none" {
					data = "invalid"
				}
				must(t, os.WriteFile(manifest, []byte(data), 0600))
				must(t, os.WriteFile(filepath.Join(target, ".package-lock.json"), []byte("original"), 0600))
			}
			r := scan.RunWithDiscovery(h, appdir.Config{}, []string{filepath.Dir(project)}, false)
			if len(r.Items) != 1 {
				t.Fatal(r)
			}
			i := r.Items[0]
			i.RestoreProof = i.RecoveryProof()
			if i.RestoreProof == "" {
				t.Fatal("missing proof")
			}
			if mode == "trash" {
				i.DeleteMode = scan.Trash
			}
			batch := (Policy{Home: h, Roots: r.Roots}).NewBatch()
			recorded, renamed := false, false
			batch.rename = func(root *os.Root, src, dst string) error {
				if !recorded {
					t.Fatal("未记录意图")
				}
				must(t, root.Rename(src, dst))
				renamed = true
				switch mode {
				case "parent":
					must(t, os.Remove(manifest))
					must(t, os.Rename(project, project+".old"))
					must(t, os.Mkdir(project, 0700))
				case "collision":
					must(t, os.Mkdir(target, 0700))
					must(t, os.WriteFile(filepath.Join(target, "keep"), nil, 0600))
					fallthrough
				case "staged":
					must(t, os.Remove(manifest))
				case "none":
					must(t, os.WriteFile(manifest, []byte("{}"), 0600))
				case "unreadable":
					must(t, os.Chmod(manifest, 0))
				case "venv":
					must(t, os.WriteFile(filepath.Join(project, dst, "pyvenv.cfg"), []byte("edited"), 0600))
				}
				return nil
			}
			got := batch.DeleteRecorded(t.Context(), i, func(intent Result) error {
				f, e := os.Create(filepath.Join(h, "intent"))
				must(t, e)
				must(t, json.NewEncoder(f).Encode(intent))
				must(t, f.Sync())
				must(t, f.Close())
				recorded = true
				if mode == "intent" || mode == "trash" {
					must(t, os.Remove(manifest))
				}
				return nil
			})
			if !recorded || renamed != (mode != "intent" && mode != "trash") || got.Error == "" || got.Bytes != 0 {
				t.Fatalf("recorded=%v renamed=%v result=%+v", recorded, renamed, got)
			}
			if mode == "parent" {
				if !got.Unresolved || got.StagingPath != "" || !strings.Contains(got.Error, "暂存位置无法核实") {
					t.Fatal("仍报告失效位置", got)
				}
				matches, err := filepath.Glob(filepath.Join(project+".old", ".node_modules.ajk-deleting-*"))
				must(t, err)
				if len(matches) != 1 {
					t.Fatal(matches)
				}
				target = matches[0]
			} else if mode == "collision" {
				if got.StagingPath == "" || got.Skipped {
					t.Fatal(got)
				}
				_, e = os.Stat(filepath.Join(target, "keep"))
				must(t, e)
				target = got.StagingPath
			} else if !got.Skipped || got.StagingPath != "" || got.TrashPath != "" {
				t.Fatal(got)
			}
			if mode == "venv" {
				_, e = os.Stat(filepath.Join(target, "bin/python"))
				must(t, e)
				return
			}
			data, e := os.ReadFile(filepath.Join(target, ".package-lock.json"))
			must(t, e)
			if string(data) != "original" {
				t.Fatal("contents changed")
			}
		})
	}
}

func TestDependencyStagedSecret(t *testing.T) {
	h, e := filepath.EvalSymlinks(testenv.Home(t))
	must(t, e)
	project := filepath.Join(h, "code", "demo")
	target := filepath.Join(project, "node_modules")
	must(t, os.MkdirAll(target, 0700))
	must(t, os.WriteFile(filepath.Join(project, "package.json"), []byte("{}"), 0600))
	r := scan.RunWithDiscovery(h, appdir.Config{}, []string{filepath.Dir(project)}, false)
	i := r.Items[0]
	i.RestoreProof = i.RecoveryProof()
	batch := (Policy{Home: h, Roots: r.Roots}).NewBatch()
	batch.rename = func(root *os.Root, src, dst string) error {
		must(t, root.Rename(src, dst))
		path := filepath.Join(project, dst)
		must(t, os.WriteFile(filepath.Join(path, "late.key"), []byte("keep"), 0600))
		return os.Chtimes(path, i.Fingerprint.Modified, i.Fingerprint.Modified)
	}
	got := batch.DeleteRecorded(t.Context(), i, func(Result) error { return nil })
	if _, e := os.Stat(filepath.Join(target, "late.key")); e != nil || !got.Skipped || !strings.Contains(got.Error, "密钥") {
		t.Fatal(e, got)
	}
}

func TestBuildDatabaseLate(t *testing.T) {
	for _, mode := range []string{"late", "staged", "collision", "swift"} {
		t.Run(mode, func(t *testing.T) {
			h, e := filepath.EvalSymlinks(testenv.Home(t))
			must(t, e)
			project := filepath.Join(h, "code", "demo")
			name, manifest := ".next", "package.json"
			if mode == "swift" {
				name, manifest = ".build", "Package.swift"
			}
			target := filepath.Join(project, name)
			must(t, os.MkdirAll(target, 0700))
			must(t, os.WriteFile(filepath.Join(project, manifest), []byte("{}"), 0600))
			if mode == "swift" {
				must(t, os.WriteFile(filepath.Join(target, "build.db"), []byte("data"), 0600))
			}
			r := scan.RunWithDiscovery(h, appdir.Config{}, []string{filepath.Dir(project)}, false)
			if len(r.Items) != 1 || r.Items[0].Protected != "" {
				t.Fatal(r)
			}
			i := r.Items[0]
			add := func(dir string) {
				must(t, os.WriteFile(filepath.Join(dir, "keep.sqlite"), []byte("keep"), 0600))
				must(t, os.Chtimes(dir, i.Fingerprint.Modified, i.Fingerprint.Modified))
			}
			if mode == "late" {
				add(target)
			}
			b := (Policy{Home: h, Roots: r.Roots}).NewBatch()
			b.rename = func(root *os.Root, src, dst string) error {
				must(t, root.Rename(src, dst))
				if mode == "staged" || mode == "collision" {
					add(filepath.Join(project, dst))
				}
				if mode == "collision" {
					must(t, os.Mkdir(target, 0700))
					must(t, os.WriteFile(filepath.Join(target, "new"), nil, 0600))
				}
				return nil
			}
			got := b.DeleteRecorded(t.Context(), i, func(Result) error { return nil })
			if mode == "swift" {
				if got.Error != "" || got.Bytes != 4 {
					t.Fatal(got)
				}
				return
			}
			if !strings.Contains(got.Error, "数据库") {
				t.Fatal(got)
			}
			if mode == "collision" {
				if _, e := os.Stat(filepath.Join(target, "new")); e != nil {
					t.Fatal(e)
				}
				target = got.StagingPath
				again := scan.RunWithDiscovery(h, appdir.Config{}, []string{filepath.Dir(project)}, false)
				found := false
				for _, x := range again.Items {
					if x.Path == target && x.Protected != "" && !x.DefaultSelected {
						found = true
					}
				}
				if !found {
					t.Fatal(again)
				}
			}
			if _, e = os.Stat(filepath.Join(target, "keep.sqlite")); e != nil {
				t.Fatal(e)
			}
		})
	}
}
