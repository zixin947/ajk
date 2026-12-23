package reminder

import (
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/volume"
)

func init() {
	perDrive = drives
	tightest = tightestDrive
}

func drives(items []scan.Item) map[string]int64 {
	found := map[string]int64{}
	for _, i := range items {
		if name := volume.Drive(i.Path); name != "" && i.DefaultSelected {
			found[name] += i.Size.Estimate()
		}
	}
	return found
}

// tightestDrive looks at the drive of the home and at those with something to
// clean. A drive with less than enough to free is passed over.
func tightestDrive(home string, n notice, read func(string) *volume.Space, enough int64) *volume.Space {
	if n.Drives == nil {
		return read(home)
	}
	names := map[string]bool{volume.Drive(home): true}
	for name := range n.Drives {
		names[name] = true
	}
	var worst *volume.Space
	for name := range names {
		if n.Drives[name] < enough {
			continue
		}
		d := read(name + `\`)
		if d != nil && (worst == nil || d.Strain > worst.Strain || d.Strain == worst.Strain && d.Name < worst.Name) {
			worst = d
		}
	}
	return worst
}
