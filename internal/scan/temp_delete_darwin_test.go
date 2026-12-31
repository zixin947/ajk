package scan_test

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/clean"
	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/testenv"
)

func TestTempDelete(t *testing.T) {
	home := testenv.Home(t)
	i, file := scan.TempFixture(t)

	p := safety.Policy{Home: home}
	i.LastActivity = i.LastActivity.Add(-10 * 24 * time.Hour)
	i.ProjectActivity = i.LastActivity.UTC().Format(time.RFC3339Nano)
	r := scan.Result{Items: []scan.Item{i}}
	r.InteractiveDefaults(nil)
	if clean.SafeDefault(r.Items[0]) || !r.Items[0].DefaultSelected || i.DefaultSelected {
		t.Fatal("defaults")
	}
	cmd := exec.Command("/bin/sleep", "30")
	cmd.Dir = i.ActivityRoot
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	blocked := p.Delete(t.Context(), i)
	cmd.Process.Kill()
	cmd.Wait()
	if blocked.Error == "" {
		t.Fatal("busy directory removed")
	}
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	blocked = p.Delete(t.Context(), i)
	f.Close()
	if blocked.Error == "" {
		t.Fatal("open file removed")
	}
	result := p.NewBatch().Delete(t.Context(), r.Items[0])
	if result.Error != "" {
		t.Fatal(result)
	}
	if _, err := os.Stat(i.Path); !os.IsNotExist(err) {
		t.Fatal("not removed")
	}
	if b, err := os.ReadFile(file); err != nil || string(b) != "report" {
		t.Fatal("lost report")
	}
}

func TestTempLateChange(t *testing.T) {
	home := testenv.Home(t)
	i, file := scan.TempFixture(t)

	p := safety.Policy{Home: home}
	changed := false
	result := p.NewBatch().DeleteRecorded(t.Context(), i, func(safety.Result) error {
		changed = true
		return os.WriteFile(file, []byte("unique"), 0600)
	})
	if !changed || result.Error == "" {
		t.Fatal(result)
	}
	if _, err := os.Stat(i.Path); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(file); err != nil || string(b) != "unique" {
		t.Fatal("late write lost")
	}
}

func TestTempMixedDelete(t *testing.T) {
	items, root, outside := scan.MixedItems(t, 1)
	batch := (safety.Policy{Home: os.Getenv("HOME")}).NewBatch()
	deleted := 0
	for _, i := range items {
		if i.TempKind == "uv-wheel" || i.TempKind == "npm-content" {
			if r := batch.Delete(t.Context(), i); r.Error != "" {
				t.Fatal(r.Error)
			}
			deleted++
		}
	}
	if deleted != 2 {
		t.Fatal(deleted)
	}
	for _, p := range []string{outside, filepath.Join(root, "notes/report.png"), filepath.Join(root, "scripts/run.sh")} {
		if b, e := os.ReadFile(p); e != nil || string(b) != "keep" && string(b) != "demo" {
			t.Fatal("lost file", p)
		}
	}
}

func TestTempGroupDeleteIndependently(t *testing.T) {
	items, root := scan.GroupFixture(t)
	p := clean.Plan{}
	for _, i := range items {
		p.Items = append(p.Items, clean.Choice{Item: i, Selected: true})
	}
	p.Total()
	rows, _ := clean.DisplayChoices(p.Items)
	if len(rows) != 1 || rows[0].Size.Estimate() != p.PlannedBytes {
		t.Fatal("incorrect group size")
	}
	file := filepath.Join(items[0].Path, "report.png")
	if e := os.WriteFile(file, []byte("keep"), 0600); e != nil {
		t.Fatal(e)
	}
	batch := (safety.Policy{Home: os.Getenv("HOME")}).NewBatch()
	if r := batch.Delete(t.Context(), items[0]); r.Error == "" {
		t.Fatal("changed block deleted")
	}
	if r := batch.Delete(t.Context(), items[1]); r.Error != "" {
		t.Fatal(r.Error)
	}
	if b, e := os.ReadFile(file); e != nil || string(b) != "keep" {
		t.Fatal("changed block lost")
	}
	if _, e := os.Stat(items[1].Path); !os.IsNotExist(e) {
		t.Fatal("sibling not deleted")
	}
	if _, e := os.Stat(root); e != nil {
		t.Fatal(e)
	}
}

