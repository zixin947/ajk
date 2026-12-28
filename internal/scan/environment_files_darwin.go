package scan

import (
	"bufio"
	"context"
	"encoding/csv"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/zixin947/ajk/internal/safety/check"
)

const unknownInstall = "无法核实虚拟环境安装清单"

var interpreter = regexp.MustCompile(`^bin/python([0-9]+(\.[0-9]+)?)?$`)

// Collect candidates during the existing bulk walk. Only distribution
// metadata is opened. In particular never import a package or run pip.
type environmentFiles struct {
	root          string
	mu            sync.Mutex
	distributions []string
	candidates    map[string]int64
}

func (v *environmentFiles) Entry(path string, d os.DirEntry, inherited string) string {
	if inherited != "" {
		return inherited
	}
	rel := strings.TrimPrefix(path, v.root+"/")
	name := strings.ToLower(d.Name())
	if d.IsDir() {
		if strings.HasSuffix(name, ".dist-info") && filepath.Base(filepath.Dir(path)) == "site-packages" {
			v.mu.Lock()
			v.distributions = append(v.distributions, rel)
			v.mu.Unlock()
		}
		return ""
	}
	if strings.HasSuffix(name, ".egg-link") || strings.HasPrefix(name, "__editable__") {
		return "虚拟环境含可编辑安装"
	}
	if !d.Type().IsRegular() {
		return ""
	}
	state := userState(name)
	switch rel {
	case "bin/activate", "bin/activate.csh", "bin/activate.fish", "bin/Activate.ps1", "bin/activate.nu", "bin/activate.ps1", "bin/activate.bat", "bin/deactivate.bat", "bin/activate_this.py", "bin/.DS_Store":
		return ""
	}
	if interpreter.MatchString(rel) {
		return ""
	}
	if !strings.HasPrefix(rel, "lib/") && !strings.HasPrefix(rel, "lib64/") && !strings.HasPrefix(rel, "bin/") {
		if check.DatabaseName(name) != "" {
			return "虚拟环境含额外数据库"
		}
		if reason := check.Entry(name, true); reason != "" {
			return reason
		}
		return state
	}
	candidate := state != "" || strings.HasPrefix(rel, "bin/") || check.Entry(name, true) != "" || check.DatabaseName(name) != ""
	switch filepath.Ext(name) {
	case ".py", ".pyw", ".sh", ".js", ".rb", ".pl", ".bash", ".zsh", ".ps1", ".ipynb", ".pth":
		candidate = true
	}
	st, e := d.Info()
	if e != nil {
		return unknownInstall
	}
	if !candidate && st.Mode().Perm()&0111 == 0 {
		return ""
	}
	v.mu.Lock()
	if v.candidates == nil {
		v.candidates = make(map[string]int64)
	}
	v.candidates[rel] = st.Size()
	v.mu.Unlock()
	return ""
}

func (v *environmentFiles) Finish(ctx context.Context) string {
	budget := int64(64 << 20)
	for _, dist := range v.distributions {
		dir := filepath.Join(v.root, dist)
		if ctx.Err() != nil || !realDir(dir) {
			return unknownInstall
		}
		meta := filepath.Join(dir, "direct_url.json")
		if _, e := os.Lstat(meta); !os.IsNotExist(e) {
			var url struct {
				Dir struct {
					Editable bool `json:"editable"`
				} `json:"dir_info"`
			}
			if !readMetadataJSON(meta, &url) {
				return unknownInstall
			}
			if url.Dir.Editable {
				return "虚拟环境含可编辑安装"
			}
		}
		if !v.record(ctx, filepath.Join(dist, "RECORD"), &budget) {
			return unknownInstall
		}
	}
	if len(v.candidates) != 0 {
		creator := environmentCreator(v.root)
		for rel := range v.candidates {
			if creator != "" && virtualenvBootstrap.MatchString(rel) {
				continue
			}
			if creator == "virtualenv" && (rel == "bin/activate.xsh" || rel == "bin/deactivate.csh") {
				continue
			}
			if reason := userState(strings.ToLower(filepath.Base(rel))); reason != "" {
				return reason
			}
			return "虚拟环境含清单外的脚本、密钥或数据库"
		}
	}
	return ""
}

// Only allow unrecorded bootstrap files in the precise locations used by
// uv and virtualenv, with a creator marker from the environment itself.
var virtualenvBootstrap = regexp.MustCompile(`^(bin/pydoc\.bat|lib(64)?/python[0-9]+\.[0-9]+/site-packages/_virtualenv\.(py|pth))$`)

func environmentCreator(root string) string {
	path := filepath.Join(root, "pyvenv.cfg")
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() > 64<<10 {
		return ""
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	scanner := bufio.NewScanner(io.LimitReader(f, 64<<10))
	for scanner.Scan() {
		k, v, ok := strings.Cut(scanner.Text(), "=")
		k = strings.TrimSpace(k)
		if ok && (k == "uv" || k == "virtualenv") && strings.TrimSpace(v) != "" {
			return k
		}
	}
	return ""
}

// RECORD paths are relative to site-packages. Script launchers can refer to
// ../../../bin, but no entry can grant ownership beyond this environment.
func (v *environmentFiles) record(ctx context.Context, rel string, budget *int64) bool {
	path := filepath.Join(v.root, rel)
	st, e := os.Lstat(path)
	if e != nil || !st.Mode().IsRegular() || st.Size() > 8<<20 || st.Size() > *budget {
		return false
	}
	*budget -= st.Size()
	f, e := os.Open(path)
	if e != nil {
		return false
	}
	defer f.Close()
	limit := &io.LimitedReader{R: f, N: st.Size() + 1}
	r := csv.NewReader(limit)
	r.FieldsPerRecord = 3
	r.ReuseRecord = true
	site := filepath.Dir(filepath.Dir(rel))
	self := false
	for n := 0; n < 200000; n++ {
		row, err := r.Read()
		if err == io.EOF {
			return self && limit.N == 1
		}
		if err != nil || ctx.Err() != nil || row[0] == "" || len(row[0]) > 4096 || filepath.IsAbs(row[0]) || strings.ContainsAny(row[0], "\x00\r\n") {
			return false
		}
		file := filepath.Join(site, row[0])
		if !filepath.IsLocal(file) {
			return false
		}
		if file == rel {
			self = true
		}
		if size, ok := v.candidates[file]; ok {
			if row[2] != "" {
				recorded, err := strconv.ParseInt(row[2], 10, 64)
				if err != nil || recorded != size {
					return false
				}
			}
			delete(v.candidates, file)
		}
	}
	return false
}
