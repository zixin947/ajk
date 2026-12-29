package cli

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/safety"
	"github.com/zixin947/ajk/internal/scan"
	"github.com/zixin947/ajk/internal/usage"
)

func init() {
	platformHelp = " | usage [--agent ID] [--offset N] [--limit N] [--json] | sessions [--window all|7d|30d] [--search NAME_OR_PATH | --project ABS_PATH | --unassigned | --shared] [--offset N] [--limit N] [--json]"
	platformCommand = func(name string, args []string, out, errs io.Writer) (int, bool) {
		if name != "usage" && name != "sessions" {
			return 0, false
		}
		return runUsage(name, args, out, errs), true
	}
}

func runUsage(name string, args []string, out, errs io.Writer) int {
	var q usage.Query
	var project string
	var shared, unknown, machine bool
	q.Window = "all"
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.BoolVar(&machine, "json", false, "")
	flags.IntVar(&q.Offset, "offset", 0, "")
	flags.IntVar(&q.Limit, "limit", 25, "")
	if name == "usage" {
		flags.StringVar(&q.Agent, "agent", "", "")
	} else {
		flags.StringVar(&q.Search, "search", "", "")
		flags.StringVar(&project, "project", "", "")
		flags.StringVar(&q.Window, "window", "all", "")
		flags.BoolVar(&unknown, "unassigned", false, "")
		flags.BoolVar(&shared, "shared", false, "")
	}
	fail := func(code, msg string) int {
		if machine || slices.Contains(args, "--json") {
			json.NewEncoder(errs).Encode(map[string]string{"code": code, "error": msg})
		} else {
			fmt.Fprintln(errs, msg)
		}
		if code == usage.Args {
			return 2
		}
		return 1
	}
	err := flags.Parse(args)
	if err == flag.ErrHelp {
		fmt.Fprintln(out, strings.TrimPrefix(platformHelp, " | "))
		return 0
	}
	seen := map[string]bool{}
	flags.Visit(func(f *flag.Flag) { seen[f.Name] = true })
	if shared {
		q.Group = "shared"
	} else if unknown {
		q.Group = "unassigned"
	} else if project != "" {
		q.Group = "project"
	}
	if seen["search"] && (q.Group != "" || strings.TrimSpace(q.Search) == "") || err != nil || flags.NArg() != 0 || !q.Valid() || shared && unknown || seen["project"] && (!filepath.IsAbs(project) || unknown || shared) ||
		name == "usage" && q.Agent == "" && (seen["offset"] || seen["limit"] || seen["agent"]) {
		return fail(usage.Args, "查询选项无效。")
	}
	p, e := appdir.Resolve()
	home, he := os.UserHomeDir()
	if e != nil || he != nil {
		return fail("paths", "目录不可用。")
	}
	c, e := p.ReadConfig()
	if e != nil {
		return fail("config", "配置不可读。")
	}
	// Use the identical bounded scan. In particular do not Remember or
	// record a growth sample, even when navigating successive pages.
	r := scan.RunUsage(home, c)
	if name == "usage" && q.Agent == "cursor" {
		safety.InspectBlobs(context.Background(), home, &r)
	}
	x := usage.New(&r, rand.Text(), time.Now(), false)
	var v any = x.Summary
	if name == "sessions" || q.Agent != "" {
		var code string
		v, code = x.Local(q, project)
		if code != "" {
			return fail(code, "没有找到该项目或 Agent。")
		}
	}
	if machine {
		if json.NewEncoder(out).Encode(v) != nil {
			return 1
		}
	} else {
		printUsage(out, v, q.Search != "")
	}
	return 0
}

func displayPath(s string) string {
	quoted := strconv.Quote(s)
	return quoted[1 : len(quoted)-1]
}

func usageSize(s usage.Size) string {
	if s.Status == "unknown" {
		return "未知"
	}
	if s.Status == "partial" {
		return "至少 " + formatSize(s.Bytes)
	}
	return formatSize(s.Bytes)
}

func printUsage(w io.Writer, v any, filtered bool) {
	var more *int
	switch p := v.(type) {
	case usage.Summary:
		label := "Agent 占用"
		if slices.ContainsFunc(p.Agents, func(a usage.Agent) bool { return a.Agent == "ollama" || a.Agent == "lmstudio" }) {
			label = "Agent 和本地模型占用"
		}
		fmt.Fprintln(w, label, usageSize(p.Size))
		for _, a := range p.Agents {
			fmt.Fprint(w, a.Agent, "  ", usageSize(a.Size))
			for _, k := range a.Kinds {
				fmt.Fprint(w, "  ", k.Kind, " ", usageSize(k.Size))
			}
			fmt.Fprintln(w)
		}
	case usage.Locations:
		more = p.NextOffset
		for _, l := range p.Rows {
			fmt.Fprintln(w, l.Kind, displayPath(l.Path), l.Files, "个文件", usageSize(l.Size), l.Notice)
		}
	case usage.Projects:
		more = p.NextOffset
		title := map[string]string{"all": "全部会话现在占", "7d": "最近 7 天动过的会话，现在占", "30d": "最近 30 天动过的会话，现在占"}
		if filtered {
			fmt.Fprint(w, "匹配的项目 · ")
		}
		fmt.Fprintf(w, "%s %s（%d 个文件）\n", title[p.Window], usageSize(p.Summary.Size), p.Summary.Files)
		if n := p.Summary.UndatedFiles; n > 0 {
			fmt.Fprintln(w, n, "个文件时间不明或晚于扫描时间，仅列在全部会话中")
		}
		for _, r := range p.Rows {
			fmt.Fprintln(w, displayPath(r.Name), displayPath(r.Root), r.Files, "个文件", usageSize(r.Size))
		}
		if p.Unassigned.Files > 0 || p.Unassigned.Status != "complete" {
			fmt.Fprint(w, "对不上项目  ", p.Unassigned.Files, " 个文件  ", usageSize(p.Unassigned.Size))
			for _, r := range p.Unassigned.Reasons {
				fmt.Fprint(w, "  ", reasonName(r.Code), " ", r.Files)
			}
			fmt.Fprintln(w)
		}
		if !filtered {
			fmt.Fprintln(w, "数据库（单列，不受时间筛选影响）", p.Shared.Files, "个文件", usageSize(p.Shared.Size))
		}
	case usage.Files:
		more = p.NextOffset
		fmt.Fprintln(w, "共", p.Total, "个文件")
		for _, f := range p.Rows {
			date, why := "时间未知", ""
			if f.InvalidTime {
				date = "时间异常"
			} else if f.ModifiedAt != nil {
				date = f.ModifiedAt.Format(time.RFC3339)
			}
			if f.Reason != nil {
				why = reasonName(*f.Reason)
			}
			fmt.Fprintln(w, date, f.Agent, displayPath(f.Path), usageSize(f.Size), why)
		}
	}
	if more != nil {
		fmt.Fprintln(w, "下一页请加 --offset", *more)
	}
}
func reasonName(code string) string {
	return map[string]string{"ambiguous": "项目线索冲突", "unreadable": "元数据不可读", "header_limit": "已到读取上限", "unsupported": "格式不支持项目归属", "no_project": "没有有效项目路径"}[code]
}
