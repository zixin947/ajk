package trash

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// Move is a low-level operation. The caller must authorize the target first.
func Move(path string) (string, error) { return MoveRecorded(path, func(string) error { return nil }) }

// MoveRecorded publishes the actual destination before moving the source.
func MoveRecorded(path string, before func(string) error) (string, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || filepath.Dir(path) == path || strings.ContainsAny(path, "\x00*?") {
		return "", errors.New("invalid trash source")
	}
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.IsDir() && !info.Mode().IsRegular() {
		return "", errors.New("unsupported trash source")
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	current, err := os.Lstat(real)
	if err != nil {
		return "", err
	}
	if !os.SameFile(info, current) {
		return "", errors.New("trash source changed")
	}
	return move(real, before)
}
