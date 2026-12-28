package scan

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// The macOS installer creates its alias last, after extraction and chmod.
var releaseBoundary func(string) (func(fs.DirEntry) bool, error)

var chromiumEntry = regexp.MustCompile(`^(index|data_([0-9]|[1-9][0-9]|1[0-9]{2}|2[0-4][0-9]|25[0-5])|f_[0-9a-f]{6,7}|[a-f0-9]{16}_[01s]|todelete_[a-f0-9]{16}_[01s]_[0-9]+)$`)

func chromiumPath(cache, rel string, dir bool) bool {
	switch cache {
	case "Cache":
		if rel == "Cache_Data" || rel == "No_Vary_Search" {
			return dir
		}
		if strings.HasPrefix(rel, "No_Vary_Search/") {
			return !dir && (rel == "No_Vary_Search/journal.baj" || rel == "No_Vary_Search/snapshot.baf")
		}
		rel = strings.TrimPrefix(rel, "Cache_Data/")
	case "Code Cache":
		group, child, found := strings.Cut(rel, "/")
		if group != "js" && group != "wasm" && group != "webui_js" {
			return false
		}
		if !found {
			return dir
		}
		rel = child
	case "GPUCache":
	default:
		return false
	}
	if dir {
		return rel == "index-dir"
	}
	return rel == "index-dir/the-real-index" || rel == "index-dir/temp-index" || chromiumEntry.MatchString(rel)
}

var checkBlob func(context.Context, string) (string, error)

func (i *Item) checkLayout(ctx context.Context) error {
	if i.StorageKind == "blob" {
		if checkBlob == nil || i.Kind != AgentCache || i.blobProof == "" {
			return errors.New("临时文件未经核实")
		}
		proof, err := checkBlob(ctx, i.Path)
		if err != nil {
			return err
		}
		if proof != i.blobProof {
			return errors.New("临时文件在扫描后有变化")
		}
		return nil
	}
	if i.Kind == ToolCache && i.Tool == "xcode-derived" {
		entries, e := os.ReadDir(i.Path)
		if e != nil {
			return errors.New("无法核实 Xcode 项目目录")
		}
		for _, d := range entries {
			switch d.Name() {
			case "Build", "Logs", "Index.noindex", "SourcePackages", "Index", "SymbolCache", "TextIndex", "XCBuildData":
				if d.IsDir() {
					continue
				}
			case "info.plist", ".DS_Store", "OpenQuickly-ReferencedFrameworks.index-v1", "scm.plist":
				if d.Type().IsRegular() {
					continue
				}
			}
			return errors.New("Xcode 项目目录含不认识的文件或目录")
		}
		return nil
	}
	desktop := i.Kind == AgentCache && i.Agent != "opencode"
	codex := i.Kind == AgentVersion && i.Agent == "codex"
	if !desktop && !codex {
		return nil
	}
	cache := filepath.Base(i.Path)
	if strings.HasPrefix(cache, ".") {
		cache, _, _ = strings.Cut(cache[1:], ".ajk-deleting-")
	}
	reason := errors.New("网页缓存含不认识的文件、目录或链接")

	if !realDir(i.Path) {
		return reason
	}
	var original func(fs.DirEntry) bool
	if codex {
		reason = errors.New("Codex 发行目录含不认识的文件、目录或链接")
		if releaseBoundary == nil {
			return reason
		}
		var err error
		original, err = releaseBoundary(i.Path)
		if err != nil {
			return reason
		}
	}
	return filepath.WalkDir(i.Path, func(p string, d fs.DirEntry, e error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if e != nil {
			return reason
		}
		if i.Path == p {
			return nil
		}
		rel := filepath.ToSlash(strings.TrimPrefix(p, i.Path+string(filepath.Separator)))
		if codex && rel == "codex" {
			target, e := os.Readlink(p)
			if e == nil && target == "bin/codex" {
				return nil
			}
			return reason
		}
		if !d.IsDir() && !d.Type().IsRegular() {
			return reason
		}
		if d.Name() == ".DS_Store" && d.Type().IsRegular() {
			return nil
		}
		if desktop {
			if !chromiumPath(cache, rel, d.IsDir()) {
				return reason
			}
			return nil
		}
		first, _, nested := strings.Cut(rel, "/")
		switch first {
		case "bin", "codex-path", "codex-resources":
			if !nested && !d.IsDir() {
				return reason
			}
		case "codex-package.json":
			if nested || d.IsDir() {
				return reason
			}
		default:
			return reason
		}
		if !original(d) {
			return errors.New("Codex 发行目录含安装后新增或改动的文件")
		}
		return nil
	})
}
