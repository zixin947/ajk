package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"strings"

	"github.com/zixin947/ajk/internal/dupes"
	"github.com/zixin947/ajk/internal/scan"
)

var signWords = map[string]string{
	"film": "成片已做好", "undone": "录了没剪完", "redo": "删了要重录", "untouched": "7 天以上没碰",
	"asked": "可能还要改，先放 7 天", "spoken": "你提过这些录屏", "offered": "问过要不要删，还没定", "unclear": "有句话没听懂，先看一眼", "long": "录得很久，先看一眼",
	"download": "下载的安装包", "build": "编译产物", "tool": "装来用的工具",
	"newer": "有更新的一份", "trial": "试做的", "old": "旧版本", "temp": "临时文件",
	"untold": "交付时没提到", "unneeded": "没有文件用到", "unused": "没再用过",
}

var reviewWords = map[string]string{
	"sameFiles":      "两份文件的 SHA-256 相同，路径可能各有用途",
	"sameTree":       "本目录每个文件均在另一目录找到独立的同内容副本",
	"archiveMembers": "压缩包内每个文件均与目录中的对应内容一致，目录可能有新增文件",
	"telemetry":      "视频帧数和采集记录吻合，无法确认创建者",
	"retry":          "同一任务的输出失败，之后成功写出另一版本",
	"superseded":     "同一任务后来交付或提及了另一版本，旧版仍需核对",
	"profileCache":   "临时浏览器工作区中，与启动时间吻合的缓存条目",
	"trace":          "日志样本与任务操作吻合，来源未确认",
	"capture":        "截图命令提到该路径，写入时间吻合",
	"imageCopy":      "临时目录外有内容相同的图片，可能仍按路径使用",
	"singleTask":     "同一任务写入并运行，至少一周未见复用",
	"authored":       "同一次工具调用有补丁和命令记录，未确认执行脚本",
	"history":        "帧数吻合，关联到同一脚本的历史运行",
	"activity":       "帧数吻合，录制脚本与任务相关，来源未确认",
	"check":          "帧数和校验记录吻合，来源未确认",
	"concat":         "与合成脚本和拼接清单吻合",
	"inputs":         "拼接清单列作输入，帧数与日志吻合，来源未确认",
}

var protectionWords = map[string]string{
	"ancestor":  "受上级目录保护，保留",
	"source":    "可能是原始素材，保留",
	"reproduce": "脚本关联项目输出，保留以便复现",
	"retained":  "存在保留、交付或依赖线索，保留",
}

