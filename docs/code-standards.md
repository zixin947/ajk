# 代码规范

- 每个修复都要附回归测试，记录修复前的失败输出和修复后的结果。main 上已有的失败也算缺陷。
- 读取或解析失败时，状态为未知。向调用者返回错误，禁止用空值覆盖原数据。权限判断失败时拒绝访问。
- 数据路径统一从 internal/appdir.Resolve 获取。写盘先在目标目录写临时文件，确认写入和关闭成功后再原子重命名，失败时保留原文件。
- 每个测试先调用 testenv.Home(t) 隔离用户目录，避免并行修改环境变量。

## 署名

- 提交作者和提交者必须是真人。GitHub 按提交作者统计贡献者，AI 身份也会计入。禁止 AI 工具以作者、提交者、`Co-authored-by` 或 `Generated with` 等形式署名。
- 创建或更新 PR、推送到 main 时，工作流会自动运行 `scripts/check-attribution.sh`。本地可运行 `scripts/check-attribution.sh origin/main..HEAD` 自查。
- 在 GitHub 上只用 CodeRabbit 做 AI 审查，配置见 `.coderabbit.yaml`。它只提意见，不批准 PR，也不提交代码。不使用其他 AI 审查或评论。
