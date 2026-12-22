package safety

import "context"

// Sharing violations are handled at rename time.
func openPaths(context.Context) (map[string]bool, int, error) { return nil, 0, nil }
