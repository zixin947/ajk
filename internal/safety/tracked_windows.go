package safety

// A folder renamed only in case keeps its old name in the index, and git
// compares the two exactly. Its files would pass for files git does not have.
func init() {
	trackedSpec = func(rel string) (spec, literal string) { return ":(icase,literal)" + rel, "0" }
}
