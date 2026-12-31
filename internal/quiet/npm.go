package quiet

import (
	"os"
	"os/exec"
)

// NpmOutput isolates log rotation even for help and configuration queries.
// logs-max=0 alone would make npm delete existing debug logs.
func NpmOutput(cmd *exec.Cmd) ([]byte, error) {
	logs, err := os.MkdirTemp("", "ajk-npm-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(logs)
	cmd.Env = append(cmd.Environ(), "npm_config_logs_dir="+logs, "npm_config_logs_max=0", "npm_config_update_notifier=false", "npm_config_offline=true")
	return cmd.Output()
}
