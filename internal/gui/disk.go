package gui

import (
	"github.com/zixin947/ajk/internal/volume"
	"time"
)

type diskSpace = volume.Space

var readDisk = volume.Read

// Call under api.mu. Cache failed reads too.
func (a *api) disk(home string, refresh bool) *diskSpace {
	if refresh || time.Since(a.diskAt) >= time.Second {
		a.space = readDisk(home)
		a.diskAt = time.Now()
	}
	return a.space
}
