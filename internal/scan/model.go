package scan

import (
	"time"

	"github.com/zixin947/ajk/internal/safety/check"
)

type Kind string

const (
	Dependency   Kind = "dependency"
	Build        Kind = "build"
	Worktree     Kind = "worktree"
	AgentStorage Kind = "agent-storage"
	AgentLog     Kind = "agent-log"
	AgentSession Kind = "agent-session"
	AgentFile    Kind = "agent-file"
	ToolCache    Kind = "tool-cache"
)

type DeleteMode string

const (
	Permanent         DeleteMode = "permanent"
	Trash             DeleteMode = "trash"
	GitWorktreeRemove DeleteMode = "git-worktree-remove"
	OwnerCommand      DeleteMode = "owner-command"
	ReportOnly        DeleteMode = "report-only"
)

type Project struct {
	Agents []string `json:"agents"`
	Root   string   `json:"root"`
	Name   string   `json:"name"`
}

func (s Size) Estimate() int64 {
	if s.Freeable != nil {
		return *s.Freeable
	}
	return s.Bytes
}

type Size struct {
	Freeable *int64 `json:"freeable,omitempty"`
	Bytes    int64  `json:"bytes"`
	Status   string `json:"status"`
}
type Holder struct {
	PID       int    `json:"pid"`
	Started   string `json:"started"`
	Since     string `json:"since"`
	Name      string `json:"name"`
	Runtime   string `json:"runtime"`
	App       bool   `json:"app"`
	Inside    bool   `json:"inside"`
	Orphan    bool   `json:"orphan"`
	StartedBy string `json:"startedBy"`
	CanStop   bool   `json:"canStop"`
	Why       string `json:"why"`
}

type Origin struct {
	Agent string    `json:"agent"`
	At    time.Time `json:"at"`
	How   string    `json:"how"`
	What  string    `json:"what"`
}
type action struct {
	At        time.Time
	Dir, What string
	owner     string
}

var applyOrigins func(*scanner)

type Item struct {
	TempContents *TempContents `json:"tempContents,omitempty"`
	DisplayName  string        `json:"displayName,omitempty"`
	TempKind     string        `json:"tempKind,omitempty"`
	temp         *tempProof
	BrewLinks    int `json:"brewLinks,omitempty"`
	brew         *BrewList
	// A linked Bun package requires explicit confirmation. The directories
	// for a final check come only from discovery, never a stored snapshot.
	BunLinked bool `json:"bunLinked,omitempty"`
	bunRoots  []string
	// ToolBusy is advisory in the picker. Plans and execution check again.
	ToolBusy               bool     `json:"toolBusy,omitempty"`
	Largest                Largest  `json:"-"`
	Allocated              *int64   `json:"-"`
	BlobBatch              string   `json:"blobBatch,omitempty"`
	ExtraPaths             []string `json:"extraPaths,omitempty"`
	InteractiveOnly        bool     `json:"interactiveOnly,omitempty"`
	interactiveIdle        bool
	BlobState              string `json:"blobState,omitempty"`
	blobProof, blobVersion string
	Version                string `json:"version,omitempty"`
	Unlockable             bool   `json:"unlockable,omitempty"`
	lockPath               string
	lockIdentity           check.Fingerprint
	projectLogPrefix       string
	npmLocks               []string
	DirtyFiles             int               `json:"dirtyFiles,omitempty"`
	Unpushed               int               `json:"unpushed,omitempty"`
	IgnoredPaths           []string          `json:"ignoredPaths,omitempty"`
	worktreeReason         string            // a tracked copy protects this item only outside whole-tree removal
	WorkspaceState         string            `json:"workspaceState,omitempty"`
	LockReason             string            `json:"lockReason,omitempty"`
	ProgramState           string            `json:"programState,omitempty"`
	StorageKind            string            `json:"storageKind,omitempty"`
	MadeBy                 *Origin           `json:"madeBy,omitempty"`
	NoRecord               bool              `json:"noRecord,omitempty"`
	Holders                []Holder          `json:"holders,omitempty"`
	MeasuredAt             time.Time         `json:"-"`
	LinkedRoot, LinkedMain string            `json:"-"`
	ActivityRoot           string            `json:"-"`
	ReviewedAt             time.Time         `json:"-"` // interactive project defaults only
	Unattended             bool              `json:"-"` // safe plans and --yes, including explicit IDs
	StrictOccupancy        bool              `json:"-"`
	Merged                 string            `json:"merged,omitempty"`
	MergedInto             string            `json:"mergedInto,omitempty"`
	ProjectActivity        string            `json:"projectActivity"`
	Restore                string            `json:"restore"`
	RestoreProof           string            `json:"-"`
	RestoreDir             string            `json:"restoreDir,omitempty"`
	RestoreCommand         string            `json:"restoreCommand"`
	Tool                   string            `json:"tool,omitempty"`
	Notice                 string            `json:"notice,omitempty"`
	Session                string            `json:"session,omitempty"`
	CreatedAt              *time.Time        `json:"createdAt,omitempty"`
	Head                   string            `json:"head,omitempty"`
	Branch                 string            `json:"branch,omitempty"`
	Fingerprint            check.Fingerprint `json:"-"`
	ID                     string            `json:"id"`
	Path                   string            `json:"path"`
	Kind                   Kind              `json:"kind"`
	Project                Project           `json:"project"`
	Agent                  string            `json:"agent"`
	Size                   Size              `json:"size"`
	LastActivity           time.Time         `json:"lastActivity"`
	Rebuildable            bool              `json:"rebuildable"`
	DefaultSelected        bool              `json:"defaultSelected"`
	Protected              string            `json:"protected"`
	DeleteMode             DeleteMode        `json:"deleteMode"`

	// Separate clocks keep Finder activity in unattended plans and snapshots.
	outputWork   time.Time
	projectWork  time.Time
	filterFinder bool
}

func (r Result) Remember() {
	if r.persist != nil {
		r.persist()
	}
}

type Result struct {
	Inventory []Occupancy `json:"inventory,omitempty"`
	Meter     Meter       `json:"-"`
	// Extra ignored artifacts verified for worktree removal. Never offered as
	// separate cleanup targets or persisted in cached results.
	WorktreeArtifacts []Item `json:"-"`

	persist          func()
	Skipped          int      `json:"-"`
	Denied           []string `json:"-"`
	Unread           []string `json:"-"`
	Found            []Root   `json:"-"`
	ReadableRoot     bool     `json:"-"`
	Branches         []Branch `json:"branches"`
	Roots            []string `json:"-"`
	Schema           int      `json:"schema"`
	Items            []Item   `json:"items"`
	TotalBytes       int64    `json:"totalBytes"`
	ReclaimableBytes int64    `json:"reclaimableBytes"`
	Warnings         []string `json:"warnings"`
}
