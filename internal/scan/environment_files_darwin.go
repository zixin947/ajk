package scan

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/csv"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

var secretExport = regexp.MustCompile(`(?i)(^|[;&|]|\s)export[ \t]+([^;#\r\n]*[ \t]+)?[A-Za-z0-9_]*(KEY|TOKEN|SECRET|PASSWORD)[ \t]*=`)

// Activation scripts normally export PATH and VIRTUAL_ENV. Look only for
// additional secret assignments. Never return the line or the variable.
func activationReason(path string) string {
	const unreadable = "无法核对恢复依据：无法读取 bin/activate"
	const limit = 512 << 10
	if !realDir(filepath.Dir(path)) {
		return unreadable
	}
	f, err := os.Open(path)
	if err != nil {
		return unreadable
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(data) > limit {
		return unreadable
	}
	for _, line := range strings.Split(string(data), "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "#") && secretExport.MatchString(line) {
			return "虚拟环境激活脚本含密钥或密码设置"
		}
	}
	return ""
}

// Only a sensitive, unclaimed file can block an environment. A partial or
// conflicting install is common, so any valid matching RECORD can claim it.
type environmentFiles struct {
	root, container string
	copies          *retainedFiles
	mu              sync.Mutex
	distributions   []string
	candidates      map[string]int64
}

func (v *environmentFiles) Entry(path string, d os.DirEntry, reason string) string {
	if reason != "" {
		return reason
	}
	rel := strings.TrimPrefix(path, v.root+"/")
	if d.IsDir() && strings.HasSuffix(d.Name(), ".dist-info") && filepath.Base(filepath.Dir(path)) == "site-packages" {
		v.mu.Lock()
		v.distributions = append(v.distributions, rel)
		v.mu.Unlock()
	}
	if !d.Type().IsRegular() {
		return ""
	}
	name := strings.ToLower(d.Name())
	if !strings.Contains(rel, "/") {
		if script := looseFile(name); script != "" {
			return script
		}
	}
	if rel == "bin/activate" {
		return activationReason(path)
	}
	reason = dependencyKind(name)
	cert := nodeCertificate(name)
	if name == ".env" || reason == "" && !cert {
		return reason
	}
	// Only the owning npm package can explain a certificate inside
	// node_modules. A Python RECORD must not override a failed clock check.
	if dir, _, ok := strings.Cut(rel, "/node_modules/"); ok {
		n := nodeFiles{root: v.root + "/" + dir + "/node_modules"}
		if why := n.Entry(path, d, ""); why == "" || cert {
			return why
		}
	}
	if reason == "" {
		return ""
	}
	st, err := d.Info()
	if err != nil {
		return reason
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.candidates == nil {
		v.candidates = make(map[string]int64)
	}
	v.candidates[rel] = st.Size()
	return ""
}

func (v *environmentFiles) Finish(ctx context.Context) string {
	budget := int64(64 << 20)
	for _, dist := range v.distributions {
		if len(v.candidates) == 0 || ctx.Err() != nil {
			break
		}
		v.record(ctx, filepath.Join(dist, "RECORD"), &budget)
	}
	for file := range v.candidates {
		if v.kernelIcon(file) {
			continue
		}
		reason := dependencyKind(strings.ToLower(filepath.Base(file)))
		if r := v.copies.add(filepath.Join(v.root, file), reason); r != "" {
			return r
		}
	}
	return ""
}

func (v *environmentFiles) kernelIcon(rel string) bool {
	tail, ok := strings.CutPrefix(rel, "share/jupyter/kernels/")
	_, file, sub := strings.Cut(tail, "/")
	if ok && sub && (file == "logo-32x32.png" || file == "logo-64x64.png") {
		return containsText(filepath.Dir(filepath.Join(v.root, rel)), "kernel.json", `"ipykernel_launcher"`)
	}
	return false
}

func (v *environmentFiles) record(ctx context.Context, rel string, budget *int64) {
	path := filepath.Join(v.root, rel)
	st, err := os.Lstat(path)
	if err != nil || !availableFile(st) || st.Size() > 8<<20 || st.Size() > *budget {
		return
	}
	*budget -= st.Size()
	f := openRegular(path, st)
	if f == nil {
		return
	}
	defer f.Close()
	r := csv.NewReader(io.LimitReader(f, st.Size()+1))
	r.FieldsPerRecord = 3
	r.ReuseRecord = true
	site := filepath.Dir(filepath.Dir(rel))
	// Absolute RECORD entries refer to the original path even after staging.
	outer := v.root
	if v.container != "" {
		outer = v.container
	}
	item := Item{Path: outer}
	name, _ := item.contentIdentity()
	original := filepath.Join(filepath.Dir(outer), name) + strings.TrimPrefix(v.root, outer) + "/"
	digests := make(map[string]string)
	var claims []string
	var self, browser bool
	for range 200000 {
		row, e := r.Read()
		if e == io.EOF && self {
			for _, file := range claims {
				delete(v.candidates, file)
			}
			if browser {
				driver := filepath.Join(site, "playwright/driver/package")
				for file := range v.candidates {
					if tail, ok := strings.CutPrefix(file, driver+"/"); ok && installedBrowser(filepath.Join(v.root, driver), tail) {
						delete(v.candidates, file)
					}
				}
			}
			return
		}
		if e != nil || ctx.Err() != nil || row[0] == "" || len(row[0]) > 4096 {
			return
		}
		file := row[0]
		if filepath.IsAbs(file) {
			if !strings.HasPrefix(file, original) || filepath.Clean(file) != file {
				return
			}
			file = strings.TrimPrefix(file, original)
		} else {
			file = filepath.Join(site, file)
		}
		if !filepath.IsLocal(file) {
			return
		}
		if file == rel {
			self = true
		}
		if file == filepath.Join(site, "playwright/driver/package/package.json") && strings.HasPrefix(filepath.Base(filepath.Dir(rel)), "playwright-") {
			browser = true
		}
		if size, ok := v.candidates[file]; ok && (row[2] == "" || row[2] == strconv.FormatInt(size, 10)) && strings.HasPrefix(row[1], "sha256=") {
			if _, cached := digests[file]; !cached {
				digests[file] = recordDigestForFile(ctx, filepath.Join(v.root, file), size)
			}
			if digests[file] == row[1] {
				claims = append(claims, file)
				digests[file] = "" // Already claimed. Ignore duplicate rows.
			}
		}
	}
}

// Hash only sensitive candidates named by the package, never the full environment.
func recordDigestForFile(ctx context.Context, path string, size int64) string {
	st, err := os.Lstat(path)
	if err != nil || !availableFile(st) || st.Size() != size {
		return ""
	}
	f := openRegular(path, st)
	if f == nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	for left := size; left > 0; {
		if ctx.Err() != nil {
			return ""
		}
		n, err := io.CopyN(h, f, min(left, 256<<10))
		if err != nil {
			return ""
		}
		left -= n
	}
	if ctx.Err() != nil || !(evidenceGroup{{path, st}}).unchanged() {
		return ""
	}
	return "sha256=" + base64.RawURLEncoding.EncodeToString(h.Sum(nil))
}
