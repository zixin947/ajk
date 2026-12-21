package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/scan"
)

func runScan(args []string, out, errs io.Writer) int {
	flags := flag.NewFlagSet("scan", flag.ContinueOnError)
	flags.SetOutput(errs)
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
	result := scan.Run(home, config, roots)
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
			fmt.Fprintf(out, "\n%s (%s)\n", item.Project.Name, last)
		}
		mark := " "
		if item.DefaultSelected {
			mark = "x"
		}
		owner := item.Agent
		if owner == "" {
			owner = "未知"
		}
		age := "未知"
		if !item.LastActivity.IsZero() {
			age = time.Since(item.LastActivity).Round(time.Minute).String()
		}
		fmt.Fprintf(out, "[%s] %s %s %d B (%s) 最近活动 %s 前 %s\n", mark, item.Kind, owner, item.Size.Bytes, item.Size.Status, age, item.Path)
	}
	fmt.Fprintf(out, "%d 项，已统计 %d B，默认选择预计可回收 %d B\n", len(result.Items), result.TotalBytes, result.ReclaimableBytes)
	return 0
}
