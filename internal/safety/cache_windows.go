package safety

import (
	"os"
	"strings"
)

// pip reports its cache in lower case, whatever the folder is called. The
// name has to match apart from case, and it has to be the same folder.
func init() {
	samePath = func(a, b string) bool {
		if a == b {
			return true
		}
		if !strings.EqualFold(a, b) {
			return false
		}
		x, err := os.Stat(a)
		if err != nil {
			return false
		}
		y, err := os.Stat(b)
		return err == nil && os.SameFile(x, y)
	}
}
