package scan

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"
)

const AgentTemp Kind = "agent-temp"

func realDir(p string) bool {
	f, e := os.Lstat(p)
	if e != nil || !f.IsDir() {
		return false
	}
	r, e := filepath.EvalSymlinks(p)
	return e == nil && r == p
}
func TempIdle(string) time.Duration { return 30 * 24 * time.Hour }
func ValidTemp(home string, i Item) bool {
	h, e := filepath.EvalSymlinks(home)
	if e != nil || i.Kind != AgentTemp || i.DeleteMode != Trash || i.LastActivity.IsZero() || time.Since(i.LastActivity) <= TempIdle(i.Agent) || !realDir(i.Path) {
		return false
	}
	return i.Agent == "t3" && filepath.Dir(i.Path) == filepath.Join(h, ".t3/scratch")
}
func (s *scanner) temps() {
	h, e := filepath.EvalSymlinks(s.home)
	if e != nil {
		return
	}
	root := filepath.Join(h, ".t3/scratch")
	for _, plugin := range s.plugins {
		if plugin.ID != "t3" || !realDir(root) {
			continue
		}
		entries, e := os.ReadDir(root)
		if e != nil {
			s.warn(e)
			return
		}
		for _, d := range entries {
			if !d.IsDir() {
				continue
			}
			path := filepath.Join(root, d.Name())
			if !realDir(path) {
				continue
			}
			s.add(Item{Kind: AgentTemp, DeleteMode: Trash, Path: path, Agent: "t3", ID: fmt.Sprintf("%x", sha256.Sum256([]byte(path))), Notice: "绑定它的 T3 会话可能无法继续"})
		}
	}
}
func (r *Result) HideProtectedTemps() {
	n := len(r.Items)
	r.Items = slices.DeleteFunc(r.Items, func(i Item) bool { return i.Kind == AgentTemp && (i.Agent != "t3" || i.Protected != "") })
	if len(r.Items) != n {
		r.Recount()
	}
}
