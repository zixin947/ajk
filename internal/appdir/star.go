package appdir

import "encoding/json"

type Star struct {
	Starred   bool `json:"starred"`
	Dismissed bool `json:"dismissed"`
}

// Keep optional state separate from cleanup preferences. Older versions
// preserve unknown top-level keys through Config.extra.
func (c Config) StarStatus() (Star, bool) {
	raw, exists := c.extra["star"]
	if !exists {
		return Star{}, true
	}
	var v struct {
		Starred   *bool `json:"starred"`
		Dismissed *bool `json:"dismissed"`
	}
	if json.Unmarshal(raw, &v) != nil || v.Starred == nil || v.Dismissed == nil {
		return Star{}, false
	}
	return Star{*v.Starred, *v.Dismissed}, true
}
func (p Paths) SaveStar(c Config, s Star) error {
	if c.extra == nil {
		c.extra = make(map[string]json.RawMessage)
	}
	c.extra["star"], _ = json.Marshal(s)
	return p.SaveConfig(c)
}
