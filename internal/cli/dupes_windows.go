package cli

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"strings"

	"github.com/zixin947/ajk/internal/clean"
	"github.com/zixin947/ajk/internal/dupes"
	"github.com/zixin947/ajk/internal/history"
	"github.com/zixin947/ajk/internal/safety"
)

func init() {
	platformHelp = " | dupes --root PATH [--json] [--id ID[:keep]]... [--yes] | leftovers [--root PATH]... [--json] [--id ID]... [--yes] | mcp --root PATH"
	platformCommand = func(name string, args []string, out, errs io.Writer) (int, bool) {
		switch name {
		case "dupes":
			return runDupes(args, os.Stdin, isTerminal(os.Stdin), out, errs), true
		case "leftovers":
			return runLeftovers(args, os.Stdin, isTerminal(os.Stdin), out, errs), true
		case "mcp":
			return runMCP(args, errs), true
		}
		return 0, false
	}
}

var whys = map[string]string{
	dupes.Earlier:  "另一份更早就在这里",
	dupes.Unclear:  "分不清哪份在先",
	dupes.Renamed:  "内容一样，名字不同",
	dupes.Unpacked: "压缩包里的文件都已经解压在外面",
	dupes.Packed:   "压缩包里的文件外面都有，但压缩包更新，可能是特意打包的",
	dupes.Equal:    "压缩包和文件夹内容完全一样",
	dupes.Inside:   "文件夹里的文件压缩包里都有",
	dupes.Aside:    "另一份在临时文件夹里",
}

