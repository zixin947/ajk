package scan

import (
	"encoding/csv"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// venvStranger says why a virtual environment may hold the user's own work.
// Some write their program right into it. Every file has to be one a package
// lists as installed, or one that comes with the environment.
func venvStranger(root string) string {
	const unreadable = "产物依据已变化"
	files := []string{}
	installed := map[string]bool{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if !d.Type().IsRegular() {
			files = append(files, path)
			return nil
		}
		if dir := filepath.Dir(path); d.Name() == "RECORD" && strings.HasSuffix(strings.ToLower(dir), ".dist-info") {
			readRecordList(path, installed)
		}
		if !venvFile(root, path) {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		return unreadable
	}
	for _, path := range files {
		if !installed[strings.ToLower(path)] {
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return unreadable
			}
			return "虚拟环境里有不属于已安装包的文件 \"" + rel + "\""
		}
	}
	return ""
}

// readRecordList adds the files a package installed. Their paths start from the
// folder that holds the .dist-info.
func readRecordList(path string, installed map[string]bool) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	base := filepath.Dir(filepath.Dir(path))
	r := csv.NewReader(f)
	r.FieldsPerRecord = -1
	for {
		row, err := r.Read()
		if err != nil {
			return
		}
		name := filepath.FromSlash(row[0])
		if !filepath.IsAbs(name) {
			name = filepath.Join(base, name)
		}
		installed[strings.ToLower(filepath.Clean(name))] = true
	}
}

// venvFile knows what venv, virtualenv and uv create themselves, and compiled
// modules.
func venvFile(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	rel = strings.ToLower(rel)
	dir, name := filepath.Split(rel)
	switch dir = strings.TrimSuffix(dir, `\`); {
	case dir == "":
		return name == "pyvenv.cfg" || name == ".gitignore" || name == ".lock" || name == "cachedir.tag"
	case dir == "scripts" || dir == "bin":
		switch filepath.Ext(name) {
		case ".dll", ".pyd":
			return true
		}
		switch name {
		case "python.exe", "pythonw.exe", "pydoc.bat", "activate_this.py", "deactivate.bat", "deactivate.nu",
			"activate", "activate.bat", "activate.ps1", "activate.csh", "activate.fish", "activate.nu", "activate.xsh":
			return true
		}
		return false
	case filepath.Base(dir) == "__pycache__":
		return filepath.Ext(name) == ".pyc"
	case filepath.Base(dir) == "site-packages":
		return name == "_virtualenv.py" || name == "_virtualenv.pth"
	}
	return false
}
