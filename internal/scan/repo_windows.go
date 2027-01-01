package scan

func init() {
	prepareRecords = (*scanner).completeSessions
	recordExtras = (*recordTable).windowsTargets
	outsideRepo = noRepo
}

// noRepo says that no folder from dir upwards has a .git, by the given name or
// by the real one behind junctions and substituted drives. Starting git takes
// longer than all other work on a small project, so it is not started only to
// say this. Any doubt is left to git.
func noRepo(dir string) bool {
	real, err := finalPath(dir)
	return err == nil && bare(dir) && bare(real)
}
