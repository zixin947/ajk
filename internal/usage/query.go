package usage

import (
	"encoding/json"
	"strings"
	"time"
)

type Query struct {
	Search    string `json:"search,omitempty"`
	ScanID    string `json:"scanId"`
	UsageID   string `json:"usageId"`
	Agent     string `json:"agent"`
	ProjectID string `json:"projectId"`
	Window    string `json:"window"`
	Group     string `json:"group"`
	Offset    int    `json:"offset"`
	Limit     int    `json:"limit"`
}

const (
	Args    = "usage_args"
	Missing = "usage_not_found"
	Expired = "usage_expired"
)

func Parse(route string, body []byte) (Query, string) {
	q := Query{Limit: 25, Window: "all"}
	var fields map[string]json.RawMessage
	if json.Unmarshal(body, &fields) != nil || fields == nil {
		return q, "json"
	}
	for k, v := range fields {
		if string(v) == "null" {
			return q, Args
		}
		switch k {
		case "scanId", "usageId", "offset", "limit":
		case "search":
			if route != "projects" {
				return q, Args
			}
		case "agent":
			if route != "locations" {
				return q, Args
			}
		case "window":
			if route == "locations" {
				return q, Args
			}
		case "group", "projectId":
			if route != "files" {
				return q, Args
			}
		default:
			return q, Args
		}
	}
	if json.Unmarshal(body, &q) != nil {
		return q, "json"
	}
	if q.ScanID == "" || q.UsageID == "" || !q.Valid() {
		return q, Args
	}
	switch route {
	case "locations":
		if q.Agent == "" {
			return q, Args
		}
	case "files":
		switch q.Group {
		case "project":
			if q.ProjectID == "" {
				return q, Args
			}
		case "shared", "unassigned":
			if fields["projectId"] != nil {
				return q, Args
			}
		default:
			return q, Args
		}
	}
	return q, ""
}
func (q Query) Valid() bool {
	return len(q.Search) <= 4096 && q.Offset >= 0 && q.Offset <= 2147483647 && q.Limit >= 1 && q.Limit <= 50 &&
		(q.Window == "all" || q.Window == "7d" || q.Window == "30d") && (q.Group != "shared" || q.Window == "all")
}

type Page[T any] struct {
	ScanID     string    `json:"scanId"`
	UsageID    string    `json:"usageId"`
	AsOf       time.Time `json:"asOf"`
	Offset     int       `json:"offset"`
	Limit      int       `json:"limit"`
	Total      int       `json:"total"`
	NextOffset *int      `json:"nextOffset"`
	Rows       []T       `json:"rows"`
}
type Locations struct {
	Page[Location]
	Agent string `json:"agent"`
}
type Projects struct {
	Page[Project]
	Window     string     `json:"window"`
	From       *time.Time `json:"from"`
	Summary    Sessions   `json:"summary"`
	Unassigned Unassigned `json:"unassigned"`
	Shared     Total      `json:"shared"`
}
type Files struct {
	Page[*File]
	Window    string     `json:"window"`
	From      *time.Time `json:"from"`
	Group     string     `json:"group"`
	ProjectID string     `json:"projectId,omitempty"`
}

func page[T any](x *Index, q Query, rows []T) Page[T] {
	p := Page[T]{ScanID: x.scanID, UsageID: x.Summary.UsageID, AsOf: x.asOf, Offset: q.Offset, Limit: q.Limit, Total: len(rows), Rows: []T{}}
	if q.Offset >= len(rows) {
		return p
	}
	n := min(q.Limit, len(rows)-q.Offset)
	// Reserve space for summaries, reasons and the page envelope.
	budget := 120 << 10
	for _, row := range rows[q.Offset : q.Offset+n] {
		b, _ := json.Marshal(row)
		budget -= len(b) + 1
		if budget < 0 && len(p.Rows) > 0 {
			break
		}
		p.Rows = append(p.Rows, row)
	}
	if next := q.Offset + len(p.Rows); next < len(rows) {
		p.NextOffset = &next
	}
	return p
}

// Local callers may supply an exact displayed project path. It is never
// interpreted as a request to scan or resolve a path.
func (x *Index) Local(q Query, project string) (any, string) {
	q.ScanID, q.UsageID = x.scanID, x.Summary.UsageID
	route := "projects"
	if q.Agent != "" {
		route = "locations"
	}
	if q.Group != "" {
		route = "files"
	}
	if project != "" {
		q.ProjectID = x.projectIDs[project]
	}
	return x.Read(route, q)
}

func (x *Index) Read(route string, q Query) (any, string) {
	if q.ScanID != x.scanID || q.UsageID != x.Summary.UsageID {
		return nil, Expired
	}
	if !q.Valid() {
		return nil, Args
	}
	w := x.windows[q.Window]
	switch route {
	case "locations":
		rows, ok := x.locations[q.Agent]
		if !ok {
			return nil, Missing
		}
		return Locations{page(x, q, rows), q.Agent}, ""
	case "projects":
		if q.Search != "" {
			var rows []Project
			var total Sessions
			words := strings.Fields(strings.ToLower(q.Search))
			matches := func(p Project) bool {
				root := strings.ToLower(p.Root)
				for _, part := range words {
					if !strings.Contains(root, strings.TrimPrefix(part, "~")) {
						return false
					}
				}
				return true
			}
			for _, p := range x.windows["all"].projects {
				if matches(p) {
					for _, f := range x.windows["all"].files[p.ID] {
						if f.ModifiedAt == nil || f.InvalidTime {
							total.UndatedFiles++
						}
					}
				}
			}
			for _, p := range w.projects {
				if matches(p) {
					rows = append(rows, p)
					total.add(p.Total)
				}
			}
			total.finish()
			return Projects{page(x, q, rows), q.Window, w.from, total, Unassigned{Total: Total{Size: Size{Status: "complete"}}}, Total{Size: Size{Status: "complete"}}}, ""
		}
		return Projects{page(x, q, w.projects), q.Window, w.from, w.summary, w.unknown, x.shared}, ""
	case "files":
		var files []*File
		switch q.Group {
		case "project":
			if strings.TrimSpace(q.ProjectID) == "" || q.ProjectID == "unassigned" || len(x.windows["all"].files[q.ProjectID]) == 0 {
				return nil, Missing
			}
			files = w.files[q.ProjectID]
		case "unassigned":
			files = w.files["unassigned"]
		case "shared":
			files = x.databases
		default:
			return nil, Args
		}
		return Files{page(x, q, files), q.Window, w.from, q.Group, q.ProjectID}, ""
	}
	return nil, Args
}
