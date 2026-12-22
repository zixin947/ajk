# Agent 插件

遵循 [Claude Code 市场格式](https://code.claude.com/docs/en/plugin-marketplaces) 和 [Codex Skills](https://developers.openai.com/codex/skills/)。两者共用 integrations/ajk/skills/ajk，只有说明文件，不注入钩子。

先安装 ajk。Claude Code 中运行 /plugin marketplace add zixin947/ajk 和 /plugin install ajk@ajk-tools。Codex 可将上述 ajk 技能目录放入目标项目的 .agents/skills 下。先扫描、再预演、得到逐项授权后才按 ID 清理。验证用 claude plugin validate . 及 claude plugin validate ./integrations/ajk。
