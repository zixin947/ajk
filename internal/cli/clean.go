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
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/history"
	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/scan"
)

type choice struct {
	scan.Item
	Included string         `json:"included,omitempty"`
	Selected bool           `json:"selected"`
	Result   *safety.Result `json:"result,omitempty"`
}

type plan struct {
	history.Summary
	Schema       int         `json:"schema"`
	DryRun       bool        `json:"dryRun"`
	Items        []choice    `json:"items"`
	Protected    []scan.Item `json:"protected"`
	Skipped      int         `json:"skipped"`
	PlannedBytes int64       `json:"plannedBytes"`
	Planned      int         `json:"planned"`
	Warnings     []string    `json:"warnings"`
	Error        string      `json:"error,omitempty"`
}

func (p *plan) warn(w string) {
	if w != "" && !slices.Contains(p.Warnings, w) {
		p.Warnings = append(p.Warnings, w)
	}
}

func (p *plan) total() {
	p.Planned = 0
	p.PlannedBytes = 0
	for i := range p.Items {
		c := &p.Items[i]
		c.Included = ""
		if !c.Selected {
			continue
		}
		for _, w := range p.Items {
			if w.Selected && w.Kind == scan.Worktree && w.Path != c.Path {
				if rel, err := filepath.Rel(w.Path, c.Path); err == nil && filepath.IsLocal(rel) {
					c.Included = "随 worktree 一起删除"
					break
				}
			}
		}
		if c.Included == "" {
			p.Planned++
			p.PlannedBytes += c.Size.Bytes
		}
	}
	p.Skipped = len(p.Protected) + len(p.Items) - p.Planned
}

func cleanDetails(item scan.Item) string {
	agent := item.Agent
	if agent == "" {
		agent = "未知"
	}
	age := "未知"
	if !item.LastActivity.IsZero() {
		age = formatAge(time.Since(item.LastActivity))
	}
	return fmt.Sprintf("%s %s %s 最近活动 %s %q", item.Kind, agent, formatSize(item.Size.Bytes), age, item.Path)
}

func (p *plan) confirm(in io.Reader, out io.Writer, interactive bool) bool {
	for _, item := range p.Protected {
		fmt.Fprintf(out, "保护 [%s] %s\n", item.Protected, cleanDetails(item))
	}
	input := bufio.NewScanner(in)
	for {
		for i, c := range p.Items {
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
		} else if n, err := strconv.Atoi(cmd); err == nil && n > 0 && n <= len(p.Items) {
			p.Items[n-1].Selected = !p.Items[n-1].Selected
		}
	}
	p.total()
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
	fmt.Fprintln(out, "将清理所选项（产物永久删除，日志和会话进回收站），输入 yes 确认")
	return input.Scan() && input.Text() == "yes"
}

func runClean(args []string, in io.Reader, terminal bool, out, errs io.Writer) int {
	f := flag.NewFlagSet("clean", flag.ContinueOnError)
	f.SetOutput(errs)
	yes := f.Bool("yes", false, "跳过交互确认")
	safe := f.Bool("safe", false, "只清默认项")
	dry := f.Bool("dry-run", false, "只显示计划")
	machine := f.Bool("json", false, "输出 JSON")
	noAgents := f.Bool("no-agent-roots", false, "关闭会话发现")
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
	result := scan.RunWithDiscovery(home, cfg, roots, !*noAgents)
	p.Warnings = result.Warnings
	policy := safety.Policy{Home: home, Roots: result.Roots}
	ctx := context.Background()
	inspector := safety.NewInspector(ctx, policy)
	inspector.Items = result.Items
	p.warn(inspector.Warning)
	if runtime.GOOS == "windows" && slices.ContainsFunc(result.Items, func(i scan.Item) bool { return i.Kind == scan.Worktree }) {
		p.warn("工作树删除时再检测占用")
	}
	explicit := len(ids) > 0
	for _, item := range result.Items {
		if explicit && !ids[item.ID] {
			continue
		}
		delete(ids, item.ID)
		item.Protected = inspector.Inspect(ctx, item)
		if scan.Protected(appdir.Protection{Paths: []string{paths.Config, paths.State}}, item) {
			item.Protected = "AJK 配置或历史"
		}
		if item.Protected != "" {
			item.DefaultSelected = false
			p.Protected = append(p.Protected, item)
			continue
		}
		if *safe && (item.Kind == scan.Worktree || !item.DefaultSelected) {
			continue
		}
		p.Items = append(p.Items, choice{Item: item, Selected: explicit || (item.Kind != scan.Worktree && item.DefaultSelected)})
	}
	if len(ids) > 0 {
		return finish(fmt.Errorf("指定 ID 不在本次扫描结果中"))
	}
	if *dry || interactive {
		for _, w := range p.Warnings {
			fmt.Fprintln(log, "警告", w)
		}
	}
	if slices.ContainsFunc(result.Items, func(i scan.Item) bool { return i.Kind == scan.Worktree }) {
		fmt.Fprintln(log, "工作树远端状态仅依据本地远端跟踪分支，未联网更新")
	}
	if !p.confirm(in, log, interactive) {
		fmt.Fprintln(log, "已取消")
		return finish(nil)
	}
	if *dry {
		return finish(nil)
	}
	if p.Planned > 0 {
		err = p.execute(ctx, paths, policy, log)
	}
	fmt.Fprintf(log, "释放 %s，成功 %d，失败 %d，跳过 %d\n", formatSize(p.Bytes), p.Success, p.Failed, p.Skipped)
	for _, w := range p.Warnings {
		fmt.Fprintln(log, "警告", w)
	}
	return finish(err)
}

func (p *plan) execute(ctx context.Context, paths appdir.Paths, policy safety.Policy, out io.Writer) error {
	j, err := history.Start(paths.HistoryFile(), p.RunID)
	if err != nil {
		return err
	}
	defer j.Close()
	for i := range p.Items {
		c := &p.Items[i]
		if !c.Selected || c.Included != "" {
			continue
		}
		cfg, err := paths.ReadConfig()
		if err != nil {
			return err
		}
		r := safety.Result{Mode: c.DeleteMode, Error: "白名单已更新"}
		if !scan.Protected(cfg.Protect, c.Item) {
			r = policy.Delete(ctx, c.Item)
		}
		c.Result = &r
		p.Count(r)
		p.warn(r.Warning)
		status := "成功 " + formatSize(r.Bytes)
		if r.Error != "" {
			status = "失败 " + r.Error
		}
		fmt.Fprintf(out, "(%d/%d) %q %s\n", p.Success+p.Failed, p.Planned, c.Path, status)
		event := history.Event{Type: "item", ID: c.ID, Path: c.Path, Result: &r}
		if c.Kind == scan.Worktree {
			event.Main = c.Project.Root
			event.Head = c.Head
			event.Branch = c.Branch
		}
		if err := j.Write(event); err != nil {
			return err
		}
	}
	if err := j.Write(history.Event{Type: "run-end"}); err != nil {
		return err
	}
	p.Complete = true
	return nil
}
