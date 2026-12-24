package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/history"
)

func runHistory(args []string, out, errs io.Writer) int {
	f := flag.NewFlagSet("history", flag.ContinueOnError)
	f.SetOutput(errs)
	machine := f.Bool("json", false, "输出 JSON")
	limit := f.Int("limit", 0, "最近 N 次，0 表示全部")
	if err := f.Parse(args); err == flag.ErrHelp {
		return 0
	} else if err != nil || f.NArg() != 0 || *limit < 0 {
		return 2
	}
	paths, err := appdir.Resolve()
	if err != nil {
		fmt.Fprintln(errs, err)
		return 1
	}
	runs, err := history.Read(paths.HistoryFile())
	if err != nil {
		fmt.Fprintln(errs, err)
		return 1
	}
	if *limit > 0 && len(runs) > *limit {
		runs = runs[:*limit]
	}
	if *machine {
		if err := json.NewEncoder(out).Encode(map[string]any{"schema": 1, "runs": runs}); err != nil {
			fmt.Fprintln(errs, err)
			return 1
		}
	} else {
		for _, r := range runs {
			status := "已完成"
			if !r.Complete {
				status = "未完成"
			}
			if r.Pending > 0 {
				status += fmt.Sprintf("（%d 项待核对）", r.Pending)
			}
			fmt.Fprintf(out, "%s %s %s 预计释放 %s 成功 %d 失败 %d\n", r.Time.Format(time.RFC3339), r.RunID, status, formatSize(r.Bytes), r.Success, r.Failed)
		}
	}
	return 0
}

func runUndo(args []string, out, errs io.Writer) int {
	f := flag.NewFlagSet("undo", flag.ContinueOnError)
	f.SetOutput(errs)
	id := f.String("run", "", "运行 ID，默认最近一次")
	if e := f.Parse(args); e == flag.ErrHelp {
		return 0
	} else if e != nil || f.NArg() != 0 {
		return 2
	}
	paths, e := appdir.Resolve()
	if e != nil {
		fmt.Fprintln(errs, e)
		return 1
	}
	lines, e := history.Undo(paths.HistoryFile(), *id)
	for _, line := range lines {
		fmt.Fprintln(out, line)
	}
	if e != nil {
		fmt.Fprintln(errs, e)
		return 1
	}
	return 0
}
