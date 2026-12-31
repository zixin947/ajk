package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"github.com/zixin947/ajk/internal/trend"
	"io"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/scan"
)

func discoveryHelp(original string) string {
	if runtime.GOOS == "darwin" {
		return "不从会话添加项目目录，仍会读取记录统计占用"
	}
	return original
}

func runScan(args []string, out, errs io.Writer) int {
	flags := flag.NewFlagSet("scan", flag.ContinueOnError)
	flags.SetOutput(errs)
	noAgentRoots := flags.Bool("no-agent-roots", false, discoveryHelp("skip session discovery"))
	picker := flags.Bool("interactive-defaults", false, "预览交互清理的默认勾选，不执行删除")
	machine := flags.Bool("json", false, "emit JSON")
	var roots []string
	flags.Func("root", "override scan root (repeatable)", func(path string) error {
		if path == "" {
			return fmt.Errorf("empty root")
		}
		roots = append(roots, path)
		return nil
	})
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 {
		flags.Usage()
		return 2
	}
	paths, err := appdir.Resolve()
	if err != nil {
		fmt.Fprintln(errs, err)
		return 1
	}
	config, err := paths.ReadConfig()
	if err != nil {
		fmt.Fprintln(errs, "config:", err)
		return 1
	}
	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintln(errs, err)
		return 1
	}
	var result scan.Result
	if runtime.GOOS == "darwin" && len(roots) == 0 && !*noAgentRoots {
		result = scan.RunPhased(context.Background(), home, config, nil, nil, func(scan.Result) {})
	} else {
		result = scan.RunWithDiscovery(home, config, roots, !*noAgentRoots)
	}
	if len(roots) == 0 && !*noAgentRoots {
		result.Remember()
		trend.Record(paths, result, time.Now(), true)
	}
	if *picker {
		result.InteractiveDefaults(config.Preferences.ManualTools)
	}
	inspector := safety.NewProjectInspector(context.Background(), safety.Policy{Home: home, Roots: result.Roots}, result.Items)
	inspector.Items = result.Items
	hasTree := false
	for i, item := range result.Items {
		if item.DefaultSelected && inspector.ProjectBusy(item) {
			result.Items[i].DefaultSelected = false
			result.ReclaimableBytes -= item.Size.Estimate()
		}
		if item.TempRemainder() || *picker && (item.Temporary() || item.LinkedRoot != "" && (item.Kind == scan.Dependency || item.Kind.BuildLike())) || item.DirectCleanup() || item.Kind == scan.Worktree || item.Kind == scan.TestOutput || inspector.Occupied(item.Path) {
			hasTree = hasTree || item.Kind == scan.Worktree
			if item.Temporary() {
				result.Items[i].Protected = inspector.TempBusy(item)
			} else {
				result.Items[i].Protected = inspector.Inspect(context.Background(), item)
			}
			inspector.Attach(&result.Items[i])
			if result.Items[i].Protected != "" && result.Items[i].DefaultSelected {
				result.Items[i].DefaultSelected = false
				result.ReclaimableBytes -= item.Size.Estimate()
			}
		}
	}

	if inspector.Warning != "" {
		result.Warnings = append(result.Warnings, inspector.Warning)
	}
	if hasTree && runtime.GOOS == "windows" {
		result.Warnings = append(result.Warnings, "工作树删除时再检测占用")
	}
	if hasTree && !*machine {
		fmt.Fprintln(out, "工作树远端状态仅依据本地远端跟踪分支，未联网更新")
	}
	result.Items, _ = scan.TempRows(result.Items)
	if *machine {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		if err := enc.Encode(result); err != nil {
			fmt.Fprintln(errs, err)
			return 1
		}
		return 0
	}
	for _, w := range result.Warnings {
		fmt.Fprintln(errs, w)
	}
	last := ""
	for _, item := range result.Items {
		if last != item.Project.Root {
			last = item.Project.Root
			fmt.Fprintf(out, "\n%q (%q)\n", item.Project.Name, last)
			if len(item.Project.Agents) > 0 {
				fmt.Fprintln(out, "项目 Agent:", strings.Join(item.Project.Agents, ", "))
			}
		}
		mark := " "
		if item.DefaultSelected {
			mark = "x"
		}
		owner := item.Agent
		if owner == "" {
			owner = "未知"
		}
		if item.DisplayName != "" {
			owner += " " + item.DisplayName
		}
		age := "未知"
		if !item.LastActivity.IsZero() {
			age = formatAge(time.Since(item.LastActivity))
		}
		fmt.Fprintf(out, "[%s] %s %s %s (%s) 最近活动 %s %q\n", mark, item.Kind, owner, formatSize(item.Size.Bytes), item.Size.Status, age, item.Path)
		if item.Size.Freeable != nil && item.Tool != "uv" && len(item.ExtraPaths) == 0 && item.DeleteMode != scan.ReportOnly {
			fmt.Fprintln(out, "  实际约能腾出", formatSize(item.Size.Estimate()))
		}
		if item.ProjectActivity != "" {
			if v, e := time.Parse(time.RFC3339Nano, item.ProjectActivity); e == nil {
				fmt.Fprintln(out, "  项目活动", formatAge(time.Since(v)))
			}
		}
		if item.Restore != "" {
			fmt.Fprint(out, "  恢复依据 ", item.Restore)
			if item.RestoreDir != "" {
				fmt.Fprintf(out, "，在 %q", item.RestoreDir)
			}
			if item.RestoreCommand != "" {
				if item.RestoreDir == "" {
					fmt.Fprint(out, "，")
				} else {
					fmt.Fprint(out, " ")
				}
				fmt.Fprint(out, "运行 ", item.RestoreCommand)
			}
			fmt.Fprintln(out)
		}
		if item.Merged != "" {
			fmt.Fprintf(out, "  合并至 %q %s（仅本地记录）\n", item.MergedInto, item.Merged)
		}
		if item.Notice != "" {
			fmt.Fprintln(out, item.Notice)
		}
		if item.CreatedAt != nil {
			fmt.Fprintf(out, "  会话 %q 写入时间 %s\n", item.Session, item.CreatedAt.Format(time.RFC3339))
		}
		if item.Protected != "" {
			fmt.Fprintln(out, "  保护", item.Protected)
		}
	}
	for _, b := range result.Branches {
		fmt.Fprintf(out, "旧分支 %q %q 合并至 %q %s %s\n", b.Repo, b.Name, b.MergedInto, b.Merged, b.Protected)
	}
	if len(result.Inventory) > 0 {
		fmt.Fprintln(out, "仅显示占用（与清理项可能重叠，不累加）")
		for _, row := range result.Inventory {
			note := ""
			if row.Partial {
				note = "（统计不完整）"
			}
			fmt.Fprintf(out, "%q %s%s %q %s\n", row.Project, formatSize(row.Bytes), note, row.Path, row.Reason)
		}
	}
	fmt.Fprintf(out, "%d 项，已统计 %s，默认选择预计可回收 %s\n", len(result.Items), formatSize(result.TotalBytes), formatSize(result.ReclaimableBytes))
	return 0
}

func formatSize(n int64) string {
	value := float64(n)
	for _, unit := range []string{"B", "KB", "MB", "GB"} {
		if value < 1000 || unit == "GB" {
			return fmt.Sprintf("%.1f %s", value, unit)
		}
		value /= 1000
	}
	return ""
}

func formatAge(age time.Duration) string {
	switch {
	case runtime.GOOS == "darwin" && age < 0:
		return "时间异常"
	case age >= 24*time.Hour:
		return fmt.Sprintf("%d 天前", age/(24*time.Hour))
	case age >= time.Hour:
		return fmt.Sprintf("%d 小时前", age/time.Hour)
	case age >= time.Minute:
		return fmt.Sprintf("%d 分钟前", age/time.Minute)
	default:
		return "刚刚"
	}
}
