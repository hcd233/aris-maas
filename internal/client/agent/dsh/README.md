# 在 Aris 连接 DSH 桌面版

更新服务端、网页和本机 Aris。用同一系统用户打开过 DeepSeek Harness 桌面 App 后，在已初始化 Aris 的设备上执行一次普通启动命令。

```sh
aris agent start
```

Agent 会自动识别 DSH 桌面配置，连接运行中的 App。无需安装插件、配置端口或单独启动其他进程。在「智能体 → 连接」中选择设备、DSH 和项目，发送第一条消息即可新建会话。选择已有会话即可读取历史或续聊。空项目同样支持新建，同名会话显示短 ID。

## 自动连接与停止

- Agent 使用已有的设备授权。检测到本机默认桌面配置并且服务端支持 DSH 后，Agent 从自身二进制释放 `~/.aris/agent/dsh/bridge.mjs`，在 `~/.dsh/profiles/desktop/cordis.patch.yml` 加入一条 `aris-bridge` 配置。应用通过[桌面宿主的热加载机制](https://github.com/deepseek-ai/deepseek-harness/blob/dsh-v0.4.0-rc.2/packages/boot/plugin-manager/README.md)加载该模块。Aris 不调用 DSH CLI，不改动应用包、依赖清单或锁文件。
- Codex、Pi 和 DSH 默认都启用，共用同一份设备授权。升级后，新版 Agent 自动启动或重启时也会接入 DSH。桌面 App 尚未初始化时，Agent 不会创建桌面配置，后续会定期重新探测。重复启动不会重复添加配置。
- `aris agent status` 固定列出三项工具状态。DSH 桌面配置或连接端点不存在时显示 `missing`，挂载或同步失败时显示 `degraded`，完成连接和清单同步后显示 `ready`。
- `aris agent stop` 撤销账号访问，移除 Agent 管理的配置项及模块，保留其他配置和 DSH 进程。已经交给 DSH 的任务可能继续在本机执行，重新提交前请核对原会话。
- 授权覆盖本地项目和普通会话。账号可查看项目路径、标题、用户和助手正文以及公开的工具输入输出，其中可能含敏感信息。任务可以使用 DSH 现有权限操作文件。只连接可信账号和设备。

## 范围和排查

- 实测 macOS arm64 桌面版 `0.4.0-rc.2` 的默认配置支持运行中加载和卸载。其他版本、系统和自定义目录尚未验证。关闭热加载的宿主需等下次打开 App 才会应用配置变化。使用时请保持 App 运行。
- 执行 `aris agent status` 查看连接状态。若连接异常，请检查版本、当前用户的文件权限和 `aris agent logs`。配置损坏、同名条目冲突或不安全的路径会阻止自动挂载，Codex 和 Pi 可继续使用。若手动修改过 Aris 条目，Agent 会保留修改并在清理失败时提示。
- 模块通过 `~/.aris/agent/dsh/bridge.sock` 与 Agent 通信，私有目录权限为 `0700`，端点权限为 `0600`。不读取桌面登录凭据。排除子代理、已归档会话和无法确认归属的项目。
- 历史按可见消息分页，每页最多 50 条。进展按公开消息和工具事件更新，不提供逐字输出或隐藏推理。模型与工具权限沿用桌面端，审批在本机进行。当前未开放远程改名、归档和切换模型。
