# 智能体连接原生会话实时同步实施计划

> **执行者须知：** 使用 `subagent-driven-development` 或 `executing-plans` 逐项执行；用复选框跟踪，每个任务均先验证失败再验证通过。未经用户明确授权不提交、不推送。

**目标：** 终端直接创建或继续 Codex、Pi 会话时，连接页能实时发现并按需跟随公开事件，同时显示设备系统及两层版本。

**架构：** 本地文件系统事件唤醒清单扫描和定向只读观察；以现有原生适配器为内容依据。Redis 维护短租期读者及每目标一份最新窗口，通知仅唤醒跨实例读者；Web 用独立 SSE 接收目录失效和所选目标窗口。已有 Web 任务流优先，不把观察包装成生成或历史任务。

**技术栈：** Go 1.26.12、fsnotify、Fiber/Huma、Sonic、Redis Lua 与 Pub/Sub、Next.js 静态导出、React、Vitest、Playwright。

**设计：** [2027-01-02-agent-native-live-design.md](../specs/2027-01-02-agent-native-live-design.md)

## 执行结果

2027-01-02，按确认的当前会话方式完成。工作树先在 `dd676e7a` 上开发，再快进适配 `ca6e46a1` 中的新历史机制。归档、掉线恢复、失效的历史游标以及超长工具结果均做过回归。终端阶段测试用受控进程分步放行，每一步必须早于兜底刷新；真实 Codex、Pi 的时延与公开范围见[联调记录](../../../test/e2e/agent_connection/README.md#原生实时同步实测2027-01-02)。完整命令 `make test`、`make lint`、`make web-lint`、Agent 相关竞态和独立浏览器验收均通过。未提交、未部署。

## 全局约束

- 在 `.worktrees/harness-live-2027-01-02` 的 `feature/harness-live-2027-01-02` 分支执行。只用合成记录、隔离 HOME 和回环上游，不读个人会话、不使用真实密钥、不接管外部进程。
- 上行请求上限 256 KiB；最新原生窗口 ≤ 50 条、≤ 128 KiB。心跳满 60 秒离线；旁观不续设备租约、不占两个任务槽，不污染 `/task/latest`、历史回放预算与本机日志。
- 不改变既有严格解码的注册正文、轮询、报告、任务事件和清单项。清单通知不带会话内容。跨文件语义重构使用 Serena，Go 先按仓库清单加载技能和完整指南，前端不直接修改生成类型、不新增图片文件。
- 正常路径事件触发，100 ms 合并、连续写至多 300 ms 调度一次待补读；一分钟扫描和前台 15 秒刷新只做恢复。独立测量每个 Harness 的发现、内容两组各 ≥ 20 个样本，目标分别 P95 ≤ 2 秒、≤ 1 秒。

## 审阅重点

1. 文件信号早于索引可读、会话根晚创建或替换时，不能漏掉首条或末条事件（任务 4、5）。
2. 最后一个读者离开又重开相同目标，旧代号不能再投递内容或覆盖新窗口（任务 3）。
3. 跨副本重连、撤权与慢写交错时，不能把已归档目标的窗口发给新读者（任务 3、7）。
4. 读历史结束不等于终端结束；仅当前活动回合的工具保持运行，旧工具不复活（任务 5、6）。
5. 同名设备、空版本、未知发行版与小屏长版本不得错标或挤掉状态（任务 2、7）。

### Task 1: 确认外部原生事件边界

**文件：** `test/e2e/agent_connection/fixtures/native.py`、`test/e2e/agent_connection/live_test.go`；实测复用 `test/e2e/agent_connection/harness_test.go` 的隔离模式。

**接口：** 新增夹具入口 `external`，输入工具名及 `create / started / finished / settled` 阶段，写入隔离目录。Codex 夹具只用会话文件触发信号，内容仍由独立 app-server 返回。Pi 逐段写入真实格式的 JSONL。

- [x] 以独立进程、合成提示和可暂停的回环模型核实本机 Codex、Pi 在上述四个阶段可读的消息、状态、时间和触发源；记录首次公开边界。禁止为了通过而模拟未公开的中间态。
- [x] 写 `TestAgentExternalCatalog`：先让 CLI 完成首次上报，再从外部创建，且 `len(machine.prompts(t)) == 0`；在下一轮分钟扫描前必须能从另一 API 副本读到新增行。
- [x] `rtk proxy go test -count=1 -run '^TestAgentExternalCatalog$' ./test/e2e/agent_connection`：基线因没有事件驱动的清单更新而失败；任务 4 必须转绿。

### Task 2: 系统识别与版本展示

**文件：** `internal/client/api/agent_transport.go`、`internal/client/api/agent_platform.go`、`internal/dto/agent.go`、`internal/handler/agent.go`、`internal/common/agentwire/catalog.go`、`internal/infrastructure/cache/agent_store.go`、`web/src/lib/types.ts`、`web/src/components/agent/destination-bar.tsx`、`web/src/components/agent/machine-icon.tsx`、`web/src/locales/{zh,en,ja}.json`。测试在 `test/unit/client/agent/transport_test.go`、`test/e2e/agent_connection/http_test.go`、`web/src/components/agent/machine-icon.test.tsx`。

**接口：** `agentwire.LinuxDistro(id string) string` 只返回规范白名单或空；仅注册发可选 `X-Aris-Distro`，经 Huma header 绑定，`RegisterInput.Distro` 不进入请求 JSON，`Machine.Distro` 为 `distro,omitempty`。`MachineIcon({ machine }: { machine?: AgentMachine })` 同时服务触发器和列表。

- [x] 用 `TestAgentDistro` 覆盖带引号、缺失、未知、非 Linux 注入和老注册。前端断言 `expect(label).toContain('Aris Agent')`、不同设备对应自己的版本、`protocolVersion` 不冒充 Harness 版本。
- [x] 分别执行 `rtk proxy go test -count=1 -run Distro ./test/unit/client/agent ./test/e2e/agent_connection` 与 `rtk proxy npm --prefix web test -- machine-icon`，确认缺字段或未渲染导致失败。
- [x] 实现有界读取 `/etc/os-release` 和备用 `/usr/lib/os-release` 的 `ID`，按设计第 5 节覆盖 12 类发行版。右上角标和右下在线点分离，Windows/macOS、通用 Linux 和未知设备均可访问；只在展开时增加版本，不掩盖状态。重跑两组用例，核实非 Linux 不带发行版。

### Task 3: 跨副本通知、只读租约与鉴权

**文件：** 新增 `internal/common/agentwire/live.go`、`internal/application/agentconnection/{command,query}/live.go`、`internal/infrastructure/cache/agent_live.{go,lua}`、`internal/handler/agent_live.go`；扩展 `internal/application/agentconnection/port/store.go`、`internal/common/constant/{route,string,rediskey}.go`、`internal/common/enum/agent.go`、`internal/infrastructure/cache/agent_{catalog,poll,event}.lua`、`internal/dto/agent.go`、`internal/router/agent.go`。测试 `test/unit/agent_connection/live_test.go`、`test/e2e/agent_connection/live_test.go`。

**接口：** `Store.Watch(context.Context, Actor, wire.WatchInput) (wire.WatchResult, error)`、`Store.PublishLive(context.Context, Actor, wire.LiveInput) (wire.LiveResult, error)`、`Store.SubscribeLive(context.Context, Actor, wire.LiveQuery) (LiveReader, error)`；`LiveReader` 负责 `Next(context.Context) (wire.LiveFrame, error)` 和幂等 `Close()`。新路径相对现有 Agent 路由组：

| 路由 | 数据约定 |
| --- | --- |
| Web `GET /live/stream` | 目标四字段要么全部省略，要么全部有效。SSE 帧 `type=ready/catalog/window/unavailable`；`window` 含 `target, watchId, seq, state, messages, before, activeMessageIds`，`before` 可 null。只有确认在执行的当前回合提供活动消息 ID。 |
| CLI `POST /watch` | 输入 `bootId, version`，首次版本为空；返回 `version, targets[]`，每项含 `target, watchId, remainingMs, lastSeq`。`target` 始终是 `machineId, harness, workspaceId, sessionId`。 |
| CLI `POST /live` | 输入 `bootId` 和上述窗口字段；`state` 为 `running/idle/failed/interrupted/unknown`，`seq` 从 1 递增，回执 `ackSeq`。只接受已授权观察，复用 `validHistory` 的可见消息校验。 |

- [x] `TestAgentLive` 断言 `readerA.watchId == readerB.watchId`，释放最后一个后重新订阅代号不同；验证重复帧幂等、等序异文拒绝、旧批次/无读者/越权/过期拒绝、跨副本收到最新窗口、`latest` 不变；`TestAgentLiveHTTP` 覆盖 JWT 到期、半目标、超限及离线。先跑 `rtk proxy go test -count=1 -run AgentLive ./test/unit/agent_connection ./test/e2e/agent_connection`，确认缺接口失败。
- [x] 建立上述具体协议与校验。复用现有账号槽、Redis 时钟、`catalogVisible` 和两级 `history` 检查。订阅先监听再取状态，读者有效期取 60 秒、JWT 到期与实际授权的最早值；到期、下线、撤权、换批、归档后旧窗口不可读。读写核验账号、设备、boot、目标和代号。只保留最新完整帧，重复提交不得重放通知。
- [x] 在真正切换可见目录、注册和显式下线、归档和原生目标写入失效处通知。Pub/Sub 仅唤醒，订阅建立及异常重连后补查。`watch` 按版本变化立即返回，最长 15 秒；不复用派单槽、普通 Redis 阻塞连接或读者心跳续租设备。
- [x] 挂接 Huma、SSE 首帧及释放、跨副本限额、JWT 和排空取消。重跑上述测试且检查每个用例实跑；`rtk make api-gen` 同步 `web/src/lib/api/generated/types.gen.ts`，`rtk make api-check` 无差异。

### Task 4: 事件唤醒的清单发现

**文件：** `go.mod`、`internal/client/agent/{catalog,report,watch}.go`、`internal/client/agent/{codex,pi}/adapter.go`；测试 `test/unit/client/agent/watch_test.go` 及任务 1 的跨实例测试。

**接口：** `WatchSessions(ctx context.Context, root string, changed func(string)) error` 只传已核验根内的变动路径，空路径表示需要全量校准；`Catalog.Run` 持有监听生命周期和每工具的合并队列。适配器提供 `SessionRoot() string`，测试替身不强制实现。

- [x] `TestWatchSessions` 先断言根晚创建、嵌套目录、重命名和连续写的末次事件可达，符号链接不能扩大监听范围，取消后退出。`rtk proxy go test -count=1 -run WatchSessions ./test/unit/client/agent` 应因缺少监听失败。
- [x] 先监听后扫描，提升已有 fsnotify 为直接依赖。信号合并沿用 `tool.wake` 与原发布代次；在途只标记补查，不反复取消。对新增、删改及变更的元信息更新索引，已知文件写入不逐条重启工具或枚举模型。监听异常、目录替换补扫，晚可见有界重试，重复摘要不通知。
- [x] 重跑监听单测及 `TestAgentExternalCatalog`，两工具均在 60 秒兜底之前出现且无生成请求；无读者时不得打开正文上行通道。

### Task 5: CLI 只读观察与上行

**文件：** `internal/client/api/{agent,agent_transport}.go`、`internal/client/agent/{daemon,runner,live,catalog}.go`、`internal/client/agent/native/adapter.go`、`internal/client/agent/codex/{live,history}.go`、`internal/client/agent/pi/{live,sessions}.go`；测试 `test/unit/client/agent/live_test.go`、`test/e2e/agent_connection/live_test.go`。

**接口：** `AgentClient.Watch(ctx context.Context, in wire.WatchInput) (wire.WatchResult, error)` 与 `AgentClient.PublishLive(ctx context.Context, in wire.LiveInput) (wire.LiveResult, error)`。每个观察持有 `Read(ctx context.Context) (wire.LiveWindow, error)` 及 `Close()`，其中 `LiveWindow` 是任务 3 的 `state, messages, before, activeMessageIds`。与生成进程分离。

- [x] `TestAgentObserveNative` 先验证首读、同秒多次写、活动回合 ID、工具乱序、半行、文件被替换、最后一帧重试和无订阅零正文；`rtk proxy go test -count=1 -run AgentObserveNative ./test/unit/client/agent ./test/e2e/agent_connection` 应因无观察失败。
- [x] 复用原生可见性和历史投影；Codex 用只读独占 RPC 核实线程和回合，Pi 用已验根和同文件身份重新打开、校验头部并沿当前分支读完整行。不能复用严格匹配旧大小的写句柄作追加读，不能弱化写保护。依据原生状态区分当前回合与旧调用，未知不宣告结束。
- [x] 在守护进程启动批次内独立管理 `/watch`，复用现有受限 HTTP 传输。立即首读，再由任务 4 的信号定向补读；同目标串行、去重、重试沿用序号。按请求发出时刻保守扣减有效期；到期、停机、换版或无读者取消自有资源。明确 404/405 降级，鉴权失败不得当作不支持。重跑聚焦测试并核对两运行槽占满仍可观察。

### Task 6: Web 事件与原生阅读窗口

**文件：** `web/src/lib/api/{agent,agent-stream,agent-live}.ts`、`web/src/lib/types.ts`、`web/src/components/agent/{use-agent-session,live,transcript,messages,catalog}.ts`、`web/src/components/agent/{agent-reader,session-row}.tsx`；测试 `web/src/lib/api/agent.test.ts`、`web/src/components/agent/{live,recovery,transcript}.test.ts`。

**接口：** `streamAgentLive(target: AgentTarget | null, signal: AbortSignal): AsyncIterable<AgentLiveFrame>`；`applyLiveWindow(previous: TranscriptState | null, frame: AgentLiveWindow): TranscriptState`，与任务 `seq` 分离。

- [x] `rtk proxy env -u NEXT_PUBLIC_API_BASE_URL npm --prefix web test -- src/components/agent/ src/lib/api/agent.test.ts` 先验证新增断言失败：`expect(activeTool.phase).toBe('started')`、`expect(previousTool.phase).toBe('interrupted')`、旧连接/旧历史/跨账号晚到不覆盖、分页保留最新窗口、同 ID 去重、未选目标不读正文。
- [x] 复用 `fetchWithAuth` 和 `readSSEData` 严格解码，前台一页一条订阅，先握手再校准。按账号与目标轮换取消；通知合并并静默刷新，丢失或重连补查，不争抢原有任务流。已知原生目标已接管时，不能由目录时间变化反复派 `history`。
- [x] 复用可见消息 ID 与锚点；仅当前活动回合保留运行中，终态、未知和离线不误报。Web 生成优先，终态后核对本机再恢复旁观。保留草稿、菜单、焦点、滚动和工具展开。重跑 Web 聚焦测试及 `rtk proxy npm --prefix web run typecheck`，全部通过。

### Task 7: 端到端验证及收尾

**文件：** `test/e2e/agent_connection/{browser_test.go,browser.cjs,web.cjs,live_test.go,README.md}`、`CONTEXT.md`、`web/CONTEXT.md`。复用 `browserStack`、`runBrowser` 和任务 1 的阶段夹具。

- [x] 添加 `TestAgentBrowserLive`。独立进程发起，暂停兜底，`assert.equal(generationRequests, 0)`；在终端放行前断言 DOM 已有运行中和工具结果。覆盖中途进入、空闲续聊、跨副本切换、隐藏恢复、撤权、两订阅者及最后离开。对照旧链路应超时在首个新增行或运行中断言，而不是启动错误。
- [x] `rtk proxy env -u NEXT_PUBLIC_API_BASE_URL npm --prefix web run build -- --webpack` 后运行 `rtk proxy go test -v -count=1 -timeout=360s ./test/e2e/agent_connection` 和 `rtk proxy node --test test/e2e/agent_connection/web.cjs`，逐项核对无跳过。浏览器检查中英日、双主题、窄屏、长预发布版本、系统角标和离线禁用。Windows 只验证上报样例。
- [x] 单独运行隔离的真实工具对照，记录动作、首次原生可读、DOM 到达三个时点；各组报告样本数、失败、按最近秩计算的 P95 和最大值，真实与模拟数据分开。未公开阶段不假报实测，不以提高轮询频率替代事件。
- [x] `rtk proxy go test -race -count=1 ./test/unit/client/agent ./test/unit/agent_connection`、`rtk make lint`、`rtk proxy env -u NEXT_PUBLIC_API_BASE_URL make web-lint`。更新术语与实测边界，审阅 diff、复核图片策略及真实工作树状态。仅交付实际改动和验证证据，不合并、不发布。
