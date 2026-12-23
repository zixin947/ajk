package gui

import (
	"slices"
	"strings"

	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/volume"
)

func init() { readDisks = drives }

// drives reads the drive of the home, where Windows itself usually is, and
// those with something to clean. A project can be on any drive, so the one of
// the home alone says little.
func drives(home string, items []scan.Item, before []*diskSpace) []*diskSpace {
	names := []string{volume.Drive(home)}
	add := func(name string) {
		if name != "" && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	for _, i := range items {
		if !scan.IsRecord(i) && i.Kind != scan.AgentFile {
			add(volume.Drive(i.Path))
		}
	}
	// What a clean-up emptied has nothing left to clean, and is still asked for.
	for _, d := range before {
		add(d.Name)
	}
	found := []*diskSpace{}
	for _, name := range names {
		if d := readDisk(name + `\`); d != nil {
			found = append(found, d)
		}
	}
	slices.SortFunc(found, func(a, b *diskSpace) int { return strings.Compare(a.Name, b.Name) })
	return found
}
