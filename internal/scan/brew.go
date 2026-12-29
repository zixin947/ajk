package scan

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/quiet"
	"github.com/zixin947/ajk/internal/safety/check"
)

var ErrBrewChanged = errors.New("Homebrew 下载项已变化，请重新扫描")
var errBrewPath = errors.New("无法确认 Homebrew 使用标准缓存位置")
var errBrewLayout = errors.New("Homebrew 下载目录含其他文件、文件夹或链接")

// BrewEntry is an immediate child of one of three pinned directories.
// Names and file identities never come from the web client or saved state.
type BrewEntry struct {
	Dir  string
	Info os.FileInfo
}
type BrewList struct {
	Root, Downloads, Cask os.FileInfo
	Entries               []BrewEntry
	Links                 int
}

func brewLocation(ctx context.Context, home, root string) bool {
	if env, ok := os.LookupEnv("HOMEBREW_CACHE"); ok && env != root && env != root+"/" {
		return false
	}
	bin, e := exec.LookPath("brew")
	if e != nil || !filepath.IsAbs(bin) {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := quiet.Run(exec.CommandContext(ctx, bin, "--cache"))
	cmd.Dir = home
	cmd.Env = append(os.Environ(), "HOMEBREW_NO_AUTO_UPDATE=1", "HOMEBREW_NO_ANALYTICS=1", "HOMEBREW_NO_ENV_HINTS=1")
	cmd.WaitDelay = time.Second
	b, e := cmd.Output()
	return e == nil && strings.TrimSuffix(string(b), "\n") == root
}

func brewFiles(ctx context.Context, home, root string) (*BrewList, error) {
	path := filepath.Join(root, "downloads")
	if runtime.GOOS != "darwin" || root != appdir.ToolCaches(home)["brew"] || !realDir(path) || !sameVolume(home, path) || !brewLocation(ctx, home, root) || !realDir(path) {
		return nil, errBrewPath
	}
	r, e := os.Lstat(root)
	if e != nil {
		return nil, errBrewPath
	}
	d, e := os.Lstat(path)
	if e != nil {
		return nil, errBrewPath
	}
	out := &BrewList{Root: r, Downloads: d}
	entries, e := os.ReadDir(path)
	if e != nil {
		return nil, errBrewLayout
	}
	files := make(map[string]bool, len(entries))
	for _, entry := range entries {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		name := entry.Name()
		info, e := entry.Info()
		if e != nil || !info.Mode().IsRegular() || strings.HasPrefix(name, ".") || check.Entry(name, true) != "" || check.DatabaseName(name) != "" || !sameVolume(home, filepath.Join(path, name)) {
			return nil, errBrewLayout
		}
		if _, links, err := linkKey(info, filepath.Join(path, name)); err != nil || links > 1 {
			return nil, errBrewLayout
		}
		switch strings.ToLower(name) {
		case "auth.json", "credentials.json", "credentials.toml", "settings.json", "config.toml", "cookies", "history.json", "login.json":
			return nil, errBrewLayout
		}
		files[name] = true
		out.Entries = append(out.Entries, BrewEntry{"downloads", info})
	}
	for _, dir := range []string{".", "Cask"} {
		parent := filepath.Join(root, dir)
		if dir == "Cask" {
			f, e := os.Lstat(parent)
			if os.IsNotExist(e) || e == nil && !f.IsDir() {
				continue
			}
			if e != nil || !realDir(parent) || !sameVolume(home, parent) {
				return nil, errBrewPath
			}
			out.Cask = f
		}
		children, e := os.ReadDir(parent)
		if e != nil {
			return nil, errBrewLayout
		}
		for _, entry := range children {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if entry.Type()&os.ModeSymlink == 0 {
				continue
			}
			info, e := entry.Info()
			if e != nil || info.Mode()&os.ModeSymlink == 0 {
				return nil, ErrBrewChanged
			}
			raw, e := os.Readlink(filepath.Join(parent, entry.Name()))
			if e != nil {
				return nil, ErrBrewChanged
			}
			// Never resolve through an intermediate symlink, or collect old dangling links.
			name := filepath.Base(raw)
			if !files[name] {
				continue
			}
			rel, _ := filepath.Rel(parent, filepath.Join(path, name))
			if raw != filepath.Join(path, name) && raw != rel && raw != "./"+rel {
				continue
			}
			out.Entries = append(out.Entries, BrewEntry{dir, info})
			out.Links++
		}
	}
	return out, nil
}

func (i *Item) brewCache(ctx context.Context, home string) {
	root := i.Path
	i.DeleteMode = ReportOnly
	i.Protected = "仅显示 Homebrew 缓存占用"
	i.Notice = "仅显示 Homebrew 缓存占用"
	path := filepath.Join(root, "downloads")
	st, e := os.Lstat(path)
	if os.IsNotExist(e) {
		return
	}
	if e != nil || !st.IsDir() || !realDir(path) {
		i.Protected = errBrewPath.Error()
		return
	}
	i.Path = path
	i.ID = fmt.Sprintf("%x", sha256.Sum256([]byte(path)))
	list, err := brewFiles(ctx, home, root)
	if err != nil {
		i.Protected = err.Error()
		return
	}
	if len(list.Entries) == 0 {
		return
	}
	i.brew = list
	i.BrewLinks = list.Links
	i.DeleteMode = Permanent
	i.Protected = ""
	i.Notice = "只清 Homebrew 下载件，需要时会重新下载"
}

// The private manifest cannot be restored from a scan JSON or manufactured
// by changing a report-only row's deletion mode.
func (i *Item) BrewDownloads(home string) bool {
	return runtime.GOOS == "darwin" && i.Kind == ToolCache && i.Tool == "brew" && i.DeleteMode == Permanent && i.Rebuildable && i.brew != nil &&
		i.Path == filepath.Join(appdir.ToolCaches(home)["brew"], "downloads") && i.ID == fmt.Sprintf("%x", sha256.Sum256([]byte(i.Path))) && i.BrewLinks == i.brew.Links
}

func (i *Item) RecheckBrew(ctx context.Context, home string) (*BrewList, error) {
	if !i.BrewDownloads(home) || i.Protected != "" || i.Size.Status != "complete" {
		return nil, errBrewPath
	}
	fresh, e := brewFiles(ctx, home, filepath.Dir(i.Path))
	if e != nil {
		return nil, e
	}
	same := func(a, b BrewEntry) bool {
		return a.Dir == b.Dir && a.Info.Name() == b.Info.Name() && os.SameFile(a.Info, b.Info) && a.Info.Mode() == b.Info.Mode() && a.Info.Size() == b.Info.Size() && a.Info.ModTime().Equal(b.Info.ModTime())
	}
	if !os.SameFile(fresh.Root, i.brew.Root) || !os.SameFile(fresh.Downloads, i.brew.Downloads) || fresh.Links != i.brew.Links ||
		fresh.Links > 0 && (fresh.Cask == nil) != (i.brew.Cask == nil) || fresh.Cask != nil && i.brew.Cask != nil && !os.SameFile(fresh.Cask, i.brew.Cask) ||
		!slices.EqualFunc(fresh.Entries, i.brew.Entries, same) {
		return nil, ErrBrewChanged
	}
	// Retain the original ctime for the descriptor-relative check. In-place
	// writes can preserve both the length and the modification time.
	fresh.Entries = slices.Clone(i.brew.Entries)
	return fresh, nil
}
