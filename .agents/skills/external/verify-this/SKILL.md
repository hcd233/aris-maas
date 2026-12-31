---
name: verify-this
description: Use when a bug fix needs a before/after repro or a concrete UI, CLI, API, performance or memory claim needs local evidence. 适用于“验证修复是否生效”、对照改动前后行为；不用于常规完工检查或主观评价。
---

# 验证具体结论

一次只验证一个可被推翻的断言。先写清在什么条件下、观察什么、达到什么标准才算成立。如果“更好”没有可观察的定义，先澄清标准。

1. 选能暴露问题的最小本地路径：回归测试、终端交互、浏览器操作、HTTP 响应或内存剖析。性能数字另用 `benchmark-checklist`。优先复用仓库用例；交互验证不能替代要求入库的 E2E。
2. 在修复前的版本或仍能复现问题的状态上采集基线。记录版本、命令、输入、初始状态和实际结果。不要为获取基线覆盖未提交的改动。
3. 在改动后重放同一操作。保持数据、环境、预热和故障注入时序一致，重置有副作用的测试状态。确认两次都执行了目标路径，没有跳过或命中无关缓存。
4. 比较原始结果。优先使用合成输入；只报告脱敏的最小证据，不保存真实请求正文、凭据或会话记录。缺少可比基线时说明缺口，不用单次通过替代前后对照。

| 判定 | 条件 |
| --- | --- |
| `VERIFIED` | 对照有效，变化方向正确且达标。 |
| `NOT VERIFIED` | 对照有效，但结果不变、变差或未达标。 |
| `INCONCLUSIVE` | 缺基线、测量失败、噪声过大或环境差异使结论不可靠。 |

先给一个判定，再写断言、基线、改后值、差异、目标及干扰因素。只对实际覆盖的场景下结论。

例：`VERIFIED` — 同一请求超时后重试一次，两版都从隔离空库开始。记录数从 2 行降至 1 行（减少 1 行，目标恰好 1 行）。这只验证了该重试时序。

改编自 [Cursor Team Kit · verify-this](https://github.com/cursor/plugins/blob/af458a9b16b38f5777f6961c27cd628910380dfa/cursor-team-kit/skills/verify-this/SKILL.md) · [MIT](LICENSE)。
