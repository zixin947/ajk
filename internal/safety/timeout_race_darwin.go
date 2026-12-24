//go:build race

package safety

import (
	"testing"
	"time"
)

// The race detector adds overhead while several test binaries concurrently
// read real lsof output. Keep both deadlines in sync and never change the
// budget for an application built with -race.
func init() {
	if testing.Testing() {
		occupancyTimeout = 15 * time.Second
	}
}
