package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"

	"github.com/zixin947/ajk/internal/dupes"
	"github.com/zixin947/ajk/internal/scan"
)

var signWords = map[string]string{
	"film": "成片已经做好，这是做它用过的录制片段或画面", "redo": "删了只能重新录制或重新生成",
	"download": "AI 下载的安装包或压缩包", "build": "编译时生成的", "tool": "AI 装来用的工具",
	"newer": "后来又做了新的一份", "trial": "试做或检查时留下的", "old": "放在旧版本里", "temp": "在临时文件夹里",
	"untold": "交付时没提到", "unneeded": "没有文件提到它", "unused": "后来没再用过",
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
	o, err := dupeOptions()
	if err != nil {
		return fail(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	result := scan.RunWithDiscovery(o.Home, o.Config, nil, true)
	places, items := roots, result.Items
	if len(places) == 0 {
		for _, r := range result.Found {
			places = append(places, r.Path)
		}
	} else {
		// Only a scan of all projects brings the sessions with it.
		items = append(items, scan.RunWithDiscovery(o.Home, o.Config, roots, false).Items...)
	}
	report, err := dupes.Behind(ctx, o, places, items)
	if err != nil {
		return fail(err)
	}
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
	fmt.Fprintf(out, "  %s%s 写着它的路径，清理后那里会找不到它\n", strings.Join(names, "、"), more)
}

func printLeftovers(r *dupes.Report, out io.Writer) {
	for _, w := range r.Warnings {
		fmt.Fprintln(out, "警告", w)
	}
	var sum int64
	for _, u := range r.Units {
		sum += u.Bytes
		fmt.Fprintf(out, "%s %s \"%s\"\n", u.ID, formatSize(u.Bytes), u.Path)
		printNamed(out, u.Mentioned, u.Mentions)
		if u.Why != dupes.Left {
			fmt.Fprintf(out, "  多出来的一份，%s\n  另一份留着 \"%s\"\n", whys[u.Why], u.Keep)
			continue
		}
		var why []string
		for _, s := range u.Signs {
			if w := signWords[s]; w != "" {
				why = append(why, w)
			}
		}
		fmt.Fprintf(out, "  %s\n", strings.Join(why, "，"))
		if u.Since != nil {
			after := "还没用过这个项目的对话"
			if u.Days > 0 {
				after = fmt.Sprintf("有 %d 天用过这个项目的对话，都没再用到它", u.Days)
			}
			fmt.Fprintf(out, "  最后用到或提到是 %s，之后%s\n", u.Since.Local().Format("2006-01-02"), after)
		}
	}
	if len(r.Units) == 0 {
		fmt.Fprintln(out, "没有发现 AI 干完活留下的东西")
		return
	}
	fmt.Fprintf(out, "\n共 %d 项，%s。这是对照文件和对话判断的，可能看错，请先看一眼再用 --id 移入回收站。\n", len(r.Units), formatSize(sum))
}
