//go:build !darwin

package scan

import "os"

var sourceEntries = os.ReadDir

func localDirectory(string) error { return nil }
