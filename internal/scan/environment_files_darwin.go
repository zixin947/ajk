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
)

const unknownInstall = "无法核实虚拟环境安装清单"

var finderCache = regexp.MustCompile(`^(__editable___[A-Za-z0-9_]+_finder)\.cpython-[0-9]+(\.opt-[0-9]+)?\.pyc$`)
var secretExport = regexp.MustCompile(`(?i)(^|[;&|]|\s)export[ \t]+([^;#\r\n]*[ \t]+)?[A-Za-z0-9_]*(KEY|TOKEN|SECRET|PASSWORD)[ \t]*=`)

// Activation scripts normally export PATH and VIRTUAL_ENV. Look only for
// additional secret assignments. Never return the line or the variable.
func activationReason(path string) string {
	const unknown = "无法核实虚拟环境激活脚本"
	const limit = 512 << 10
	if !realDir(filepath.Dir(path)) {
		return unknown
	}
	f, err := os.Open(path)
	if err != nil {
		return unknown
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(data) > limit {
		return unknown
	}
	for _, line := range strings.Split(string(data), "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "#") && secretExport.MatchString(line) {
			return "虚拟环境激活脚本含密钥或密码设置"
		}
	}
	return ""
}

var interpreter = regexp.MustCompile(`^bin/python([0-9]+(\.[0-9]+)?)?$`)

// Collect candidates during the existing bulk walk. Read distribution and
// link metadata only. Never import a package or run pip.
type environmentFiles struct {
	copies          *retainedFiles
	root, container string
	mu              sync.Mutex
	distributions   []string
	candidates      map[string]int64
	eggSources      map[string]bool
	browserDrivers  []string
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
	if strings.HasSuffix(name, ".egg-link") {
		if !d.Type().IsRegular() || !v.externalEgg(path) {
			return unknownSource
		}
		return ""
	}
	marked := editableMarker(name)
	if marked && (!d.Type().IsRegular() || (!strings.HasPrefix(rel, "lib/") && !strings.HasPrefix(rel, "lib64/"))) {
		return unknownSource
	}
	if !d.Type().IsRegular() {
		return ""
	}
	if finderFile(d) || !marked && strings.HasSuffix(name, ".pyc") {
		return ""
	}
	switch rel {
	case "pyvenv.cfg", ".gitignore", ".lock", "CACHEDIR.TAG", ".Python":
		return ""
	case "bin/activate":
		return activationReason(path)
	case "bin/activate.csh", "bin/activate.fish", "bin/Activate.ps1", "bin/activate.nu", "bin/activate.ps1", "bin/activate.bat", "bin/deactivate.bat", "bin/activate_this.py":
		return ""
	}
	if interpreter.MatchString(rel) {
		return ""
	}
	// RECORD is a positive inventory. Include every remaining regular file,
	// even a suffixless file or a format unknown to the scanner.
	st, e := d.Info()
	if e != nil {
		return unknownInstall
	}
	v.mu.Lock()
	if v.candidates == nil {
		v.candidates = make(map[string]int64)
	}
	v.candidates[rel] = st.Size()
	v.mu.Unlock()
	return ""
}

