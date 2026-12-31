package scan

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"strconv"
	"syscall"
	"time"
)

// Electron's macOS framework embeds ELECTRON_VERSION as CFBundleVersion.
// Do not use the editor's frequently changing marketing version.
type bundleInfo struct {
	CFBundleExecutable, CFBundleVersion, CFBundlePackageType, CFBundleIdentifier string
}

func readBundleInfo(path string) bundleInfo {
	var b bundleInfo
	info, e := os.Lstat(path)
	if e != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 || !realDir(filepath.Dir(path)) {
		return b
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	raw, e := exec.CommandContext(ctx, "/usr/bin/plutil", "-convert", "json", "-o", "-", "--", path).Output()
	if e != nil || json.Unmarshal(raw, &b) != nil {
		return bundleInfo{}
	}
	return b
}
func cursorVersion(home string) string {
	app := filepath.Join(home, "Applications/Cursor.app")
	// Alternate scan homes must never inherit system application evidence.
	if account, err := user.Current(); filepath.Dir(home) == "/Users" && err == nil && account.HomeDir == home {
		const system = "/Applications/Cursor.app"
		if _, err := os.Lstat(system); !os.IsNotExist(err) {
			if _, err = os.Lstat(app); !os.IsNotExist(err) {
				return ""
			} // ambiguous installation
			app = system
		}
	}
	contents := filepath.Join(app, "Contents")
	fw := filepath.Join(contents, "Frameworks/Electron Framework.framework/Versions/A")
	if !realDir(contents) || !realDir(fw) || !realDir(filepath.Join(contents, "MacOS")) ||
		!executableFile(filepath.Join(contents, "MacOS/Cursor")) || !executableFile(filepath.Join(fw, "Electron Framework")) {
		return ""
	}
	// A newer active framework alongside an old Versions/A is not proof.
	current := filepath.Join(filepath.Dir(fw), "Current")
	if target, err := os.Readlink(current); !os.IsNotExist(err) && (err != nil || target != "A") {
		return ""
	}
	host := readBundleInfo(filepath.Join(contents, "Info.plist"))
	if host.CFBundleIdentifier != "com.todesktop.230313mzl4w4u92" || host.CFBundleExecutable != "Cursor" {
		return ""
	}
	bundle := readBundleInfo(filepath.Join(fw, "Resources/Info.plist"))
	parts := releaseNumber.FindStringSubmatch(bundle.CFBundleVersion)
	if bundle.CFBundleExecutable != "Electron Framework" || bundle.CFBundlePackageType != "FMWK" || parts == nil {
		return ""
	}
	major, _ := strconv.Atoi(parts[1])
	// See docs/subsystems/safety.md before extending this range.
	if major < 40 || major > 43 {
		return ""
	}
	return bundle.CFBundleVersion
}

var pageDir = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-4[a-f0-9]{3}-[89ab][a-f0-9]{3}-[a-f0-9]{12}$`)
var pageFile = regexp.MustCompile(`^(0|[1-9][0-9]*)$`)

// The signature binds selection to every entry, not just the root mtime.
// Renaming the root for deletion does not change the relative names.
func blobLayout(ctx context.Context, path string) (string, error) {
	invalid := errors.New("临时文件目录含未识别的文件、目录或链接")
	if !realDir(path) {
		return "", invalid
	}
	parent, e := os.Lstat(filepath.Dir(path))
	if e != nil {
		return "", e
	}
	device := parent.Sys().(*syscall.Stat_t).Dev
	h := sha256.New()
	n := 0
	err := filepath.WalkDir(path, func(p string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		rel, err := filepath.Rel(path, p)
		if err != nil || d.Type()&os.ModeSymlink != 0 {
			return invalid
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		stat := info.Sys().(*syscall.Stat_t)
		if stat.Dev != device {
			return invalid
		}
		if p != path {
			if d.IsDir() {
				if !pageDir.MatchString(rel) {
					return invalid
				}
			} else {
				if !pageDir.MatchString(filepath.Dir(rel)) || !pageFile.MatchString(d.Name()) || !info.Mode().IsRegular() || stat.Nlink != 1 {
					return invalid
				}
				n++
			}
		}
		fmt.Fprintf(h, "%s:%d:%d:%d:%d\n", rel, stat.Dev, stat.Ino, info.Size(), info.ModTime().UnixNano())
		return nil
	})
	if err != nil {
		return "", err
	}
	if n == 0 {
		return "", errors.New("没有可核实的临时文件")
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func init() {
	cursorBlob = func(home, root, original, stage string) *Item {
		path := filepath.Join(root, "blob_storage")
		if original != "" && path != original {
			return nil
		}
		actual := path
		if stage != "" {
			actual = stage
		}
		if !realDir(actual) {
			return nil
		}
		version := cursorVersion(home)
		if version == "" {
			return nil
		}
		i := agentArtifact(home, "cursor", path, "")
		i.StorageKind = "blob"
		i.blobVersion = version
		i.Notice = "重开 Cursor 通常也会清掉上次留下的临时文件。"
		ctx, cancel := context.WithTimeout(context.Background(), measureLimit)
		defer cancel()
		proof, e := blobLayout(ctx, actual)
		if e != nil {
			i.Protected = e.Error()
			i.BlobState = "invalid"
			var pathErr *os.PathError
			if errors.As(e, &pathErr) || ctx.Err() != nil {
				i.BlobState = "unknown"
				i.Protected = "无法核实临时文件目录"
			}
			i.DeleteMode = ReportOnly
			i.Rebuildable = false
		} else {
			i.blobProof = proof
			i.BlobBatch = proof
			i.BlobState = "ready"
		}
		return &i
	}
	checkBlob = blobLayout
}
