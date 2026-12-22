package scan

import (
	"crypto/sha256"
	"fmt"
	"github.com/zixin947/ajk/internal/agent"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

const AgentTemp Kind = "agent-temp"

var sessionID = regexp.MustCompile("^" + agent.UUID + "$")

func realDir(p string) bool {
	f, e := os.Lstat(p)
	if e != nil || !f.IsDir() {
		return false
	}
	r, e := filepath.EvalSymlinks(p)
	return e == nil && r == p
}
func ClaudeSessionRecord(home, path string) string {
	return filepath.Join(home, ".claude/projects", filepath.Base(filepath.Dir(path)), filepath.Base(path)+".jsonl")
}
func TempIdle(agent string) time.Duration {
	if agent == "t3" {
		return 30 * 24 * time.Hour
	}
	return 7 * 24 * time.Hour
}
func ValidTemp(home string, i Item) bool {
	h, e := filepath.EvalSymlinks(home)
	if e != nil || i.Kind != AgentTemp || i.DeleteMode != Trash || i.LastActivity.IsZero() || time.Since(i.LastActivity) <= TempIdle(i.Agent) || !realDir(i.Path) {
		return false
	}
	if i.Agent == "t3" {
		return filepath.Dir(i.Path) == filepath.Join(h, ".t3/scratch")
	}
	if i.Agent != "claudecode" || !sessionID.MatchString(filepath.Base(i.Path)) || !ownedSession(claudeRoot(h), i.Path) {
		return false
	}
	record := ClaudeSessionRecord(h, i.Path)
	real, e := filepath.EvalSymlinks(record)
	if e != nil || real != record {
		return false
	}
	f, e := os.Lstat(record)
	return e == nil && f.Mode().IsRegular() && time.Since(f.ModTime()) > TempIdle(i.Agent)
}
func (s *scanner) temps() {
	h, e := filepath.EvalSymlinks(s.home)
	if e != nil {
		return
	}
	for _, plugin := range s.plugins {
		root := filepath.Join(h, ".t3/scratch")
		switch plugin.ID {
		case "claudecode":
			root = claudeRoot(h)
			if !ownedDir(root) {
				continue
			}
		case "t3":
		default:
			continue
		}
		if !realDir(root) {
			continue
		}
		add := func(path string) {
			if !realDir(path) {
				return
			}
			i := Item{Kind: AgentTemp, DeleteMode: Trash, Path: path, Agent: plugin.ID, ID: fmt.Sprintf("%x", sha256.Sum256([]byte(path)))}
			if plugin.ID == "t3" {
				i.Notice = "绑定它的 T3 会话可能无法继续"
			} else {
				if !sessionID.MatchString(filepath.Base(path)) || !ownedSession(root, path) {
					return
				}
				i.Session = filepath.Base(path)
				for _, v := range s.result.Items {
					if v.Path == ClaudeSessionRecord(h, path) {
						i.Project = v.Project
						break
					}
				}
			}
			s.add(i)
		}
		entries, e := os.ReadDir(root)
		if e != nil {
			s.warn(e)
			continue
		}
		for _, d := range entries {
			if !d.IsDir() {
				continue
			}
			p := filepath.Join(root, d.Name())
			if plugin.ID == "t3" {
				add(p)
				continue
			}
			if !ownedDir(p) {
				continue
			}
			children, e := os.ReadDir(p)
			if e != nil {
				s.warn(e)
				continue
			}
			for _, c := range children {
				if c.IsDir() {
					add(filepath.Join(p, c.Name()))
				}
			}
		}
	}
}
func ownedSession(root, p string) bool {
	parent := filepath.Dir(p)
	return root != "" && filepath.Dir(parent) == root && ownedDir(root) && ownedDir(parent) && ownedDir(p)
}
