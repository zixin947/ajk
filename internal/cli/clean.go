package cli

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"

	"slices"
	"strconv"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/clean"
	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/scan"
)

type choice = clean.Choice
type plan = clean.Plan

func cleanDetails(item scan.Item) string {
	agent := item.Agent
	if item.DisplayName != "" {
		agent += " " + item.DisplayName
	}
	if item.Temporary() {
		if item.DeleteMode == scan.Trash {
			agent += " 移入废纸篓"
		} else {
			agent += " 永久删除"
		}
	}
	if item.Kind == scan.Worktree || item.Temporary() || item.Unlockable || item.AgentCleanup() {
		agent += " " + item.Notice
	}
	if item.Tool != "" {
		agent = item.Tool + " " + item.Notice
		if item.ToolBusy && item.Protected == "" {
			agent += " 正在使用，清理时若仍在忙就跳过"
		}
	}
	if agent == "" {
		agent = "未知"
	}
	age := "未知"
	if !item.LastActivity.IsZero() {
		age = formatAge(time.Since(item.LastActivity))
	}
	size := formatSize(item.Size.Estimate())
	if item.Tool == "brew" && item.BrewLinks > 0 {
		agent += fmt.Sprintf("，另含缓存根和 Cask 中的 %d 个下载链接", item.BrewLinks)
	}
	if len(item.ExtraPaths) > 0 {
		agent += fmt.Sprintf(" 另含元数据和过期执行缓存 %q，释放量待清理后确认", item.ExtraPaths)
	}
	if len(item.ExtraPaths) > 0 || item.Tool == "uv" || item.Tool == "brew" && item.DeleteMode == scan.ReportOnly {
		size = "总占用 " + formatSize(item.Size.Bytes)
	}
	return fmt.Sprintf("%s %s %s 最近活动 %s %q", item.Kind, agent, size, age, item.Path)
}

func confirm(p *plan, in io.Reader, out io.Writer, interactive bool, recheck ...func()) bool {
	protected, _ := scan.TempRows(p.Protected)
	for _, item := range protected {
		fmt.Fprintf(out, "保护 [%s] %s\n", item.Protected, cleanDetails(item))
	}
	input := bufio.NewScanner(in)
	for {
		rows, indices := clean.DisplayChoices(p.Items)
		for i, c := range rows {
			if !interactive && !p.DryRun && !c.Selected {
				continue
			}
			mark := " "
			if c.Selected {
				mark = "x"
			}
			fmt.Fprintf(out, "%d [%s] %s\n", i+1, mark, cleanDetails(c.Item))
		}
		if !interactive || len(p.Items) == 0 {
			break
		}
		fmt.Fprintln(out, "输入编号切换，a 恢复默认，n 全不选，回车结束")
		if !input.Scan() {
			return false
		}
		cmd := input.Text()
		if cmd == "" {
			break
		}
		if cmd == "a" || cmd == "n" {
			for i := range p.Items {
				p.Items[i].Selected = cmd == "a" && p.Items[i].DefaultSelected
			}
		} else if n, err := strconv.Atoi(cmd); err == nil && n > 0 && n <= len(rows) {
			for _, idx := range indices[rows[n-1].ID] {
				p.Items[idx].Selected = !rows[n-1].Selected
			}
		}
	}
	if interactive {
		for _, check := range recheck {
			check()
		}
		n := len(p.Protected)
		p.CheckSelectedPackages(context.Background())
		for _, item := range p.Protected[n:] {
			fmt.Fprintf(out, "保护 [%s] %s\n", item.Protected, cleanDetails(item))
		}
	}
	p.Total()
	for _, c := range p.Items {
		if c.Included != "" {
			fmt.Fprintf(out, "%q %s\n", c.Path, c.Included)
		}
	}
	fmt.Fprintf(out, "计划清理 %d 项，共 %s，保护 %d 项\n", p.Planned, formatSize(p.PlannedBytes), len(p.Protected))
	if !interactive || p.Planned == 0 {
		return true
	}
	if slices.ContainsFunc(p.Items, func(c choice) bool { return c.Selected && c.Kind == scan.Worktree }) {
		fmt.Fprintln(out, "删除后，绑定该 worktree 的 Agent 会话可能无法继续。")
	}
	if slices.ContainsFunc(p.Items, func(c choice) bool {
		return c.Selected && runtime.GOOS == "darwin" && (c.Kind == scan.ToolCache || c.AgentCleanup())
	}) {
		fmt.Fprintln(out, "以后可能需要重新下载或重新编译，离线时可能无法构建。")
	}
	if runtime.GOOS == "darwin" {
		var trash, permanent int64
		for _, c := range p.Items {
			if c.Selected && c.Included == "" {
				if c.DeleteMode == scan.Trash {
					trash += c.Size.Estimate()
				} else {
					permanent += c.Size.Estimate()
				}
			}
		}
		fmt.Fprintf(out, "永久删除 %s，移入废纸篓 %s。Agent 日志和会话不会清理。输入 yes 确认\n", formatSize(permanent), formatSize(trash))
	} else {
		fmt.Fprintln(out, "将清理所选项（产物永久删除，日志和会话进回收站），输入 yes 确认")
	}
	return input.Scan() && input.Text() == "yes"
}

