package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type confirmEdit struct{ edit func() }

func (r *confirmEdit) Read(b []byte) (int, error) { r.edit(); return copy(b, "n\n1\n\nyes\n"), nil }

func TestEvidenceChoice(t *testing.T) {
	for _, mode := range []string{"none", "symlink", "large", "unreadable", "changed"} {
		t.Run(mode, func(t *testing.T) {
			f := setupClean(t)
			target := f.add("node_modules", ".package-lock.json", true)
			manifest := filepath.Join(f.root, "package.json")
			lock := filepath.Join(f.root, "package-lock.json")
			switch mode {
			case "none":
				mustClean(t, os.WriteFile(manifest, []byte("invalid"), 0600))
			case "symlink":
				mustClean(t, os.Symlink(manifest, lock))
			case "large":
				mustClean(t, os.WriteFile(lock, nil, 0600))
				mustClean(t, os.Truncate(lock, 65<<20))
			case "unreadable":
				mustClean(t, os.WriteFile(lock, nil, 0000))
			case "changed":
				var out bytes.Buffer
				code := runClean([]string{"--root", f.root, "--no-agent-roots"}, &confirmEdit{func() { mustClean(t, os.Remove(manifest)) }}, true, &out, &out)
				f.exists(target, true)
				if code != 0 || !strings.Contains(out.String(), "重新确认") {
					t.Fatal(code, out.String())
				}
				return
			}
			var p plan
			mustClean(t, json.Unmarshal([]byte(f.clean(0, "", "--dry-run", "--json")), &p))
			if mode == "large" || mode == "unreadable" {
				if len(p.Protected) != 1 || !strings.Contains(p.Protected[0].Protected, "无法核对") || len(p.Items) != 0 {
					t.Fatal("计划未提前保护", p.Protected)
				}
				return
			}
			if len(p.Items) != 1 {
				t.Fatal(p)
			}
			if mode == "none" {
				if p.Items[0].Restore != "none" || p.Items[0].Selected || p.Items[0].DefaultSelected {
					t.Fatal(p)
				}
				f.clean(0, "", "--safe", "--yes")
				f.exists(target, true)
			}
			f.clean(0, "", "--yes", "--id", p.Items[0].ID)
			f.exists(target, false)
		})
	}
}
