package gui

import "time"

type diskSpace struct {
	Free  uint64 `json:"free"`
	Total uint64 `json:"total"`
}

// Call under api.mu. Cache failed reads too.
func (a *api) disk(home string, refresh bool) *diskSpace {
	if refresh || time.Since(a.diskAt) >= time.Second {
		a.space = readDisk(home)
		a.diskAt = time.Now()
	}
	return a.space
}