// runLeftovers scans as ajk scan does, and lists what agents left behind in the
// projects it finds. Only what is named by its ID goes.
func runLeftovers(args []string, in io.Reader, terminal bool, out, errs io.Writer) int {
	f := flag.NewFlagSet("leftovers", flag.ContinueOnError)
	f.SetOutput(errs)
	var roots []string
	f.Func("root", "要看的文件夹，可重复；不写就看 AI 工作过的所有项目", func(v string) error { roots = append(roots, v); return nil })
	machine := f.Bool("json", false, "输出 JSON")
	yes := f.Bool("yes", false, "跳过交互确认")
	var picks []dupes.Pick
	f.Func("id", "移入回收站的 ID，可重复", func(v string) error {
		if v == "" || strings.Contains(v, ":") {
			return errors.New("应为 ID")
		}
		picks = append(picks, dupes.Pick{ID: v, Side: "path"})
		return nil
	})
	if err := f.Parse(args); err == flag.ErrHelp {
		return 0
	} else if err != nil || f.NArg() != 0 || *yes && len(picks) == 0 {
		f.Usage()
		return 2
	}
	if len(picks) > 0 && !*yes && !terminal {
		fmt.Fprintln(errs, "非交互清理需要 --yes")
		return 2
	}
	fail := func(err error) int { fmt.Fprintln(errs, err); return 1 }
	o, err := dupes.Settings()
	if err != nil {
		return fail(err)
	}
	for _, r := range roots {
		if _, err := dupes.Whereabouts(o.Home, r); err != nil {
			return fail(fmt.Errorf("%w: %s", err, r))
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	result := scan.RunWithDiscovery(o.Home, o.Config, nil, true)
	places, items, warnings := roots, result.Items, result.Warnings
	if len(places) == 0 {
		for _, r := range result.Found {
			places = append(places, r.Path)
		}
	} else {
		// Only a scan of all projects brings the sessions with it.
		of := scan.RunWithDiscovery(o.Home, o.Config, roots, false)
		items, warnings = append(items, of.Items...), append(warnings, of.Warnings...)
	}
	o.Worked = dupes.Worked(result.Found)
	report, err := dupes.Behind(ctx, o, places, items)
	if err != nil {
		return fail(err)
	}
	report.Warnings = append(report.Warnings, warnings...)
	if len(picks) == 0 {
		return showReport(report, *machine, printLeftovers, out, errs)
	}
	return binPicks(ctx, report, picks, o, *yes, *machine, in, out, errs)
}

// printNamed says where something that goes is still named.
func printNamed(out io.Writer, n int, names []string) {
	if n == 0 || len(names) == 0 {
		return
	}
	more := ""
	if n > len(names) {
		more = fmt.Sprintf(" 等 %d 处", n)
	}
	fmt.Fprintf(out, "  %s%s 提到它\n", strings.Join(names, "、"), more)
}

func printLeftovers(r *dupes.Report, out io.Writer) {
	for _, w := range r.Warnings {
		fmt.Fprintln(out, "警告", w)
	}
	if len(r.Review) > 0 {
		fmt.Fprintln(out, "AI 过程文件线索（仅供核对，不计入清理）")
		for _, v := range r.Review {
			fmt.Fprintf(out, "  %s %s %q · %s %s", v.Agent, v.At.Local().Format("2006-01-02 15:04"), v.Path, formatSize(v.Bytes), map[string]string{
				"script": "任务脚本，未发现静态引用", "frames": "编号图片", "recordings": "视频",
				"versions": "早期输出", "workspace": "临时工作区缓存", "content": "内容一致",
				"screens": "步骤截图", "images": "临时图片副本", "logs": "过程日志",
			}[v.Kind])
			if len(v.Names) > 0 {
				by := v.Script
				if by == "" && v.Evidence == "" && (v.Kind == "recordings" || v.Kind == "frames") {
					by = "FFmpeg"
				}
				if v.Launcher != "" {
					by = v.Launcher + " → " + by
				}
				fmt.Fprintf(out, " %d 个", len(v.Names))
				if by != "" {
					fmt.Fprintf(out, "，关联 %q", by)
				}
				fmt.Fprintf(out, "，文件 %q", v.Names[:min(3, len(v.Names))])
				if len(v.Names) > 3 {
					fmt.Fprint(out, " 等（--json 查看完整清单）")
				}
				if v.Index != "" {
					fmt.Fprintf(out, "，同一任务的清单 %q", v.Index)
				}
				if v.Sidecars > 0 {
					fmt.Fprintf(out, "，其中 %d 个有同名 JSON", v.Sidecars)
				}
			}
			if why := reviewWords[v.Evidence]; why != "" {
				fmt.Fprint(out, "，", why)
			}
			if v.Matched > 0 {
				fmt.Fprintf(out, "，核对 %d 个文件", v.Matched)
			}
			if v.Peer != "" {
				fmt.Fprintf(out, "，关联 %q", v.Peer)
			}
			if v.Referenced {
				fmt.Fprint(out, "，文件或目录曾被提及或引用")
			}
			if reason := protectionWords[v.Protection]; reason != "" {
				fmt.Fprint(out, "，", reason)
			}
			fmt.Fprintln(out)
			printNamed(out, v.Mentioned, v.Mentions)
		}
		if len(r.Units) == 0 {
			fmt.Fprintln(out, "没有可清理项")
			return
		}
		fmt.Fprintln(out, "可手动选择的清理项")
	}
	var sum int64
	for _, u := range r.Units {
		sum += u.Bytes
		fmt.Fprintf(out, "%s %s \"%s\"\n", u.ID, formatSize(u.Bytes), u.Path)
		printNamed(out, u.Mentioned, u.Mentions)
		if u.Why != dupes.Left {
			fmt.Fprintf(out, "  重复，另一份留着 \"%s\"\n", u.Keep)
			continue
		}
		var why []string
		for _, s := range u.Signs {
			if w := signWords[s]; w != "" {
				why = append(why, w)
			}
		}
		if u.Since != nil {
			if !slices.Contains(u.Signs, "undone") && !slices.Contains(u.Signs, "untouched") {
				why = append(why, fmt.Sprintf("%d 天没用", u.Days))
			}
			why = append(why, "最后用到 "+u.Since.Local().Format("2006-01-02"))
		}
		fmt.Fprintf(out, "  %s\n", strings.Join(why, "，"))
	}
	if len(r.Units) == 0 {
		fmt.Fprintln(out, "没有发现 AI 干完活留下的东西")
		return
	}
	fmt.Fprintf(out, "\n共 %d 项，%s。AJK 可能看错，先看一眼，再用 --id 移入回收站。\n", len(r.Units), formatSize(sum))
}
