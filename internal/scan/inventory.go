package scan

import "strings"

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
