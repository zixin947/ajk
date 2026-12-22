//go:build !darwin

package scan

func localDirectory(string) error { return nil }
