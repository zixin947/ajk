package agent

import (
	"context"
	"regexp"
	"slices"
	"time"
)

const UUID = `[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`

// DeniedRecord filters private filenames before any session reader opens them.
var DeniedRecord = regexp.MustCompile(`(?i)(auth|credential|config|setting|secret|token|passwd|password|keychain|login|cookie|\.env)`)

type Record struct {
	Session bool
	Dir     string
	Pattern string
	Cwd     func([]byte) (string, error)
}
type Storage struct {
	Kind, Path, Note string
	// SQLiteDir matches databases and their sidecars in this directory only.
	SQLiteDir bool
	// PlainFile disables directory traversal and SQLite sidecars. ChildPrefix
	// and ChildFile select real directories exactly one level below Path.
	PlainFile              bool
	ChildPrefix, ChildFile string
	// When set, only include <project>/<prefix>* directories below Path.
	ProjectLogPrefix string
}
type Plugin struct {
	// Activity can veto a default, never discover roots or grant cleanup rights.
	// Zero times mean unknown activity for that directory.
	Activity        func(context.Context, string) (map[string]time.Time, error)
	Storage         []Storage
	Private         []string
	DiscoverRecords bool
	BranchPrefix    string
	Records         []Record
	ID              string
	ProjectRoots    Discover
	HomeRelative    string
	RepoRelative    string
}

// Registration happens during package initialization only.
var plugins []Plugin

func Register(p Plugin) {
	if p.ID == "" || slices.ContainsFunc(plugins, func(q Plugin) bool { return p.ID == q.ID }) {
		panic("invalid or duplicate agent: " + p.ID)
	}
	plugins = append(plugins, p)
}
func All() []Plugin { return slices.Clone(plugins) }
