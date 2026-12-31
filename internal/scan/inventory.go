package scan

import (
	"path/filepath"
	"strings"
)

// Occupancy rows overlap existing cleanup targets. They are a separate
// view, never inputs to default selection, history, or reclaimable totals.
type Occupancy struct {
	Path    string      `json:"path"`
	Project string      `json:"project"`
	Reason  string      `json:"reason"`
	Bytes   int64       `json:"bytes"`
	Partial bool        `json:"partial,omitempty"`
	Members []Occupancy `json:"members,omitempty"`
}

var inventoryBases func(string) []string
var inventory func(*scanner)
var inventoryName func(string) bool
var holdLocation func(string, string) bool

func HeldLocation(home, path string) bool { return holdLocation != nil && holdLocation(home, path) }

func (s *scanner) collectReport(path string) {
	if s.preview == nil || inventoryName == nil || !inventoryName(strings.ToLower(path)) {
		return
	}
	s.mu.Lock()
	s.reports = append(s.reports, path)
	s.mu.Unlock()
}

// HeldItem keeps application data protected. Only a verified checkout below
// a dedicated T3 workspace container can override the blanket T3 rule.
func HeldItem(home string, i Item) bool {
	if !HeldLocation(home, i.Path) {
		return false
	}
	if i.Kind == Worktree && !i.Unattended && Linked(home, i.Project.Root, i.Path) {
		for _, name := range []string{"worktrees", "scratch"} {
			root := filepath.Join(home, ".t3", name)
			if i.Path != root && contains(root, i.Path) && !HeldLocation(root, i.Path) {
				return false
			}
		}
	}
	return true
}
