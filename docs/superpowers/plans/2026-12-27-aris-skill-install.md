# Aris Skill 安装实施计划

按[设计](../specs/2026-12-27-aris-skill-install-design.md)在合并项目记忆后的独立分支完成，保留原客户端更新流程。

1. 在 `test/e2e/clientcmd` 用隔离 HOME 验证命令、单选、多选、安装路径、冲突、取消与版本，先确认未实现的命令失败。更新 `test/unit/clientcmd` 的命令树契约。
2. 将产品文档移入 `internal/client/skills/catalog`，增加只读诊断流程，用同一套文档头校验处理内嵌和 Release 文件。覆盖损坏包、重复、非普通文件、过大文件和越界路径。
3. 在 `internal/client/update` 复用更新源、重定向与摘要检查。通过本地 HTTP 测试最新版本、固定版本和失败路径。调整 `release-client.yml`，核对文件清单和两个包的摘要。
4. 在 `cmd/client` 注册 Cobra 命令，`internal/client/skills` 实现终端选择和批处理共用的路径规划和执行。验证冲突不落盘、预览、明确覆盖、重复执行及共享目标去重。
5. 更新用户文档。在临时环境运行真实终端、Agent 发现、客户端测试、静态检查与工作流检查。仅提交本次改动，推送并创建独立 PR。
