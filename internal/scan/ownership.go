package scan

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Ownership separates a manual-only choice from a hard refusal.
func (i Item) Ownership(ctx context.Context) (notice, block string) {
	if platformOwnership != nil {
		if notice, block, known := platformOwnership(ctx, i); known {
			return notice, block
		}
	}
	if i.Kind != Build {
		return
	}
	parent, name := filepath.Dir(i.Path), filepath.Base(i.Path)
	switch name {
	case "bin":
		return "", checkBinFiles(ctx, i.Path)
	case "build":
		if runtime.GOOS == "darwin" && marker(parent, "CMakeLists.txt") {
			if _, err := os.Lstat(filepath.Join(i.Path, "CMakeCache.txt")); !os.IsNotExist(err) {
				return "", "可能是 CMake 构建目录，不能当作网页产物清理"
			}
		}
		if marker(parent, "build.gradle") {
			return
		}
		entries, err := os.ReadDir(i.Path)
		if err != nil {
			return "", "产物依据已变化"
		}
		for _, entry := range entries {
			n := strings.ToLower(entry.Name())
			if strings.HasSuffix(n, ".icns") || strings.HasSuffix(n, ".nsh") || strings.HasPrefix(n, "entitlements") && strings.HasSuffix(n, ".plist") {
				return "", "含打包资源"
			}
		}
	case "dist":
	default:
		return
	}
	if !marker(parent, "package.json") {
		return "", "产物依据已变化"
	}
	if _, err := git(ctx, parent, "check-ignore", "-q", "--", name+"/"); err == nil {
		return
	}
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		source := false
		err := filepath.WalkDir(i.Path, func(_ string, e fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			n := strings.ToLower(e.Name())
			if !e.IsDir() && !strings.HasSuffix(n, ".d.ts") {
				switch filepath.Ext(n) {
				case ".ts", ".tsx", ".mts", ".cts", ".vue", ".svelte", ".jsx":
					source = true
					return fs.SkipAll
				}
			}
			return nil
		})
		if source {
			return "", "含源码文件"
		}
		if err != nil {
			return "", "产物依据已变化"
		}
	}
	for d := parent; ; d = filepath.Dir(d) {
		if _, err := os.Lstat(filepath.Join(d, ".git")); !os.IsNotExist(err) {
			return "没有被 Git 忽略，可能有你自己放的文件", ""
		}
		if filepath.Dir(d) == d {
			break
		}
	}
	return "不在 Git 仓库里，可能有你自己放的文件", ""
}

const missingList = "没有编译清单，无法核对文件"

func readBuildList(path string) ([]byte, error) {
	const limit = 8 << 20
	info, e := os.Lstat(path)
	if e != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil, fs.ErrInvalid
	}
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, limit+1))
	if len(b) > limit {
		return nil, fs.ErrInvalid
	}
	return b, e
}

// Only manifest-listed dependency graphs can authorize adjacent assemblies.
func addRuntimeDLLs(path string, allowed map[string]bool) error {
	b, e := readBuildList(path)
	if e != nil {
		return e
	}
	var graph struct {
		Targets map[string]map[string]struct{ Runtime map[string]json.RawMessage }
	}
	if json.Unmarshal(b, &graph) != nil {
		return fs.ErrInvalid
	}
	for _, target := range graph.Targets {
		for _, lib := range target {
			for key := range lib.Runtime {
				if strings.EqualFold(filepath.Ext(key), ".dll") {
					allowed[filepath.Join(filepath.Dir(path), filepath.Base(key))] = true
				}
			}
		}
	}
	return nil
}

func checkBinFiles(ctx context.Context, dir string) string {
	original := filepath.Join(filepath.Dir(dir), "bin")
	allowed := map[string]bool{}
	obj := filepath.Join(filepath.Dir(dir), "obj")
	err := filepath.WalkDir(obj, func(p string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		n := d.Name()
		if d.IsDir() || !(strings.HasSuffix(n, ".FileListAbsolute.txt") || strings.HasPrefix(n, "PublishOutputs.") && strings.HasSuffix(n, ".txt")) {
			return nil
		}
		b, e := readBuildList(p)
		if e != nil {
			return e
		}
		for _, line := range strings.Split(strings.TrimPrefix(string(b), "\ufeff"), "\n") {
			path := strings.TrimSuffix(line, "\r")
			if !filepath.IsAbs(path) {
				continue
			}
			if dir != original && staged(filepath.Base(dir)) {
				rel, err := filepath.Rel(original, path)
				if err != nil || !filepath.IsLocal(rel) {
					continue
				}
				path = filepath.Join(dir, rel)
			}
			real, e := filepath.EvalSymlinks(path)
			if e != nil || !contains(dir, real) {
				continue
			}
			allowed[real] = true
			if strings.HasSuffix(real, ".deps.json") {
				if e := addRuntimeDLLs(real, allowed); e != nil {
					return e
				}
			}
		}
		return nil
	})
	if err != nil || len(allowed) == 0 {
		return missingList
	}
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// Finder leaves one in every folder it has shown.
		if d.IsDir() || finderFile(d) {
			return nil
		}
		info, e := d.Info()
		if e != nil {
			return e
		}
		ext := filepath.Ext(p)
		sidecar := (ext == ".xml" || ext == ".pdb") && allowed[strings.TrimSuffix(p, ext)+".dll"]
		if !info.Mode().IsRegular() || (!allowed[p] && !sidecar) {
			rel, _ := filepath.Rel(dir, p)
			return fmt.Errorf("含非编译生成的文件 %q", rel)
		}
		return nil
	})
	if err != nil {
		return err.Error()
	}
	return ""
}
