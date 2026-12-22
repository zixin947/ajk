package appdir

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
)

type Paths struct{ Config, Cache, State string }

// Resolve computes paths without creating directories.
func Resolve() (Paths, error) {
	exe, err := os.Executable()
	if err != nil {
		return Paths{}, err
	}
	return resolve(filepath.Dir(exe))
}

func resolve(dir string) (Paths, error) {
	data := filepath.Join(dir, "data")
	var dataBlocked bool
	for _, name := range []string{"data", ".portable"} {
		info, err := os.Stat(filepath.Join(dir, name))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return Paths{}, err
		}
		if name == "data" {
			dataBlocked = !info.IsDir()
			if dataBlocked {
				continue
			}
		} else if !info.Mode().IsRegular() {
			continue
		}
		if dataBlocked {
			return Paths{}, errors.New("portable data path is not a directory")
		}
		return Paths{filepath.Join(data, "config"), filepath.Join(data, "cache"), filepath.Join(data, "state")}, nil
	}
	config, err := xdg("XDG_CONFIG_HOME", ".config")
	if err != nil {
		return Paths{}, err
	}
	cache, err := xdg("XDG_CACHE_HOME", ".cache")
	if err != nil {
		return Paths{}, err
	}
	state, err := xdg("XDG_STATE_HOME", filepath.Join(".local", "state"))
	if err != nil {
		return Paths{}, err
	}
	return Paths{config, cache, state}, nil
}

func xdg(key, fallback string) (string, error) {
	base := os.Getenv(key)
	if !filepath.IsAbs(base) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, fallback)
	}
	return filepath.Join(base, "ajk"), nil
}

func LocalCLI(home string) string {
	name := "ajk"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(home, ".local", "bin", name)
}

func (p Paths) LastScan() string { return filepath.Join(p.Cache, "last-scan.json") }
