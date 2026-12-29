//go:build !darwin

package scan

import (
	"context"
	"os"
	"time"
)

func sourceContext(_ context.Context, path string) ([]os.DirEntry, error) { return os.ReadDir(path) }

func localDirectory(string) error { return nil }
func sameVolume(a, b string) bool { return false }

func finderActivity(_ string, dir, _ time.Time) (time.Time, bool) { return dir, false }
