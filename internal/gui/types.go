package gui

import "mime"

// Windows reads media types from the registry, where another program may have
// made .js text/plain. A browser then refuses to run the page's modules.
func init() {
	for ext, kind := range map[string]string{".js": "text/javascript; charset=utf-8", ".css": "text/css; charset=utf-8", ".svg": "image/svg+xml", ".html": "text/html; charset=utf-8"} {
		if err := mime.AddExtensionType(ext, kind); err != nil {
			panic(err)
		}
	}
}
