package scan

import (
	"crypto/sha256"
	"os"
	"path/filepath"
	"testing"
)

func TestWindowsLockAddedWithUnchangedDirectoryTime(t *testing.T) {
	// A new bun.lock does not outrank yarn.lock. Comparing only the chosen
	// restore command would miss it, unlike a new package-lock.json.
	for _, name := range []string{"package-lock.json", "bun.lock", "unrelated.txt"} {
		t.Run(name, func(t *testing.T) {
			p := sandbox(t)
			write(t, filepath.Join(p, "package.json"), "{}")
			write(t, filepath.Join(p, "yarn.lock"), "later lock")
			item := Item{Path: filepath.Join(p, "node_modules"), Kind: Dependency, ActivityRoot: p}
			item.Restore, item.RestoreCommand, item.RestoreDir = restore(item.Path, p)
			before := item.RecoveryProof()
			parent, err := os.Stat(p)
			if err != nil || before == "" {
				t.Fatal(err, before)
			}
			w := &evidenceWriter{Hash: sha256.New()}
			w.change = func() {
				write(t, filepath.Join(p, name), "")
				w.afterClose = func() {
					if err := os.Chtimes(p, parent.ModTime(), parent.ModTime()); err != nil {
						t.Fatal(err)
					}
				}
			}
			got, reason := item.recoveryEvidence(item.Path, w)
			if w.change != nil || w.afterClose != nil {
				t.Fatal("did not exercise the timestamp race")
			}
			if name == "unrelated.txt" {
				if got != before || reason != "" {
					t.Fatal(got, reason)
				}
			} else if got != "" || reason == "" {
				t.Fatal("accepted a changed lockfile set", name)
			}
		})
	}
}
