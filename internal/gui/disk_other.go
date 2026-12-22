//go:build !darwin

package gui

func readDisk(string) *diskSpace { return nil }
