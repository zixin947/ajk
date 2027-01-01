package safety

import (
	"errors"
	"os"
)

// Windows tools can report a cache through a differently cased path, short
// name, or junction. Accept those spellings only when both names identify the
// same directory.
func init() {
	cacheQueryError = errors.New("无法读取工具报告的缓存路径")
	samePath = func(a, b string) bool {
		if a == b {
			return true
		}
		x, err := os.Stat(a)
		if err != nil {
			return false
		}
		y, err := os.Stat(b)
		return err == nil && os.SameFile(x, y)
	}
}
