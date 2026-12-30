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

func outputTime(info os.FileInfo) time.Time                                      { return info.ModTime() }
func folderActivity(_ []os.DirEntry, dir, _ time.Time, _ bool) (time.Time, bool) { return dir, false }