func TestReviewActualDelete(t *testing.T) {
	for _, rel := range []string{"key.pem", "data.sqlite", ".env", "screen.PNG", "scripts/publish.sh", "index.js", "extra.js", "unrelated.ts", "secrets.json", "photo.webp", "notes.md", "config.yaml", "payload.bin", "README", "lib/custom.py", "images/draft.svg", "id_rsa", "report.pdf", "uv/demo/report.py", "uv/demo.dist-info/notes.txt", "uv/demo/extra.so", "uv/demo/extra.pyc"} {
		t.Run(rel, func(t *testing.T) {
			path := "home/code/node_modules/demo/" + rel
			if len(rel) > 3 && rel[:3] == "uv/" {
				path = "uv/archive-v0/abc/" + rel[3:]
			}
			items, file := scan.ReviewTargets(t, path)
			before, e := os.ReadFile(file)
			if e != nil {
				t.Fatal(e)
			}
			batch := (safety.Policy{Home: os.Getenv("HOME")}).NewBatch()
			for _, v := range items {
				result := batch.Delete(t.Context(), v)
				if result.Error != "" {
					t.Fatal(result.Error)
				}
				if _, err := os.Stat(v.Path); !os.IsNotExist(err) {
					t.Fatal("sibling was not deleted")
				}
			}
			if b, e := os.ReadFile(file); e != nil || !bytes.Equal(b, before) || len(items) != 1 {
				t.Fatal("unproven file eligible or deleted", e)
			}
		})
	}
}

func TestInstallationDelete(t *testing.T) {
	for kind, cases := range map[string][]string{"node": {"missing", "tamper", "hidden", "prefix", "custom", "empty"}, "venv": {"record", "link", "pyc", "activate"}, "go": {"id", "width"}} {
		for _, change := range append(cases, "", "extra", "overwrite", "renamed", "secret/.env", "secret/key.pem", "secret/data.sqlite-wal", "late") {
			t.Run(kind+"/"+change, func(t *testing.T) {
				items, dir := scan.InstallationFixture(t, kind, change)
				if change == "renamed" || strings.HasPrefix(change, "secret/") {
					if len(items) != 0 {
						t.Fatal("sensitive block offered")
					}
					return
				}
				if len(items) != 1 {
					t.Fatalf("got %d", len(items))
				}
				i := items[0]
				p := safety.Policy{Home: os.Getenv("HOME")}
				if change == "late" {
					result := p.NewBatch().DeleteRecorded(t.Context(), i, func(safety.Result) error { return os.WriteFile(filepath.Join(dir, ".env"), []byte("keep"), 0600) })
					if result.Error == "" {
						t.Fatal("late write lost")
					}
					if _, e := os.Stat(filepath.Join(dir, ".env")); e != nil {
						t.Fatal(e)
					}
					return
				}
				if change != "" {
					if i.DeleteMode != scan.Trash || i.DefaultSelected || i.Rebuildable || !strings.Contains(i.Notice, "没法确认") {
						t.Fatal("unsafe default")
					}
					forged := i
					forged.DeleteMode = scan.Permanent
					forged.Rebuildable = true
					if p.Delete(t.Context(), forged).Error == "" {
						t.Fatal("escalated to permanent")
					}
				} else if i.DeleteMode != scan.Permanent || !i.Rebuildable {
					t.Fatal(i.Notice)
				}
				r := p.Delete(t.Context(), i)
				if r.Error != "" {
					t.Fatal(r.Error)
				}
				if _, e := os.Stat(dir); !os.IsNotExist(e) {
					t.Fatal("not removed")
				}
				if change != "" {
					if _, e := os.Stat(r.TrashPath); e != nil {
						t.Fatal("not recoverable", e)
					}
				} else if r.TrashPath != "" {
					t.Fatal("unexpected trash")
				}
			})
		}
	}
}

func TestTempBinDeclarations(t *testing.T) {
	for _, mode := range []string{"bin-map", "bin-string", "bin-dir", "wrong-command", "wrong-target"} {
		t.Run(mode, func(t *testing.T) {
			items, _ := scan.InstallationFixture(t, "node", mode)
			if len(items) != 1 {
				t.Fatal("missing block")
			}
			i := items[0]
			manual := strings.HasPrefix(mode, "wrong-")
			if (i.DeleteMode == scan.Trash) != manual {
				t.Fatal("unexpected mode", i.DeleteMode)
			}
			r := (safety.Policy{Home: os.Getenv("HOME")}).Delete(t.Context(), i)
			if r.Error != "" {
				t.Fatal(r.Error)
			}
			if manual {
				if _, e := os.Readlink(filepath.Join(r.TrashPath, ".bin/pkg")); e != nil {
					t.Fatal(e)
				}
			}
		})
	}
}

