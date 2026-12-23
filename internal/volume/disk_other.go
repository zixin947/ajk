//go:build !darwin && !windows

package volume

func Read(string) *Space { return nil }
