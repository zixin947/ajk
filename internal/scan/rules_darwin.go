package scan

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func init() {
	environmentName, environment = macEnvironmentName, macEnvironment
	for name, extra := range map[string][]string{"build": {"build.gradle.kts"}, ".gradle": {"build.gradle.kts", "settings.gradle", "settings.gradle.kts"}} {
		r := rules[name]
		r.markers = append(r.markers, extra...)
		rules[name] = r
	}
	platformOwnership = func(_ context.Context, i Item) (string, string, bool) {
		if i.Kind == Build && filepath.Base(i.Path) == "build" && marker(filepath.Dir(i.Path), "build.gradle.kts") {
			return "", "", true
		}
		if i.Kind != Dependency || !environmentName(filepath.Base(i.Path)) {
			return "", "", false
		}
		if !environment(i.Path) {
			return "", "产物依据已变化", true
		}
		entries, e := os.ReadDir(i.Path)
		if e != nil {
			return "", "虚拟环境内容未知", true
		}
		for _, entry := range entries {
			switch entry.Name() {
			case "bin", "include", "lib", "lib64", "share", "etc", "man":
				if entry.IsDir() || entry.Name() == "lib64" && entry.Type()&os.ModeSymlink != 0 {
					continue
				}
			case "pyvenv.cfg", ".gitignore", ".lock", "CACHEDIR.TAG", ".Python", ".DS_Store", ".localized":
				if entry.Type().IsRegular() {
					continue
				}
			}
			return "", fmt.Sprintf("虚拟环境含额外内容 %q", entry.Name()), true
		}
		return "", "", true
	}
}
func macEnvironmentName(n string) bool {
	return strings.HasPrefix(n, ".venv") || strings.HasPrefix(n, "venv") || n == "env" || n == "virtualenv"
}
func macEnvironment(p string) bool {
	if !marker(p, "pyvenv.cfg") || !marker(p, "bin/activate") {
		return false
	}
	f, e := os.Lstat(filepath.Join(p, "bin/python"))
	return e == nil && (f.Mode().IsRegular() || f.Mode()&os.ModeSymlink != 0)
}
