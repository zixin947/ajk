package appdir

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type Protection struct {
	Paths    []string `json:"paths"`
	Projects []string `json:"projects"`
}

func (p Paths) HistoryFile() string { return filepath.Join(p.State, "history.jsonl") }

type AutoClean struct {
	Enabled      bool `json:"enabled"`
	IntervalDays int  `json:"intervalDays"`
	IdleDays     int  `json:"idleDays"`
}

func (a AutoClean) Valid() bool {
	return a.IntervalDays >= 1 && a.IntervalDays <= 3650 && a.IdleDays >= 7 && a.IdleDays <= 3650
}
func (p Paths) AutoFile() string { return filepath.Join(p.State, "auto.json") }

type Updates struct {
	Auto bool `json:"auto"`
}
type Preferences struct {
	ManualTools     []string        `json:"manualTools,omitempty"`
	PersonalFolders bool            `json:"personalFolders,omitempty"`
	Updates         Updates         `json:"updates"`
	AutoClean       AutoClean       `json:"autoClean"`
	Language        string          `json:"language"`
	Theme           string          `json:"theme"`
	Agents          map[string]bool `json:"agents"`
	Reminder        Reminder        `json:"reminder"`
}
type Reminder struct {
	LowDisk   bool  `json:"lowDisk"`
	Enabled   bool  `json:"enabled"`
	Interval  int   `json:"intervalHours"`
	Threshold int64 `json:"thresholdBytes"`
}

func Defaults() Preferences {
	return Preferences{[]string{}, false, Updates{true}, AutoClean{false, 7, 14}, "system", "system", map[string]bool{}, Reminder{LowDisk: true, Enabled: true, Interval: 24, Threshold: 10000000000}}
}

type Config struct {
	Preferences Preferences `json:"preferences"`
	Protect     Protection  `json:"protect"`
	extra       map[string]json.RawMessage
	Roots       []string `json:"roots"`
}

func (p Paths) ConfigFile() string { return filepath.Join(p.Config, "config.json") }

func (p Paths) ReadConfig() (Config, error) {
	c := Config{Preferences: Defaults()}
	data, err := os.ReadFile(p.ConfigFile())
	if errors.Is(err, os.ErrNotExist) {
		if _, e := os.Lstat(p.ConfigFile()); errors.Is(e, os.ErrNotExist) {
			return c, nil
		}
	}
	if err != nil {
		return c, err
	}
	parsed := &Config{Preferences: Defaults()}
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
	if raw, ok := parsed.extra["protect"]; ok {
		var fields map[string]json.RawMessage
		if json.Unmarshal(raw, &fields) != nil || fields == nil {
			return c, errors.New("invalid protect config")
		}
		for _, key := range []string{"paths", "projects"} {
			if string(fields[key]) == "null" {
				return c, errors.New("invalid protect list")
			}
		}
	}
	for _, list := range [][]string{parsed.Protect.Paths, parsed.Protect.Projects} {
		for _, path := range list {
			if !filepath.IsAbs(path) || filepath.Clean(path) != path || strings.ContainsRune(path, 0) {
				return c, errors.New("invalid protected path")
			}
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
	defer os.Remove(f.Name())
	fields := c.extra
	if fields == nil {
		fields = make(map[string]json.RawMessage)
	}
	if raw, ok := fields["protect"]; ok || c.Protect.Paths != nil || c.Protect.Projects != nil {
		protected := map[string]json.RawMessage{}
		if ok {
			if err := json.Unmarshal(raw, &protected); err != nil {
				f.Close()
				return err
			}
		}
		protected["paths"], _ = json.Marshal(append([]string{}, c.Protect.Paths...))
		protected["projects"], _ = json.Marshal(append([]string{}, c.Protect.Projects...))
		fields["protect"], err = json.Marshal(protected)
	}
	if err == nil {
		fields["roots"], err = json.Marshal(c.Roots)
		if c.Preferences.Language != "" {
			fields["preferences"], err = mergeSettings(fields["preferences"], c.Preferences)
		}
	}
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
	prev, e := p.ReadConfig()
	if e != nil {
		return e
	}
	if prev.Scope() != c.Scope() {
		if e := os.Rename(p.AutoFile(), p.AutoFile()+".schedule"); e != nil && !os.IsNotExist(e) {
			return e
		}
	}
	return os.Rename(f.Name(), p.ConfigFile())
}

func (c Config) Scope() string {
	b, _ := json.Marshal([]any{c.Preferences.AutoClean, c.Preferences.Agents, append([]string{}, c.Roots...), append([]string{}, c.Protect.Paths...), append([]string{}, c.Protect.Projects...)})
	if c.Preferences.PersonalFolders {
		return "personal:" + string(b)
	}
	return string(b)
}
func ScanRoots(home string) []string {
	var roots []string
	for _, name := range []string{"code", "Code", "Projects", "projects", "dev", "src", "GitHub", "github", "workspace", "Developer"} {
		roots = append(roots, filepath.Join(home, name))
	}
	return roots
}

// Preserve settings written by newer versions, including nested update options.
func mergeSettings(old json.RawMessage, p Preferences) (json.RawMessage, error) {
	data, e := json.Marshal(p)
	if e != nil {
		return nil, e
	}
	var dest, src map[string]json.RawMessage
	if len(old) > 0 {
		if e = json.Unmarshal(old, &dest); e != nil {
			return nil, e
		}
	}
	if dest == nil {
		return data, nil
	}
	if e = json.Unmarshal(data, &src); e != nil {
		return nil, e
	}
	if len(p.ManualTools) == 0 {
		delete(dest, "manualTools")
	}
	for k, v := range src {
		if k == "updates" || k == "reminder" {
			var before, after map[string]json.RawMessage
			if json.Unmarshal(dest[k], &before) == nil && before != nil && json.Unmarshal(v, &after) == nil {
				for key, value := range after {
					before[key] = value
				}
				v, e = json.Marshal(before)
				if e != nil {
					return nil, e
				}
			}
		}
		dest[k] = v
	}
	return json.Marshal(dest)
}
