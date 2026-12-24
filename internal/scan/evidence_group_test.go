package scan

import (
	"bytes"
	"crypto/sha256"
	"hash"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/zixin947/ajk/internal/testenv"
)

// Mutate an earlier input when the later lockfile's contents reach the hash.
type evidenceWriter struct {
	hash.Hash
	change func()
}

func (w *evidenceWriter) Write(b []byte) (int, error) {
	if bytes.Equal(b, []byte("later lock")) && w.change != nil {
		w.change()
		w.change = nil
	}
	return w.Hash.Write(b)
}
func TestEvidenceGroup(t *testing.T) {
	for _, mode := range []string{"missing", "identity", "size", "mtime", "parent", "added", "same"} {
		t.Run(mode, func(t *testing.T) {
			h := testenv.Home(t)
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			p := filepath.Join(h, "p")
			must(os.Mkdir(p, 0700))
			m, l := filepath.Join(p, "package.json"), filepath.Join(p, "yarn.lock")
			must(os.WriteFile(m, []byte("{}"), 0600))
			must(os.WriteFile(l, []byte("later lock"), 0600))
			info, e := os.Stat(m)
			must(e)
			i := Item{Path: filepath.Join(p, "node_modules"), Kind: Dependency, ActivityRoot: p}
			i.Restore, i.RestoreCommand, i.RestoreDir = restore(i.Path, p)
			expected := i.RecoveryProof()
			if expected == "" {
				t.Fatal("没有依据")
			}
			w := &evidenceWriter{Hash: sha256.New(), change: func() {
				switch mode {
				case "missing":
					must(os.Remove(m))
				case "identity":
					must(os.Rename(m, m+".old"))
					must(os.WriteFile(m, []byte("{}"), 0600))
					must(os.Chtimes(m, info.ModTime(), info.ModTime()))
				case "size":
					must(os.WriteFile(m, []byte("{} "), 0600))
					must(os.Chtimes(m, info.ModTime(), info.ModTime()))
				case "mtime":
					later := info.ModTime().Add(2 * time.Second)
					must(os.Chtimes(m, later, later))
				case "parent":
					must(os.Rename(p, p+".old"))
					must(os.Mkdir(p, 0700))
					for _, name := range []string{"package.json", "yarn.lock"} {
						must(os.Link(filepath.Join(p+".old", name), filepath.Join(p, name)))
					}
				case "added":
					must(os.WriteFile(filepath.Join(p, "package-lock.json"), nil, 0600))
				}
			}}
			got, reason := i.recoveryEvidence(i.Path, w)
			if w.change != nil {
				t.Fatal("未进入第二份文件")
			}
			if mode == "same" {
				if got != expected || reason != "" {
					t.Fatal(reason)
				}
				return
			}
			if got != "" || reason == "" {
				t.Fatal("接受了已变化的恢复依据", mode)
			}
		})
	}
}
