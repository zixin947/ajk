package appdir

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type Config struct {
	Roots []string `json:"roots"`
}

func (p Paths) ConfigFile() string { return filepath.Join(p.Config, "config.json") }
func (p Paths) ReadConfig() (Config, error) {
	var c Config
	data, err := os.ReadFile(p.ConfigFile())
	if errors.Is(err, os.ErrNotExist) {
		if _, e := os.Lstat(p.ConfigFile()); errors.Is(e, os.ErrNotExist) {
			return c, nil
		}
	}
	if err != nil {
		return c, err
	}
	var parsed *Config
	if err = json.Unmarshal(data, &parsed); err != nil {
		return c, err
	}
	if parsed == nil {
		return c, errors.New("invalid null config")
	}
	for _, r := range parsed.Roots {
		if !filepath.IsAbs(r) {
			return c, fmt.Errorf("expected absolute root: %q", r)
		}
	}
	return *parsed, nil
}

// SaveConfig is never called by scan.
func (p Paths) SaveConfig(c Config) error {
	if err := os.MkdirAll(p.Config, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(p.Config, ".config-*")
	if err != nil {
		return err
	}
	err = json.NewEncoder(f).Encode(c)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), p.ConfigFile())
}

func ScanRoots(home string) []string {
	var roots []string
	for _, name := range []string{"code", "Code", "Projects", "projects", "dev", "src", "GitHub", "github", "workspace", "Developer"} {
		roots = append(roots, filepath.Join(home, name))
	}
	return roots
}