func (v *environmentFiles) Finish(ctx context.Context) (reason string) {
	if staged(filepath.Base(v.outer())) {
		defer func() {
			if reason != "" {
				reason = "这是上次没删完的目录，" + reason + "。请先检查并备份需要的文件，再手动处理该目录"
			}
		}()
	}
	budget := int64(64 << 20)
	for _, dist := range v.distributions {
		dir := filepath.Join(v.root, dist)
		if ctx.Err() != nil || !realDir(dir) {
			return unknownInstall
		}
		editable := false
		meta := filepath.Join(dir, "direct_url.json")
		if _, e := os.Lstat(meta); !os.IsNotExist(e) {
			var metaData struct {
				URL string `json:"url"`
				Dir struct {
					Editable bool `json:"editable"`
				} `json:"dir_info"`
			}
			if !readMetadataJSON(meta, &metaData) {
				return unknownInstall
			}
			editable = metaData.Dir.Editable
			if editable && !v.externalURL(metaData.URL) {
				return unknownSource
			}
		}
		if !v.record(ctx, filepath.Join(dist, "RECORD"), &budget, editable) {
			return unknownInstall
		}
	}
	if len(v.candidates) != 0 {
		creator := environmentCreator(v.root)
		for rel := range v.candidates {
			if v.linkedPaths(rel) || v.browser(rel) || v.kernelFile(rel) {
				continue
			}
			if creator != "" && virtualenvBootstrap.MatchString(rel) {
				continue
			}
			if creator == "virtualenv" && (rel == "bin/activate.xsh" || rel == "bin/deactivate.csh") {
				continue
			}
			name := strings.ToLower(filepath.Base(rel))
			if editableMarker(name) || strings.HasSuffix(name, ".pth") {
				return unknownSource
			}
			reason := userState(name)
			if reason == "" {
				reason = "虚拟环境含安装清单外的文件"
			}
			if personalKind(name) == media {
				reason = media
			}
			if r := v.copies.add(filepath.Join(v.root, rel), reason); r != "" {
				return r
			}
		}
	}
	return ""
}

// ipykernel install writes a named kernel spec and copies its own icons.
func (v *environmentFiles) kernelFile(rel string) bool {
	tail, ok := strings.CutPrefix(rel, "share/jupyter/kernels/")
	kernel, file, sub := strings.Cut(tail, "/")
	if !ok || !sub {
		return false
	}
	switch file {
	case "kernel.json", "logo-32x32.png", "logo-64x64.png", "logo-svg.svg":
		return containsText(filepath.Join(v.root, "share/jupyter/kernels", kernel), "kernel.json", `"ipykernel_launcher"`)
	}
	return false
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

// RECORD usually names files relative to site-packages. Editable Poetry
// installs may use absolute paths. Both forms must stay in this environment.
func (v *environmentFiles) record(ctx context.Context, rel string, budget *int64, editable bool) bool {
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
	var links editableRecord
	var original string
	if editable {
		original = filepath.Join(v.originalOuter(), strings.TrimPrefix(v.root, v.outer())) + "/"
	}
	for n := 0; n < 200000; n++ {
		row, err := r.Read()
		if err == io.EOF {
			if !(self && limit.N == 1 && links.valid()) {
				return false
			}
			// uv omits the interpreter-created cache from RECORD. Only the
			// matching finder and hook from this same validated install qualify.
			if links.finder != "" {
				dir := filepath.Join(site, "__pycache__")
				for file := range v.candidates {
					if filepath.Dir(file) == dir {
						if m := finderCache.FindStringSubmatch(filepath.Base(file)); m != nil && m[1] == links.finder {
							delete(v.candidates, file)
						}
					}
				}
			}
			return true
		}
		if err != nil || ctx.Err() != nil || row[0] == "" || len(row[0]) > 4096 || strings.ContainsAny(row[0], "\x00\r\n") {
			return false
		}
		file := row[0]
		if filepath.IsAbs(file) {
			if !editable || !strings.HasPrefix(file, original) || filepath.Clean(file) != file {
				return false
			}
			file = strings.TrimPrefix(file, original)
		} else {
			file = filepath.Join(site, file)
		}
		if !filepath.IsLocal(file) {
			return false
		}
		if file == filepath.Join(site, "playwright/driver/package/package.json") && strings.HasPrefix(filepath.Base(filepath.Dir(rel)), "playwright-") {
			v.browserDrivers = append(v.browserDrivers, filepath.Dir(file))
		}
		if file == rel {
			self = true
		}
		if size, ok := v.candidates[file]; ok {
			if !links.check(v, site, file, editable) {
				return false
			}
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

func (v *environmentFiles) browser(rel string) bool {
	for _, driver := range v.browserDrivers {
		if file, ok := strings.CutPrefix(rel, driver+"/"); ok && installedBrowser(filepath.Join(v.root, driver), file) {
			return true
		}
	}
	return false
}
