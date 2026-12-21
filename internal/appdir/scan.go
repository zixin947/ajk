package appdir

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type Config struct {
	extra map[string]json.RawMessage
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
	if err := json.Unmarshal(data, &parsed.extra); err != nil {
		return c, err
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
	fields := c.extra
	if fields == nil {
		fields = make(map[string]json.RawMessage)
	}
	fields["roots"], err = json.Marshal(c.Roots)
	if err == nil {
		err = json.NewEncoder(f).Encode(fields)
	}
	if err == nil {
		err = f.Sync()
	}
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
