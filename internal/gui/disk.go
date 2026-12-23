package gui

import (
	"time"

	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/volume"
)

type diskSpace = volume.Space

var readDisk = volume.Read

// readDisks reads every drive that matters, by name. nil where all is on one
// disk. before is what a clean-up started with.
var readDisks func(home string, items []scan.Item, before []*diskSpace) []*diskSpace

// Call under api.mu. Cache failed reads too.
func (a *api) disk(home string, refresh bool) *diskSpace {
	// Which drives matter depends on the result.
	moved := readDisks != nil && a.spacesOf != a.result
	if refresh || moved || time.Since(a.diskAt) >= time.Second {
		if readDisks == nil {
			a.space = readDisk(home)
		} else {
			a.readSpaces(home)
		}
		a.diskAt = time.Now()
	}
	return a.space
}

// readSpaces keeps the tightest drive as the disk, which sets the mood.
func (a *api) readSpaces(home string) {
	var items []scan.Item
	if a.result != nil {
		items = a.result.Items
	}
	before, _ := a.run["disksBefore"].([]*diskSpace)
	a.space, a.spaces, a.spacesOf = nil, readDisks(home, items, before), a.result
	for _, d := range a.spaces {
		if a.space == nil || d.Strain > a.space.Strain {
			a.space = d
		}
	}
}

// addDisks names the drives in an answer where there is more than one. Call
// after disk.
func (a *api) addDisks(answer object, key string) {
	if len(a.spaces) > 1 {
		answer[key] = a.spaces
	}
}
