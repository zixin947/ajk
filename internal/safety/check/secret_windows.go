package check

import (
	"path/filepath"
	"strings"
)

// Keys of Apple, PuTTY and Google, a vault of passwords and the way into a
// network. Google names its files itself, and people keep that name.
func init() {
	platformSecret = func(lower string) bool {
		switch filepath.Ext(lower) {
		case ".p8", ".ppk", ".kdbx", ".ovpn":
			return true
		case ".json":
			for _, name := range []string{"service-account", "service_account", "serviceaccount", "firebase-adminsdk"} {
				if strings.Contains(lower, name) {
					return true
				}
			}
		}
		return false
	}
}

// Costly says that a file is a database or a model that may have taken days to
// make, or a long download.
func Costly(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".duckdb", ".safetensors", ".gguf", ".ckpt", ".pt", ".pth", ".onnx":
		return true
	}
	return false
}
