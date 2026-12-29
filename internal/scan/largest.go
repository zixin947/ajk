package scan

// Largest files are snapshot-local. This list is never a cleanup target.
type LargeFile struct {
	Path     string `json:"path"`
	Bytes    int64  `json:"bytes"`
	RevealID string `json:"revealId,omitempty"`
}
type Largest []LargeFile

// Keep only three names per worker and category. Break ties deterministically.
func (l *Largest) Add(f LargeFile) {
	if f.Bytes <= 0 {
		return
	}
	n := 0
	for n < len(*l) && ((*l)[n].Bytes > f.Bytes || (*l)[n].Bytes == f.Bytes && (*l)[n].Path < f.Path) {
		n++
	}
	if n >= 3 {
		return
	}
	if len(*l) < 3 {
		*l = append(*l, LargeFile{})
	}
	copy((*l)[n+1:], (*l)[n:])
	(*l)[n] = f
}
