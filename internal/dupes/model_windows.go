package dupes

import (
	"context"
	"os"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/leftover"
	"github.com/zixin947/ajk/internal/scan"
)

// What the history calls a copy that went, and what an agent left behind.
const (
	Kind     scan.Kind = "duplicate"
	KindLeft scan.Kind = "leftover"
)

// Why a thing is listed, and what is known about the copy that stays.
const (
	Earlier  = "earlier"  // the other copy was here first
	Unclear  = "unclear"  // nobody can tell which was first
	Renamed  = "renamed"  // the same content under another name
	Unpacked = "unpacked" // every file of the archive lies unpacked
	Packed   = "packed"   // the same, but the archive is younger than the files
	Equal    = "equal"    // archive and folder hold exactly the same
	Inside   = "inside"   // the archive has every file of the folder
	Aside    = "aside"    // the other copy lies in a temporary folder
	Left     = "left"     // an agent left it behind, and no copy stays
)

// Unit is one thing of which a complete copy stays.
type Unit struct {
	ID           string   `json:"id"`
	Path         string   `json:"path"`
	Keep         string   `json:"keep"`
	Kind         string   `json:"kind"` // dir, file or archive
	Why          string   `json:"why"`
	Bytes        int64    `json:"bytes"`
	Files        int      `json:"files"`
	Choice       bool     `json:"choice"` // the user has to say whether it goes
	Alt          bool     `json:"alt"`    // Keep may go instead
	AltBytes     int64    `json:"altBytes"`
	Mentions     []string `json:"mentions"`
	Mentioned    int      `json:"mentioned"`
	AltMentions  []string `json:"altMentions"`
	AltMentioned int      `json:"altMentioned"`
	Signs        []string `json:"signs,omitempty"` // why it was taken for a leftover
	Root         string   `json:"root,omitempty"`  // the project, in a look at several

	// Of the takes of a film: when they were used or spoken of last, the days the user
	// worked on the project since, and whether that is long enough for them to go.
	Since  *time.Time `json:"since,omitempty"`
	Days   int        `json:"days"`
	Rested bool       `json:"rested"`

	f            *finder
	low, keepLow string
	pairs        []pair
	markers      []*file  // empty files that must still exist on the retained side
	pack         *archive // the side that is an archive
	packGoes     bool
	prefix       string // where in pack the folder is
}

// Place is a large part of the folder that stays. It only says where the room is.
type Place struct {
	Path  string  `json:"path"`
	Bytes int64   `json:"bytes"`
	Type  string  `json:"type"`
	Share float64 `json:"share"`
}

type Report struct {
	Root     string            `json:"root"`
	Bytes    int64             `json:"bytes"`
	Files    int               `json:"files"`
	Units    []*Unit           `json:"units"`
	Review   []leftover.Review `json:"review,omitempty"`
	Places   []Place           `json:"places"`
	Warnings []string          `json:"warnings"`

	// again judges the leftovers once more, from what is there and said by now.
	again func(ctx context.Context) (Seen, error)
}

type Options struct {
	Home   string
	Paths  appdir.Paths
	Config appdir.Config
	// Others are further projects whose scripts may name something in here.
	Others []string
	// Worked says which agents worked in a folder, as far as a scan could tell.
	Worked   map[string][]string
	Progress func(phase string, done, total int64)
	// Observe lets a local investigation reuse the same file and session
	// index as the report. It is not a cleanup input.
	Observe func(*leftover.View, []leftover.Session)

	quick bool
	least int64
	known []scan.Item
	given bool // known is complete, for tests
	pause func()
}

// Settings are the options as this computer has them.
func Settings() (o Options, err error) {
	if o.Paths, err = appdir.Resolve(); err != nil {
		return o, err
	}
	if o.Config, err = o.Paths.ReadConfig(); err != nil {
		return o, err
	}
	o.Home, err = os.UserHomeDir()
	return o, err
}

type file struct {
	path, low    string
	size         int64
	mod, created int64
	raw          int64  // created says when it reached this folder
	h            string // "" when nothing else can be equal
	bad          bool   // not to be read, or changing
	pyc          bool
	held         bool // git has it, so it cannot go
	arc          *archive
}

type member struct {
	name string
	size int64
	h    string
}

type archive struct {
	strict bool // nothing is lost with it but its members
	f      *file
	m      []member
	broken bool
	active bool
}

type holder struct {
	f *file
	a *archive // f is the archive when set
}

// pair is one content with the place it is listed for and the one that stays.
type pair struct{ out, in *file }

type finder struct {
	ctx         context.Context
	cache       *hashCache // scans only; detached before returning a report
	o           Options
	root, lroot string
	files       []*file
	byLow       map[string]*file
	real        map[string]string // how the disk spells a path
	linked      map[string]bool   // where links lead to
	known       map[string]bool   // what other rules clean
	concealed   map[string]bool
	badDir      map[string]bool
	born        map[string]int64
	repos       []string
	archives    []*archive
	total       int64
	warnings    []string
}
