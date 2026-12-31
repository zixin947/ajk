package t3

import "github.com/zixin947/ajk/internal/sqlite"

var metadata = sqlite.Source{
	Paths: []string{".t3/userdata/statev2.sqlite"},
	Root:  "workspace_root",
	Used:  "(SELECT strftime('%s',max(t.updated_at))*1000 FROM projection_threads t WHERE t.project_id=p.project_id AND t.deleted_at IS NULL)",
	From:  "projection_projects p WHERE deleted_at IS NULL",
}
var projects = metadata.Projects
var projectActivity = metadata.Activity