// runDupes lists what a folder holds twice. Only what is named by its ID goes,
// and nothing is ever chosen for the user.
func runDupes(args []string, in io.Reader, terminal bool, out, errs io.Writer) int {
	f := flag.NewFlagSet("dupes", flag.ContinueOnError)
	f.SetOutput(errs)
	root := f.String("root", "", "要检查的文件夹")
	machine := f.Bool("json", false, "输出 JSON")
	yes := f.Bool("yes", false, "跳过交互确认")
	var picks []dupes.Pick
	f.Func("id", "移入回收站的 ID，可重复；加 :keep 表示改删另一份", func(v string) error {
		id, side, other := strings.Cut(v, ":")
		if id == "" || other && side != "keep" {
			return errors.New("应为 ID 或 ID:keep")
		}
		if !other {
			side = "path"
		}
		picks = append(picks, dupes.Pick{ID: id, Side: side})
		return nil
	})
	if err := f.Parse(args); err == flag.ErrHelp {
		return 0
	} else if err != nil || f.NArg() != 0 || *root == "" || *yes && len(picks) == 0 {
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
	o.Others = o.Config.Roots
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	report, err := dupes.Find(ctx, *root, o)
	if err != nil {
		return fail(err)
	}
	if len(picks) == 0 {
		return showReport(report, *machine, printDupes, out, errs)
	}
	return binPicks(ctx, report, picks, o, *yes, *machine, in, out, errs)
}

func showReport(report *dupes.Report, machine bool, print func(*dupes.Report, io.Writer), out, errs io.Writer) int {
	if !machine {
		print(report, out)
		return 0
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	if err := enc.Encode(struct {
		Schema int `json:"schema"`
		*dupes.Report
	}{1, report}); err != nil {
		fmt.Fprintln(errs, err)
		return 1
	}
	return 0
}

// binPicks moves what was named by its ID to the recycle bin, after a clear yes.
func binPicks(ctx context.Context, report *dupes.Report, picks []dupes.Pick, o dupes.Options, yes, machine bool, in io.Reader, out, errs io.Writer) int {
	fail := func(err error) int { fmt.Fprintln(errs, err); return 1 }
	log := out
	if machine {
		log = errs
	}
	if err := report.Check(picks); err != nil {
		return fail(err)
	}
	for _, p := range picks {
		for _, u := range report.Units {
			if u.ID != p.ID {
				continue
			}
			goes, stays, bytes, named, names := u.Path, u.Keep, u.Bytes, u.Mentioned, u.Mentions
			if p.Side == "keep" {
				goes, stays, bytes, named, names = stays, goes, u.AltBytes, u.AltMentioned, u.AltMentions
			}
			fmt.Fprintf(log, "移入回收站 %s \"%s\"\n", formatSize(bytes), goes)
			if u.Why == dupes.Left {
				fmt.Fprintln(log, "  没有另一份留下，AJK 判断没人再用")
				if slices.Contains(u.Signs, "redo") {
					fmt.Fprintln(log, "  "+signWords["redo"])
				}
			} else {
				fmt.Fprintf(log, "  另一份留着 \"%s\"\n", stays)
			}
			printNamed(log, named, names)
		}
	}
	if !yes {
		fmt.Fprintln(log, "删除前会重新核对一遍，有变化的不动。清空回收站后才会腾出空间。输入 yes 确认")
		if input := bufio.NewScanner(in); !input.Scan() || input.Text() != "yes" {
			fmt.Fprintln(log, "已取消")
			return 0
		}
	}
	unlock, err := clean.Lock(o.Paths)
	if err != nil {
		return fail(err)
	}
	defer unlock()
	type outcome struct {
		ID     string        `json:"id"`
		Path   string        `json:"path"`
		Result safety.Result `json:"result"`
	}
	done := []outcome{}
	var destroyed, unsure int64
	sum, err := report.Clean(ctx, rand.Text(), o, picks, func(u *dupes.Unit, side string, res *safety.Result) {
		if res == nil {
			return
		}
		path := u.Path
		if side == "keep" {
			path = u.Keep
		}
		done = append(done, outcome{u.ID, path, *res})
		if dupes.Unsure(*res) {
			unsure += res.Bytes
		} else if dupes.Destroyed(*res) {
			destroyed += res.Bytes
		}
		fmt.Fprintf(log, "(%d/%d) \"%s\" %s\n", len(done), len(picks), path, became(*res))
	})
	if machine {
		if e := json.NewEncoder(out).Encode(map[string]any{"schema": 1, "items": done, "bytes": sum.Bytes, "success": sum.Success, "failed": sum.Failed}); e != nil {
			return fail(e)
		}
	}
	if err != nil {
		return fail(err)
	}
	summed(log, sum, destroyed, unsure)
	if sum.Failed > 0 {
		return 1
	}
	return 0
}

// summed says how it went with all of them. What failed may be gone nevertheless.
func summed(out io.Writer, sum history.Summary, destroyed, unsure int64) {
	fmt.Fprintf(out, "已移入回收站 %s，成功 %d，失败 %d\n", formatSize(sum.Bytes), sum.Success, sum.Failed)
	if destroyed > 0 {
		fmt.Fprintf(out, "失败的里面有 %s 被系统直接删除，没有进回收站\n", formatSize(destroyed))
	}
	if unsure > 0 {
		fmt.Fprintf(out, "失败的项目有 %s 无法确认去向，请检查原路径和回收站\n", formatSize(unsure))
	}
}

// became says how it went with one.
func became(r safety.Result) string {
	switch {
	case r.Error == "":
		return "成功 " + formatSize(r.Bytes)
	case dupes.Destroyed(r):
		return r.Error
	}
	return "没有清理 " + r.Error
}

func printDupes(r *dupes.Report, out io.Writer) {
	for _, w := range r.Warnings {
		fmt.Fprintln(out, "警告", w)
	}
	if len(r.Units) == 0 {
		fmt.Fprintln(out, "没有找到可以建议删除的重复内容")
	}
	for _, choice := range []bool{false, true} {
		title := "多出来的一份，另一份会留下"
		if choice {
			title = "两份一样，由你决定删哪份"
		}
		for _, u := range r.Units {
			if u.Choice != choice {
				continue
			}
			if title != "" {
				fmt.Fprintf(out, "\n%s\n", title)
				title = ""
			}
			fmt.Fprintf(out, "%s %s \"%s\"\n  留下 \"%s\"\n  %s\n", u.ID, formatSize(u.Bytes), u.Path, u.Keep, whys[u.Why])
			if u.Alt {
				fmt.Fprintf(out, "  也可以改删另一份 %s:keep，%s\n", u.ID, formatSize(u.AltBytes))
			}
			if u.Mentioned > 0 {
				fmt.Fprintf(out, "  有 %d 处提到要删的这份，如 %s\n", u.Mentioned, u.Mentions[0])
			}
			if u.AltMentioned > 0 {
				fmt.Fprintf(out, "  有 %d 处提到另一份，如 %s\n", u.AltMentioned, u.AltMentions[0])
			}
		}
	}
	if len(r.Places) > 0 {
		fmt.Fprintln(out, "\n其余的大头，只说明空间在哪，AJK 不判断能不能删")
	}
	for _, p := range r.Places {
		fmt.Fprintf(out, "%s \"%s\"\n", formatSize(p.Bytes), p.Path)
	}
	var sure int64
	n := 0
	for _, u := range r.Units {
		if !u.Choice {
			sure += u.Bytes
			n++
		}
	}
	fmt.Fprintf(out, "\n共 %s，%d 项多出来 %s，另有 %d 项由你决定。没搜到引用不代表没有程序在用。\n", formatSize(r.Bytes), n, formatSize(sure), len(r.Units)-n)
}
