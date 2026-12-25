package agent

import "slices"

const UUID = `[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`

type Record struct {
	Session bool
	Dir     string
	Pattern string
	Cwd     func([]byte) (string, error)
}
type Storage struct {
	Kind, Path, Note string
	// When set, only include <project>/<prefix>* directories below Path.
	ProjectLogPrefix string
}
type Plugin struct {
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
