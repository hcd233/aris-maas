# DSH 桌面 App 接入实施计划

> 执行者按 `superpowers:subagent-driven-development` 或 `superpowers:executing-plans` 逐项实施，用复选框记录进度。

**目标**　在 Aris「智能体连接」中发现 DSH 桌面 App 的本地项目和会话，从指定项目远程新建，按 ID 读取、续聊及跟随已公开的进展。

**架构**　由普通 `aris agent start` 自动加载二进制内置的桌面连接模块，插件通过本机私有 Unix socket 向 Aris Agent 提供有限的工作区和会话操作。沿用现有设备鉴权、派单、SSE 和目录机制。插件负责确认原生身份与回合，Go 客户端负责复核本机目标、转换事件和撤权。

**技术栈**　DSH Desktop 宿主 API、Node.js、Go 1.26.12、Redis Lua、Next.js 与 Vitest。

**设计依据**　[五款工具矩阵和授权边界](../specs/2027-01-02-agent-harnesses-design.md)。本次只做 DSH 桌面 App。

## 全局约束

- 仅使用 DSH Desktop 的宿主能力。参考版本为 `dsh-v0.4.0-rc.2`。不启动其它 DSH 宿主，不读取私有凭据，不直写桌面数据库。
- 沿用 Agent 设备授权，仅支持桌面应用的本地项目和未归档用户根会话。旧设备、新旧服务器混用时保持 Codex 与 Pi 可用。首版 DSH 不提供换模型、改名、归档、自动批准或插话入口。
- 采用临时 HOME 与合成数据，真实 App 验收与夹具分开记录。未经用户要求不提交、推送或部署。

## 评审重点

1. 两个同名工作区或会话只能选中原 ID 对应的一条。
2. 丢失创建或发送回执后不自动重发。
3. 撤销插件、替换连接或切换身份后拒绝旧任务。
4. 旧设备和旧服务端缺少 DSH 项时，另外两种工具正常同步。
5. 忙碌、审批、隐藏推理和不完整消息不能被当成成功的公开正文。

---

### 任务 1　桌面插件与会话控制器

**文件**　新建 `internal/client/agent/dsh/bridge.mjs`、`internal/client/agent/dsh/profile.go` 和 `test/e2e/agent_connection/dsh.test.mjs`。

**接口**　插件导出 `apply(ctx)`，声明注入 `sessionController`，用 `ctx.effect` 管理启停。本机连接使用按行 JSON，每次连接只接受一个操作。请求限定为 `list`、`history`、`create`、`send`、`watch`，使用绝对目录、原生会话 ID 与任务 ID。返回清单、可见事件、实际绑定 ID 和终态，禁止通用远程方法执行。

- [x] 先写 `node:test` 宿主用例，要求 `assert.equal(created.sessionId, actualId)`、`assert.equal(promptCalls, 1)`，断言归档、子会话、目录错配、忙碌及未经许可的动作被拒绝。运行 `rtk proxy node --test test/e2e/agent_connection/dsh.test.mjs` 确认初次失败。
- [x] 对照宿主类型实现插件挂载、私有 socket 与关闭处理。用宿主工作区及会话控制器获取真实目标。以创建回执为准，稳定请求 ID 发首条消息，消费可见事件直到本轮终态。禁止以入队回执代替完成。
- [x] 复跑上述命令，覆盖权限拒绝、断线和回放，核验普通启动时自动热加载、重复启动幂等、停止还原配置以及之前和之后的用户设置不丢失。

### 任务 2　协议、Redis 与 Web 选择器

**文件**　修改 `internal/common/enum/agent.go`、`internal/common/agentwire/{task,live}.go`、`internal/application/agentconnection/{command/catalog,query/task}.go`、`internal/infrastructure/cache/agent_*.go` 和对应 Lua，更新 `web/src/lib/types.ts`、`web/src/components/agent/{actions.ts,destination-bar.tsx,connect-help.tsx}` 和三语文案。

**接口**　统一使用 `dsh` 和展示名 `DSH`。现有接口的 `catalogRevisions` 传输第三个独立版本，原有动作保持不变。

- [x] 在 `test/unit/agent_connection/` 及 `web/src/components/agent/` 补测试。断言 DSH 允许、未知工具拒绝，旧两项清单仍能通过，三个工具切换读写能力互不影响。运行 `rtk go test -count=1 ./test/unit/agent_connection` 及 `rtk proxy env -u NEXT_PUBLIC_API_BASE_URL npm --prefix web run test -- src/components/agent` 确认新增断言失败。
- [x] 修改清单校验、版本、任务领取与摘要偏移、实时订阅校验、Web 名称和选择器。未上报 DSH 的旧设备不显示此项，工具未就绪时可查看状态但不可派单。
- [x] 复跑上述两组测试，断言 DSH 设备离线、换批和旧客户端均无越权或回归。

### 任务 3　Aris Agent 本地适配器与授权

**文件**　新建 `internal/client/agent/dsh/`，修改 `internal/client/agent/{daemon,catalog,report,watch,state,render,log}.go`、`internal/client/agent/native/{adapter,target}.go`、`cmd/client/agent.go` 和 CLI 三语文案。测试置于 `test/unit/client/agent/`。

**接口**　实现 `native.Adapter.Scan`、`Run` 和 `native.Observable.Observe`。三种工具默认启用并共用设备授权，手动启动和自动启动时均检测桌面配置。服务端支持 DSH 才挂载。私有端点为 `~/.aris/agent/dsh/bridge.sock`，仅限当前用户访问。按宿主项目生成工作区，支持无会话的空项目。

- [x] 编写 `TestDSHDesktop`，验证 `history → user → part → done`、新建先绑定实际目标、连接被替换时返回 `target_changed`、非当前用户可控路径拒绝。运行 `rtk go test -count=1 ./test/unit/client/agent` 观察失败。
- [x] 补齐本机发现、授权、状态和事件处理。检查目录与 socket 身份，按任务截止或撤权中止读取。按历史游标分页，原生旁观只在页面有读者时传输内容。
- [x] 复跑客户端测试与 `rtk proxy go test -race -count=1 ./test/unit/client/agent ./test/unit/agent_connection`，确认无竞态且撤权失效。

### 任务 4　联合验证与交付

**文件**　补充 `test/e2e/agent_connection/` 的桌面插件联调用例和 `README.md`，更新 `CONTEXT.md`、`web/CONTEXT.md` 和自动连接说明。

- [x] 在隔离 HOME 中跑真实 Aris、API 和插件，先用受控宿主验证两条同名会话，断言新建只调用一次、续聊 ID 不变、历史读回、撤权和断线不重发。运行 `rtk proxy go test -count=1 -timeout=360s ./test/e2e/agent_connection`。
- [x] 运行 `rtk make lint`、`rtk make web-lint`、`rtk proxy env -u NEXT_PUBLIC_API_BASE_URL npm --prefix web run build -- --webpack` 和浏览器回归，记录跳过和失败。实机可用时单独核对 DSH 桌面普通列表、项目、回合及审批状态。
- [x] 复查 diff、三语、权限和兼容性，清理构建产物，分别列出已通过的链路与真实桌面待验证项。
