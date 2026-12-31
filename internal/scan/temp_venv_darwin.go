package scan

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// SHA-256 of stock uv 0.7.6 files, replacing the literal installation
// directory with @VENV@. Unknown templates stay manual.
var uvBootstrap = map[string]string{
	".gitignore":           "684888c0ebb17f374298b65ee2807526c066094c701bcc7ebbe1c1095f494fc1",
	".lock":                "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
	"CACHEDIR.TAG":         "5953156d7e0c564a427251316eaf26f8870e6483ae2197f916b630e4f93e31ae",
	"bin/activate":         "e4bdf226a3c9b62ece45d2d11fdac23e206952492f858df485f80257ef6f7f83",
	"bin/activate.bat":     "9b8f4690c7747b07fcb74476360dc89d5012d96a1a670164bbc7e5edeba06850",
	"bin/activate.csh":     "e75ddfa21f5d2a77a0db4233739dc5f5de9420b606f85b00f265e53ce4a43ad0",
	"bin/activate.fish":    "845bd52f738bb42ae581c87c17b1bcaf9cde1a26895c6f97b1ecf60bd87e7e40",
	"bin/activate.nu":      "41089101c3bd6f21fe6ec8dad2cc234395e5fe7209e8bf60b5ce9493011bc10f",
	"bin/activate.ps1":     "0d2b3468e9dfba613ca755032b1e6620412ba562830fa46082e18f772635cf44",
	"bin/activate_this.py": "61f37b001cbb256bed39402f68606b36ebf0d231ef80e45c0c62dd8d33df0d79",
	"bin/deactivate.bat":   "36257f0f0ca66917c9380eb5916fccbd0dd4f549110b6fbfa08ad4544ee6445f",
	"bin/pydoc.bat":        "25e0881364bbc709f46aca6b9d6e918774aa190ad86dfb824764fa8e24a5229f",
	"_virtualenv.pth":      "69ac3d8f27e679c81b94ab30b3b56e9cd138219b1ba94a1fa3606d5a76a1433d",
	"_virtualenv.py":       "6cf30c56faf2a55228914dbbd17f8088ed371ebb08f5e7fa6fd931f913fcaf1d",
}

var uvConfig = regexp.MustCompile(`^home = (/[A-Za-z0-9_./+@-]+/bin)
implementation = CPython
uv = [0-9]+\.[0-9]+\.[0-9]+
version_info = (3\.[0-9]+)\.[0-9]+
include-system-site-packages = false
?$`)

func venvProof(ctx context.Context, root, original string, files map[string]os.FileInfo) bool {
	cfg := uvConfig.FindStringSubmatch(string(tempRead(filepath.Join(root, "pyvenv.cfg"), files["pyvenv.cfg"], 1024)))
	if cfg == nil || filepath.Clean(cfg[1]) != cfg[1] {
		return false
	}
	delete(files, "pyvenv.cfg")
	site := "lib/python" + cfg[2] + "/site-packages/"
	for _, name := range []string{"bin/python", "bin/python3", "bin/python" + cfg[2]} {
		st := files[name]
		if st == nil || st.Mode()&os.ModeSymlink == 0 {
			return false
		}
		target, e := os.Readlink(filepath.Join(root, name))
		if e != nil {
			return false
		}
		if name == "bin/python" {
			if target != cfg[1]+"/python3" && target != cfg[1]+"/python"+cfg[2] && target != cfg[1]+"/python" {
				return false
			}
		} else if target != "python" {
			return false
		}
		delete(files, name)
	}
	for key, want := range uvBootstrap {
		name := key
		if strings.HasPrefix(name, "_virtualenv.") {
			name = site + key
		}
		st := files[name]
		if st == nil {
			continue
		}
		b := tempRead(filepath.Join(root, name), st, 64<<10)
		if b == nil || bytes.Contains(b, []byte("@VENV@")) {
			return false
		}
		if name == "bin/activate_this.py" {
			if bytes.Contains(b, []byte("@VERSION@")) {
				return false
			}
			b = bytes.ReplaceAll(b, []byte("python"+cfg[2]), []byte("python@VERSION@"))
		} else if strings.HasPrefix(name, "bin/") {
			b = bytes.ReplaceAll(b, []byte(original), []byte("@VENV@"))
		}
		if fmt.Sprintf("%x", sha256.Sum256(b)) != want {
			return false
		}
		delete(files, name)
	}
	var records []string
	for name := range files {
		if strings.HasSuffix(name, ".pyc") || strings.Contains(name, "/__pycache__/") {
			dir := filepath.Dir(name)
			tag := ".cpython-" + strings.ReplaceAll(cfg[2], ".", "") + ".pyc"
			base, ok := strings.CutSuffix(filepath.Base(name), tag)
			if !ok || base == "" || filepath.Base(dir) != "__pycache__" || files[filepath.Join(filepath.Dir(dir), base+".py")] == nil {
				return false
			}
		}
		if strings.HasPrefix(name, site) && strings.HasSuffix(name, ".dist-info/RECORD") && strings.Count(strings.TrimPrefix(name, site), "/") == 1 {
			records = append(records, name)
		}
	}
	if len(records) == 0 {
		return false
	}
	for _, record := range records {
		if ctx.Err() != nil || !venvRecord(ctx, root, site, record, files) {
			return false
		}
	}
	// Unhashed pyc headers can be copied onto arbitrary bytes. Require a
	// RECORD digest for bytecode too, plus its source and interpreter tag.
	return len(files) == 0
}

func venvRecord(ctx context.Context, root, site, record string, files map[string]os.FileInfo) bool {
	b := tempRead(filepath.Join(root, record), files[record], 8<<20)
	r := csv.NewReader(bytes.NewReader(b))
	r.FieldsPerRecord = 3
	self, hashed := false, false
	for {
		row, e := r.Read()
		if e == io.EOF {
			return self && hashed
		}
		if e != nil || ctx.Err() != nil {
			return false
		}
		rel := row[0]
		name := site + rel
		if strings.HasPrefix(rel, "../../../bin/") {
			name = strings.TrimPrefix(rel, "../../../")
			if filepath.Dir(name) != "bin" {
				return false
			}
		} else if !filepath.IsLocal(rel) || filepath.Clean(rel) != rel {
			return false
		}
		st := files[name]
		if st == nil || !st.Mode().IsRegular() {
			return false
		}
		delete(files, name)
		if name == record {
			if row[1] != "" || row[2] != "" {
				return false
			}
			self = true
			continue
		}
		if strings.HasSuffix(name, ".dist-info/RECORD") || row[2] != strconv.FormatInt(st.Size(), 10) {
			return false
		}
		sum := tempDigest(ctx, filepath.Join(root, name), st, sha256.New())
		if sum == nil || row[1] != "sha256="+base64.RawURLEncoding.EncodeToString(sum) {
			return false
		}
		hashed = true
	}
}