func TestConcurrentCreatorDelete(t *testing.T) {
	for _, mode := range []string{"move-du-tree", "move-du-tree", "python-ls-tree", "python-du-tree", "direct-tree", "python-tree", "python-first-tree", "external-tree", "python-list-tree", "printed-tree", "silent-tree", "listing", "masked", "control"} {
		t.Run(mode, func(t *testing.T) {
			items, file := scan.ConcurrentFixture(t, mode)
			for _, i := range items {
				if !i.DefaultSelected {
					t.Fatal("unexpected manual item")
				}
				if r := (safety.Policy{Home: os.Getenv("HOME")}).Delete(t.Context(), i); r.Error != "" {
					t.Fatal(r.Error)
				}
			}
			b, e := os.ReadFile(file)
			if mode == "control" {
				if len(items) != 1 || !os.IsNotExist(e) {
					t.Fatal("control not removed")
				}
			} else if len(items) != 0 || e != nil || string(b) != "demo" {
				t.Fatal("concurrent cache lost")
			}
		})
	}
}

func TestUnknownCacheDelete(t *testing.T) {
	items, file := scan.UnknownFixture(t, "clean")
	if len(items) != 1 {
		t.Fatal(len(items))
	}
	i := items[0]
	if !i.DefaultSelected || !i.InteractiveOnly || clean.SafeDefault(i) || i.Agent != "" || i.Session != "" || i.DeleteMode != scan.Permanent {
		t.Fatal("unexpected policy")
	}
	p := safety.Policy{Home: os.Getenv("HOME")}
	f, e := os.Open(file)
	if e != nil {
		t.Fatal(e)
	}
	r := p.Delete(t.Context(), i)
	f.Close()
	if r.Error == "" {
		t.Fatal("busy cache removed")
	}
	unattended := i
	unattended.Unattended = true
	if p.Delete(t.Context(), unattended).Error == "" {
		t.Fatal("unattended")
	}
	if r = p.Delete(t.Context(), i); r.Error != "" {
		t.Fatal(r.Error)
	}
	if _, e := os.Stat(file); !os.IsNotExist(e) {
		t.Fatal(e)
	}
}

func TestUnknownChanged(t *testing.T) {
	items, file := scan.UnknownFixture(t, "clean")
	if len(items) != 1 {
		t.Fatal(len(items))
	}
	if e := os.WriteFile(file, []byte("edit"), 0600); e != nil {
		t.Fatal(e)
	}
	if r := (safety.Policy{Home: os.Getenv("HOME")}).Delete(t.Context(), items[0]); r.Error == "" {
		t.Fatal("changed cache removed")
	}
	if b, e := os.ReadFile(file); e != nil || string(b) != "edit" {
		t.Fatal(e)
	}
}

func TestExtraDataDelete(t *testing.T) {
	for _, mode := range []string{"fork", "xattr", "dir-attr", "root-attr"} {
		t.Run(mode, func(t *testing.T) {
			items, file := scan.UnknownFixture(t, mode)
			for _, item := range items {
				if item.DefaultSelected {
					(safety.Policy{Home: os.Getenv("HOME")}).Delete(t.Context(), item)
				}
			}
			if _, e := os.Stat(file); e != nil || len(items) > 0 {
				t.Fatal("unverified data exposed", e)
			}
		})
	}
}

