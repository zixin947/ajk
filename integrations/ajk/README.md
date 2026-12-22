# AJK 本地清理助手

先安装 AJK 并确认 ajk version 可用。在 Claude Code 运行 /ajk:ajk，或在 Codex 使用 $ajk。仅分析时不会删除文件。清理前请核对每一个目录和处理方式。

This skill requires the ajk executable on your local PATH. It scans project directories, presents a preview, and waits for explicit confirmation before passing individual item identifiers to the cleanup command. It does not install software, start a background process, or upload scan results.
