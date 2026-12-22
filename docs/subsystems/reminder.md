# 桌面提醒逻辑

桌面宿主在独立 goroutine 调用 reminder.Run(ctx, callback)，取消上下文停止。命令行和网页不启动调度器。每分钟读取 preferences.reminder，达到间隔后串行执行只读扫描和默认计划。回调含 Bytes、Notify、Warnings 和 Err，仅在严格超过阈值时建议通知。宿主负责系统通知、托盘和避免重复启动。默认间隔 24 小时、阈值 10 GB，支持 reminder.Save 或网页设置。重启重新计时。验证用 go test ./internal/reminder。
