package scan

// The caller has already resolved symlinks.
func noRepo(dir string) bool { return bare(dir) }