func TestTempAliasService(t *testing.T) {
	for _, kind := range []string{"block", "whole"} {
		for _, mode := range []string{"absolute", "relative", "single", "option"} {
			for _, name := range []string{"alias", "my alias"} {
				for _, link := range []string{"real", "link"} {
					t.Run(kind+"/"+mode+"/"+name+"/"+link, func(t *testing.T) {
						items, file := scan.UnknownFixture(t, "space")
						if kind == "whole" {
							rows, root := scan.WholeFixture(t, "space")
							items = rows[1:]
							file = filepath.Join(root, "run.sh")
						}
						home := os.Getenv("HOME")
						root := items[0].ActivityRoot
						dir := filepath.Dir(root)
						path := root
						if link == "link" {
							dir = home
							path = filepath.Join(home, name)
							if e := os.Symlink(root, path); e != nil {
								t.Fatal(e)
							}
						} else if name == "my alias" {
							// A real directory with spaces inside the temporary tree.
							path = filepath.Join(root, name)
							dir = root
						}
						rel, _ := filepath.Rel(path, file)
						if link == "link" {
							rel, _ = filepath.Rel(root, file)
						}
						arg := path
						switch mode {
						case "relative":
							arg = "./" + filepath.Base(path)
						case "single":
							arg = filepath.Base(path)
						case "option":
							arg = "--cache=" + filepath.Base(path)
						}
						cmd := exec.Command("/bin/bash", "-c", `p="${1#--cache=}/$2"; cat "$p" >/dev/null || exit 1; echo ready; read line; cat "$p" >/dev/null`, "service", arg, rel)
						cmd.Dir = dir
						in, _ := cmd.StdinPipe()
						out, _ := cmd.StdoutPipe()
						if e := cmd.Start(); e != nil {
							t.Fatal(e)
						}
						defer in.Close()
						buf := make([]byte, 6)
						_, err := out.Read(buf)
						time.Sleep(200 * time.Millisecond)
						r := (safety.Policy{Home: home}).Delete(t.Context(), items[0])
						in.Close()
						e := cmd.Wait()
						if err != nil || string(buf) != "ready\n" || e != nil || r.Error == "" {
							t.Fatal(e, r.Error)
						}
					})
				}
			}
		}
	}
}

func TestWholeTrash(t *testing.T) {
	for _, mode := range []string{"only", "both", "change", "busy", "failure", "auto", "tamper", "between"} {
		t.Run(mode, func(t *testing.T) {
			items, root := scan.WholeFixture(t, mode)
			if len(items) != 2 {
				t.Fatal(len(items))
			}
			block, whole := items[0], items[1]
			h := whole.TempContents
			if !whole.TempRemainder() || whole.DefaultSelected || whole.DeleteMode != scan.Trash || clean.SafeDefault(whole) || h == nil || !h.Sensitive || !h.Git || !h.Database || !h.Reports || !h.Scripts {
				t.Fatal("missing warnings or unsafe defaults")
			}
			policy := safety.Policy{Home: os.Getenv("HOME")}
			note := filepath.Join(root, "notes.md")
			switch mode {
			case "change":
				if e := os.WriteFile(note, []byte("changed"), 0600); e != nil {
					t.Fatal(e)
				}
			case "busy":
				f, e := os.Open(note)
				if e != nil {
					t.Fatal(e)
				}
				defer f.Close()
			case "failure":
				if e := os.WriteFile(filepath.Join(policy.Home, ".Trash"), []byte("block"), 0600); e != nil {
					t.Fatal(e)
				}
			case "auto":
				whole.Unattended = true
			case "tamper":
				whole.DeleteMode = scan.Permanent
				whole.Rebuildable = true
			}
			if mode == "both" || mode == "between" {
				paths, e := appdir.Resolve()
				if e != nil {
					t.Fatal(e)
				}
				p := clean.Plan{Items: []clean.Choice{{Item: whole, Selected: true}, {Item: block, Selected: true}}}
				p.RunID = "whole-test"
				p.Total()
				if e = p.Execute(t.Context(), paths, policy, io.Discard, func(c clean.Choice) {
					if mode == "between" && c.ID == block.ID {
						if err := os.WriteFile(note, []byte("changed"), 0600); err != nil {
							t.Fatal(err)
						}
					}
				}); e != nil {
					t.Fatal(e)
				}
				if p.Items[0].ID != block.ID || p.Items[0].Result.Error != "" {
					t.Fatal(p.Items[0].Result)
				}
				if mode == "between" {
					if _, e := os.Stat(note); e != nil {
						t.Fatal(e)
					}
					return
				}
				r := p.Items[1].Result
				if r.Error != "" {
					t.Fatal(r.Error)
				}
				if e = os.Rename(r.TrashPath, root); e != nil {
					t.Fatal(e)
				}
				if _, e = os.Stat(block.Path); !os.IsNotExist(e) {
					t.Fatal("block not removed")
				}
			} else {
				r := policy.Delete(t.Context(), whole)
				if mode == "only" {
					if r.Error != "" || r.TrashPath == "" {
						t.Fatal(r.Error)
					}
					if e := os.Rename(r.TrashPath, root); e != nil {
						t.Fatal(e)
					}
				} else if r.Error == "" {
					t.Fatal("unguarded move")
				}
				if _, e := os.Stat(block.Path); e != nil {
					t.Fatal(e)
				}
			}
			if _, e := os.Stat(note); e != nil {
				t.Fatal(e)
			}
		})
	}
}
