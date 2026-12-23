//go:build !darwin

package trend

import "time"

func createdAfter(string, time.Time) bool { return false }
