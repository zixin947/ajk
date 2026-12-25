package scan

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

var toolDirs = map[string]string{
	"cargo-registry-cache": ".cargo/registry/cache",
	"cargo-registry-src":   ".cargo/registry/src",
	"cargo-checkouts":      ".cargo/git/checkouts",
	"gradle":               ".gradle/caches",
	"playwright":           "Library/Caches/ms-playwright",
}

const derivedRoot = "Library/Developer/Xcode/DerivedData"

func (i *Item) DirectCleanup() bool {
	return i.AgentCleanup() || i.Kind == ToolCache && (i.Tool == "xcode-derived" || strings.HasPrefix(i.Tool, "cargo-"))
}
func toolRow(tool, path string) Item {
	i := Item{Kind: ToolCache, ID: fmt.Sprintf("%x", sha256.Sum256([]byte(path))), Tool: tool, Path: path, Project: Project{Root: filepath.Dir(path), Name: "开发工具缓存"}, DeleteMode: Permanent, Rebuildable: true}
	if strings.HasPrefix(tool, "cargo-") {
		i.Notice = "Cargo 需要重新下载或解包，离线时可能无法构建"
	}
	if tool == "gradle" || tool == "playwright" {
		i.DeleteMode = ReportOnly
		i.Protected = "仅显示占用"
		i.Notice = "共享缓存或浏览器安装，无法安全预估移除范围"
	}
	return i
}
func (s *scanner) extraTools(home string) {
	if runtime.GOOS != "darwin" {
		return
	}
	for k, rel := range toolDirs {
		path := filepath.Join(home, rel)
		if realDir(path) {
			i := toolRow(k, path)
			if i.DirectCleanup() && !sameVolume(home, path) {
				i.DeleteMode = ReportOnly
				i.Protected = "缓存目录跨设备"
			} else if err := i.CheckPackages(s.ctx); err != nil {
				i.DeleteMode = ReportOnly
				i.Protected = err.Error()
			}
			s.result.Items = append(s.result.Items, i)
		}
	}
	root := filepath.Join(home, derivedRoot)
	if !realDir(root) {
		return
	}
	entries, e := os.ReadDir(root)
	if e != nil {
		return
	}
	for _, ent := range entries {
		if s.ctx.Err() != nil {
			return
		}
		if !ent.IsDir() {
			continue
		}
		path := filepath.Join(root, ent.Name())
		i := toolRow("xcode-derived", path)
		i.Project.Name = ent.Name()
		if project, notice, ok := workspaceInfo(s.ctx, home, path, path); ok {
			i.Project = project
			i.Notice = notice
			if err := i.CheckPackages(s.ctx); err != nil {
				i.DeleteMode = ReportOnly
				i.Protected = err.Error()
			}
		} else {
			i.Protected = "无法核实 Xcode 工作区路径"
			i.DeleteMode = ReportOnly
		}
		s.result.Items = append(s.result.Items, i)
	}
}
func workspaceInfo(ctx context.Context, home, path, actual string) (Project, string, bool) {
	bad := Project{}
	if filepath.Dir(path) != filepath.Join(home, derivedRoot) || !realDir(actual) {
		return bad, "", false
	}
	plist := filepath.Join(actual, "info.plist")
	st, e := os.Lstat(plist)
	if e != nil || !st.Mode().IsRegular() || st.Size() > 1<<20 {
		return bad, "", false
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	b, e := exec.CommandContext(ctx, "/usr/bin/plutil", "-extract", "WorkspacePath", "raw", "-o", "-", plist).Output()
	project := strings.TrimSuffix(string(b), "\n")
	ext := filepath.Ext(project)
	name := strings.TrimSuffix(filepath.Base(project), ext)
	suffix, ok := strings.CutPrefix(filepath.Base(path), name+"-")
	if e != nil || !ok || suffix == "" || strings.Contains(suffix, "-") || name == "" || strings.ContainsAny(project, "\r\n\x00") || filepath.Clean(project) != project || !contains(home, project) || !realDir(filepath.Dir(project)) || ext != ".xcworkspace" && ext != ".xcodeproj" {
		return bad, "", false
	}
	note := "Xcode 会重新生成构建数据和索引"
	if missingLocal(home, project) {
		note = "项目已不在，原路径未找到工作区"
	} else if !realDir(project) {
		return bad, "", false
	}
	return Project{Root: project, Name: name}, note, true
}
func toolAllowed(home string, i Item, stage string) bool {
	if i.Agent != "" || i.ID != toolRow(i.Tool, i.Path).ID {
		return false
	}
	actual := i.Path
	if stage != "" {
		actual = stage
	}
	if !realDir(actual) || !sameVolume(home, actual) {
		return false
	}
	if i.Tool == "xcode-derived" {
		p, note, ok := workspaceInfo(context.Background(), home, i.Path, actual)
		return ok && p.Root == i.Project.Root && note == i.Notice && i.Size.Status == "complete" && !i.LastActivity.IsZero() && time.Since(i.LastActivity) >= 7*24*time.Hour
	}
	rel, ok := toolDirs[i.Tool]
	return ok && strings.HasPrefix(i.Tool, "cargo-") && i.Path == filepath.Join(home, rel)
}
