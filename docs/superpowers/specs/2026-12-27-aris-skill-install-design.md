# Aris CLI 安装官方 Skill

用户通过同一条命令为不同 Agent 安装 `aris-memory` 和 `aris-cli`。前者按需读取资料，经授权可管理项目、记忆和偏好。后者只读检查版本、配置发现、连通性和本地 Agent 状态。安装无需 Aris 凭据，不触碰本地会话、配置或开发用 Skill。

## 交互与范围

参考 [Vercel Skills 的 add 命令](https://github.com/vercel-labs/skills/blob/main/docs/commands.md)，沿用 Skill 和 Agent 多选、项目与用户范围、路径预览和确认。客户端保持单个 Go 可执行文件。两份文档很小，直接复制可独立使用，省去公共缓存和跨工具符号链接。

- `aris skill list [--version bundled|latest|vX.Y.Z] [--json]` 列出该包的版本、名称、描述和支持的 Agent。`aris skills add` 与 `aris skill install` 等价。
- 终端里未填的选项由向导补齐。空格多选、回车继续，标记本机检测到的 Agent。范围可选当前项目、全局或输入指定目录。预览版本、各目标文件和变更动作，确认才写入。取消不写文件。
- `-s/--skill` 或位置参数可选多个名字，`--all` 选择包内全部 Skill。`-a/--agent` 可重复或逗号分隔。脚本必须明确选择 Skill 和 Agent（或直接目录），默认当前项目。`-g/--global`、`--project <项目根>`、`--dir <技能目录>` 三选一，后者直接写 `<目录>/<名字>/SKILL.md`，无需 Agent。`-y/--yes` 跳过确认，`--dry-run` 只预览，`--force` 才允许替换不同内容。
## 安装目录

每个目标目录下添加 `<名称>/SKILL.md`。共享目录只写一次，其他兼容工具也可能发现同一份文档。全局使用当前用户的默认位置，自定义位置请用 `--dir` 明确指定。

| Agent | `--agent` | 相对项目根目录 | 相对用户主目录 |
|---|---|---|---|
| [Codex](https://developers.openai.com/codex/skills/) | `codex` | `.agents/skills` | `.agents/skills` |
| [Claude Code](https://code.claude.com/docs/en/skills) | `claude-code` | `.claude/skills` | `.claude/skills` |
| [OpenCode](https://opencode.ai/docs/skills/) | `opencode` | `.opencode/skills` | `.config/opencode/skills` |
| [Pi](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/skills.md#add-it-to-pi) | `pi` | `.pi/skills` | `.pi/agent/skills` |
| [Cursor](https://cursor.com/docs/context/skills) | `cursor` | `.cursor/skills` | `.cursor/skills` |
| [Gemini CLI](https://geminicli.com/docs/cli/skills/) | `gemini-cli` | `.gemini/skills` | `.gemini/skills` |
| [GitHub Copilot](https://docs.github.com/en/copilot/concepts/customizations/agent-skills) | `github-copilot` | `.github/skills` | `.copilot/skills` |
| [Qwen Code](https://qwenlm.github.io/qwen-code-docs/en/users/features/skills/) | `qwen-code` | `.qwen/skills` | `.qwen/skills` |
| [Kimi Code](https://www.kimi.com/code/docs/en/kimi-code-cli/customization/skills) | `kimi-cli` | `.agents/skills` | `.agents/skills` |
| [Qoder](https://github.com/vercel-labs/skills/blob/main/docs/agents.md) | `qoder` | `.agents/skills` | `.agents/skills` |
| [MiniMax Code](https://github.com/MiniMax-AI/minimax-code/blob/main/packages/local-runtime/assets/skills/skill-creator/SKILL.md) | `minimax-code` | `.minimax/skills` | `.minimax/skills` |
| [Antigravity](https://antigravity.google/docs/skills/) | `antigravity` | `.agents/skills` | `.gemini/config/skills` |

## 版本和边界

官方文档唯一来源为 `internal/client/skills/catalog/aris-*/SKILL.md`。CLI 内嵌同一组文件，默认离线使用随构建注入的版本。只靠在线下载会阻断离线安装，只靠内嵌则不能独立回退。每个客户端 Release 同步发布 `aris-skills.tar.gz` 和 `.sha256`，继续发布原来的记忆单包供旧用户直接下载。新 CLI 仅读取包含新版合包的标签。显式 `latest` 先固定标签，指定版本直接读取同一标签下的包与摘要，失败不降级。安装输出解析后的版本，复现或回退时传入对应标签。

只接收顶层 `aris-名称/SKILL.md` 普通文件，校验摘要、大小、路径、重复项和文档头。拒绝任意仓库、脚本、链接和路径穿越。写入前对所有目标预检，拒绝链接和未授权覆盖。相同内容不重写，不清空已有目录。逐文件原子写，跨目录遇到系统错误可能部分成功，保留已完成项并允许重跑。
