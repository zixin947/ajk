//go:build !darwin

package volume

func Read(string) *Space { return nil }
