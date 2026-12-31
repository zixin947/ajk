package main

import "github.com/zixin947/ajk/internal/sqlite"

// Also sweep interrupted reads on launches which never start a scan.
func init() { sqlite.Cleanup() }
