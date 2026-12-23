package agent

import (
	"context"
	"time"
)

// Worked says in which folders an agent worked and when it last did, or zero
// where that is not known. It is for agents whose sessions are not files that
// each name their folder, and takes the place of ProjectRoots.
type Worked func(ctx context.Context, home string) (map[string]time.Time, error)

var worked = map[string]Worked{}

// RegisterWorked is called during package initialization only.
func RegisterWorked(id string, w Worked) {
	if id == "" || w == nil || worked[id] != nil {
		panic("invalid or duplicate agent: " + id)
	}
	worked[id] = w
}

func WorkedBy(id string) Worked { return worked[id] }