func runClean(args []string, in io.Reader, terminal bool, out, errs io.Writer) int {
	f := flag.NewFlagSet("clean", flag.ContinueOnError)
	f.SetOutput(errs)
	yes := f.Bool("yes", false, "跳过交互确认")
	safe := f.Bool("safe", false, "只清默认项")
	dry := f.Bool("dry-run", false, "只显示计划")
	machine := f.Bool("json", false, "输出 JSON")
	noAgents := f.Bool("no-agent-roots", false, discoveryHelp("关闭会话发现"))
	var roots []string
	ids := map[string]bool{}
	f.Func("root", "扫描根目录，可重复", func(v string) error {
		if v == "" {
			return fmt.Errorf("empty root")
		}
		roots = append(roots, v)
		return nil
	})
	f.Func("id", "指定 ID，可重复", func(v string) error {
		if v == "" {
			return fmt.Errorf("empty id")
		}
		ids[v] = true
		return nil
	})
	if err := f.Parse(args); err == flag.ErrHelp {
		return 0
	} else if err != nil || f.NArg() != 0 || (*safe && len(ids) > 0) {
		f.Usage()
		return 2
	}
	if !*dry && !*yes && !terminal {
		fmt.Fprintln(errs, "非交互清理需要 --yes")
		return 2
	}
	p := plan{Schema: 1, DryRun: *dry, Items: []choice{}, Protected: []scan.Item{}}
	p.RunID = rand.Text()
	p.Time = time.Now()
	log := out
	interactive := !*dry && !*yes
	if *machine {
		log = io.Discard
		if interactive {
			log = errs
		}
	}
	finish := func(err error) int {
		if err != nil {
			p.Error = err.Error()
			fmt.Fprintln(errs, err)
		}
		if *machine {
			if e := json.NewEncoder(out).Encode(p); e != nil {
				fmt.Fprintln(errs, e)
				return 1
			}
		}
		if err != nil || p.Failed > 0 {
			return 1
		}
		return 0
	}
	paths, err := appdir.Resolve()
	if err != nil {
		return finish(err)
	}
	cfg, err := paths.ReadConfig()
	if err != nil {
		return finish(err)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return finish(err)
	}
	var result scan.Result
	if runtime.GOOS == "darwin" && (*safe || *yes) && len(roots) == 0 && !*noAgents {
		result = scan.RunBackground(context.Background(), home, cfg)
	} else {
		result = scan.RunWithDiscovery(home, cfg, roots, !*noAgents)
	}
	if *yes {
		for n := range result.Items {
			if result.Items[n].Temporary() || result.Items[n].Kind == scan.Worktree {
				result.Items[n].Unattended = true
			}
		}
	}
	scan.ExpandTemps(result.Items, ids)
	explicit := len(ids) > 0
	if interactive && !*safe && !explicit {
		result.InteractiveDefaults(cfg.Preferences.ManualTools)
	}
	ctx := context.Background()
	policy := safety.Policy{Home: home, Roots: result.Roots}
	p.PreviewBusy = interactive && !*safe && !explicit
	if err := p.Prepare(ctx, paths, home, result, ids, *safe); err != nil {
		return finish(err)
	}
	if *dry || interactive {
		for _, w := range p.Warnings {
			fmt.Fprintln(log, "警告", w)
		}
	}
	if slices.ContainsFunc(result.Items, func(i scan.Item) bool { return i.Kind == scan.Worktree }) {
		fmt.Fprintln(log, "工作树远端状态仅依据本地远端跟踪分支，未联网更新")
	}
	if !confirm(&p, in, log, interactive, func() {
		if runtime.GOOS != "darwin" || explicit || *safe {
			return
		}
		if slices.ContainsFunc(p.Items, func(c choice) bool { return c.Selected && c.Kind == scan.ToolCache }) {
			inspector := safety.NewInspector(ctx, policy)
			for j, c := range p.Items {
				if !c.Selected || c.Kind != scan.ToolCache {
					continue
				}
				why := inspector.Inspect(ctx, c.Item)
				if why == "" && c.Tool == "brew" {
					if _, err := c.RecheckBrew(ctx, home); err != nil {
						why = err.Error()
					}
				}
				if why == "" {
					if err := c.RecheckBun(ctx); err != nil {
						why = err.Error()
					}
				}
				if why != "" {
					p.Items[j].Selected = false
					loss := "少腾 " + formatSize(c.Size.Estimate())
					if c.Tool == "uv" || len(c.ExtraPaths) > 0 {
						loss = "释放量未知"
					}
					fmt.Fprintf(log, "%s：%s，这次跳过（%s）\n", c.Tool, why, loss)
				}
			}
		}
		needs := func(c choice) bool {
			return c.Selected && c.DefaultSelected && (c.Kind.BuildLike() || c.Kind == scan.Dependency)
		}
		if !slices.ContainsFunc(p.Items, needs) {
			return
		}
		since := time.Now()
		fresh := scan.RunWithDiscovery(home, cfg, roots, !*noAgents)
		fresh.InteractiveDefaults(cfg.Preferences.ManualTools)
		ins := safety.NewProjectInspector(ctx, safety.Policy{Home: home, Roots: fresh.Roots}, fresh.Items)
		active := map[string]bool{}
		for _, i := range fresh.Items {
			active[i.ID] = i.DefaultSelected && i.Protected == "" && !ins.ProjectBusy(i)
		}
		for j, c := range p.Items {
			if needs(c) && !active[c.ID] {
				p.Items[j].Selected = false
				fmt.Fprintf(log, "项目有新活动或已无法核实，跳过 %q\n", c.Path)
			}
		}
		p.GuardDefaults(since)
	}) {
		fmt.Fprintln(log, "已取消")
		return finish(nil)
	}
	if *dry {
		return finish(nil)
	}
	if p.Planned > 0 {
		if *yes {
			for n := range p.Items {
				p.Items[n].Unattended = true
			}
		}
		err = p.Execute(ctx, paths, policy, log, nil)
	}
	released := p.Bytes
	summary := "预计释放"
	if runtime.GOOS == "darwin" {
		summary = "清理后约释放"
		if p.TrashBytes != nil && *p.TrashBytes > 0 {
			released -= *p.TrashBytes
			fmt.Fprintf(log, "移入废纸篓 %s，清空后才释放空间\n", formatSize(*p.TrashBytes))
		}
	}
	fmt.Fprintf(log, "%s %s，成功 %d，失败 %d，跳过 %d\n", summary, formatSize(released), p.Success, p.Failed, p.Skipped)
	for _, w := range p.Warnings {
		fmt.Fprintln(log, "警告", w)
	}
	return finish(err)
}
