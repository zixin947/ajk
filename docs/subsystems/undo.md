# 撤销

ajk undo 默认选择最近一次运行，--run ID 指定历史。网页用 POST /api/undo 指定 runId。读取逐项历史和回收站实际位置，复核原目录、来源及新记录的指纹。macOS 和 Linux 使用系统排他重命名，原位置存在时拒绝覆盖。Linux 清除对应 trashinfo。Windows 需在回收站手动恢复。

永久删除不可撤销。工作树输出按原提交重建的命令，不自动执行。历史不是备份，回收站已清空或父目录已变更时可能无法恢复。验证用 go test ./internal/trash ./internal/history ./internal/gui。

支持从回收站无覆盖还原 Agent 临时目录。删除本地分支后，按历史中记录的仓库和提交号重建引用，同名引用存在时拒绝。提交对象已被 Git 回收时无法还原。还原分支不自动检出工作区。
