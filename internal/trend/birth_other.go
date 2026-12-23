//go:build !darwin && !windows

package trend

import "time"

func createdAfter(string, time.Time) bool { return false }
