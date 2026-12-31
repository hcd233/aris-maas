---
name: cli-for-agents
description: Use when designing or reviewing a CLI, its help examples, or its behavior under automation. 适用于命令行接口设计、无终端卡住、脚本解析失败和重试副作用；仅使用已有命令时不触发。
---

# 面向 Agent 的 CLI 设计与审查

让自动化调用无需猜参数、等待键盘或解析装饰文本。先检查现有命令定义、逐级帮助和测试，沿用项目的命名与权限契约。不要为套用清单擅自新增命令或改变已有输出。

| 检查 | 预期行为 |
| --- | --- |
| 发现与帮助 | 稳定的“资源 + 动作”结构。每层 `--help` 只解释本层，子命令给可复制、已核实的真实示例。不要推测参数名。 |
| 非交互调用 | 普通输入可由参数或明确的 stdin 管道提供，不把密钥放进命令行。仅在有终端且需要交互时进入向导。无终端缺必填项时立即非零退出，给出缺项及纠正示例。 |
| 可解析输出 | 成功时返回可复用的 ID、版本或路径。按命令契约区分 stdout 和 stderr。Aris Memory 的 `--json` 成功结果写 stdout，失败时非零退出，结构化错误写 stderr。不要在 JSON 中混入进度、颜色或提示符。 |
| 重试与幂等 | 同一操作重跑不应重复写入。同内容跳过，写入结果不明时先查状态。遇到 `--if-version` 冲突时重读并核对差异，不能盲目换新版本号覆盖。 |
| 预览与确认 | 写操作优先提供无副作用的预览。区分跳过提示、覆盖冲突和授权；确认参数不能绕过权限或必需的版本检查。 |

例如，先看 `rtk proxy aris skill install --help`，再预览本项目的 Cursor 安装目标：

```text
rtk proxy aris skill install --all --agent cursor --project . --dry-run
```

预览只列出计划，不创建文件。对这个命令，`--yes` 只跳过提示，替换不同内容需单独明确授权并使用 `--force`。

审查时用隔离目录测试有无终端、缺参、管道、重复执行和冲突。分别核对退出码、stdout、stderr 以及文件或服务端实际变化，报告复现条件和最小修正。

改编自 [CLI for Agents · cli-for-agents](https://github.com/cursor/plugins/blob/af458a9b16b38f5777f6961c27cd628910380dfa/cli-for-agent/skills/cli-for-agents/SKILL.md) · [MIT](LICENSE)。
