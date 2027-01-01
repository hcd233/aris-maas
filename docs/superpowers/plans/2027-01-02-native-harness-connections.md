# 原生会话接续兼容层实施计划

> 执行要求：使用 Superpowers `executing-plans` 或 `subagent-driven-development`，按复选框跟踪任务。未通过原客户端准入的工具不启用。

**目标：** 先让连接协议、服务端存储、设备端和页面安全识别三个仅接续已有会话的工具，保持旧设备可用；三端各自独立验收后才开放真实读写。

**架构：** 复用既有不透明目标、清单、任务和订阅。服务端声明协议可识别的工具；设备的本地授权和适配器注册决定是否实际上报。页面不根据协议名单构造不存在的选项。

**技术栈：** Go 1.26.12、Redis Lua、Next.js/React、Vitest、Playwright。

**设计：** [原生会话接续设计](../specs/2027-01-02-native-harness-connections-design.md)，执行基线 `d2321615`，包含设计后合入的实时订阅。

## 全局约束

- 保留协议版本和路由；`codex`、`pi` 语义不变。候选 `dsh`、`minimax-code`、`qoder-cn` 仅允许已有会话的 `history` / `send`，使用本机模型，不接收改名、归档、创建、模型覆盖或命令。
- 无独立数据、工作区、本机模拟模型和受支持的授权入口时停止该端实验，不安装临时发行包、不读日常账号或私有数据库、不注册空适配器。协议兼容不是原生准入。
- 不在日志中写正文、路径或认证材料。按仓库要求，测试、lint 和评审后一次提交，PR 不合并、不部署。

## 审查重点

1. 五个版本号不得挤占轮询任务、计时和租约字段；只上报两种工具时不多出菜单项。
2. 旧启动批次、撤权后重连、失效目录的任务回执和订阅不能复活旧授权。
3. 不可信的服务端清单不能触发探测或执行同名命令；新增工具失败不应阻断旧工具。
4. 未知工具、同名不同 ID、缺少读取能力和只读状态不能误选或扩大权限。
5. 浏览器刷新不能重发，断线不能显示成空历史，旧版 Codex/Pi 可正常操作。

### Task 1: 统一协议校验与控制面隔离

**文件：** `internal/common/{enum/agent.go,agentwire/task.go,constant/agent_cache.go}`，`internal/application/agentconnection/{command/catalog.go,query/task.go}`，`internal/infrastructure/cache/agent_{store,dispatch,catalog,event}.go` 与对应 `agent_{expire,catalog,poll,submit}.lua`（回放共用 `agent_expire.lua` 中的 `readable`），`test/unit/agent_connection/native_test.go`、`test/e2e/agent_connection/native_test.go`。

**接口：** `agentwire.Harnesses() []string` 固定顺序；`ValidHarness(name string) bool` 和 `ResumeOnly(name string) bool` 区分识别与权限。`CatalogRevisions` 是可识别清单的信息，不是授权。

- [x] 先写 `TestNativeProtocol` 验证三个精确 ID 的 `history/send`，拒绝额外动作、未知标识和选模；`TestNativeCatalog` 验证混合设备、版本偏移、同名会话、只读、撤销及再授权。
- [x] `rtk proxy go test -count=1 -run TestNative ./test/unit/agent_connection ./test/e2e/agent_connection`：现状拒绝合法新标识、缺少版本键。
- [x] 实现共享白名单和能力约束，按同一顺序生成脚本的工具表和 Go 响应偏移。新工具只接受 v2；无有效读授权即撤下旧清单，任务、订阅和回放重查授权及启动批次。
- [x] 重跑上述命令，再运行 `rtk proxy go test -count=1 ./test/unit/agent_connection ./test/e2e/agent_connection`，预期通过；浏览器另在任务 3 实跑。

### Task 2: 设备探测与安全状态

**文件：** `cmd/client/agent.go`、`internal/client/agent/{daemon,catalog,state,render,runner,log,lease,live,report,watch}.go`、`internal/client/agent/native/{adapter,target}.go`、`internal/client/api/agent_live.go`、`internal/common/constant/client_agent.go`、`test/unit/client/agent/` 中的状态、日志和清单测试、`CONTEXT.md`。

**接口：** 复用 `native.Adapter.Scan/Run`、`CatalogInput.Discover` 和任务 1 的协议名单；保留 `codex` / `pi` JSON 字段。

- [x] 先在设备单测中构造新版本表和候选工具状态，验证默认无第三种工具探测、旧版缺项不影响旧工具、白名单诊断只显示已知标识。
- [x] `rtk proxy go test -count=1 ./test/unit/client/agent`：现状不识别候选工具状态或日志。
- [x] 把可执行文件探测留给已注册的 CLI 工厂，按实际工具聚合同步失败和呈现状态。没有准入的工厂不得加入默认注册表，服务端标识不能当命令使用。
- [x] 重跑设备单测，预期通过；复查 `TestPiCrossDevice` 的隔离覆盖。

### Task 3: Web 选择器、能力与联合验收

**文件：** `web/src/lib/types.ts`、`web/src/components/agent/{actions,selection,catalog,live,use-agent-session,actions.test,catalog.test}.ts`、`web/src/components/agent/{agent-reader,destination-bar,session-row,composer}.tsx`、对应三语词典、`web/CONTEXT.md`、`test/e2e/agent_connection/{web.cjs,README.md}`。

**接口：** 消费任务 1 的原协议字段；沿用 `canSubmit`、`scopeSelection`、完整目标和既有任务原因，不猜测原因或模式。

- [x] 覆盖三种显示名称与恢复、未知值拒绝、能力交集、只读与越权操作；浏览器用受控响应验证选择、阅读、禁止新建和刷新不重发。
- [x] `rtk proxy env -u NEXT_PUBLIC_API_BASE_URL npm --prefix web test -- src/components/agent`，预期新目标选择或恢复失败。
- [x] 共享运行时白名单、过滤不可用操作、同步三语文案，记录三端实际阻塞与复跑要求，禁止以受控回归代替准入。
- [x] 重跑单测、`rtk make web-lint`、`rtk proxy env -u NEXT_PUBLIC_API_BASE_URL npm --prefix web run build -- --webpack`，执行 `rtk proxy node --test test/e2e/agent_connection/web.cjs` 和连接联合验收。预期新旧场景通过。
- [x] 运行 `rtk make test`、`rtk make lint`、`rtk git diff --check` 并精简审查。提交保留原有钩子。

独立审查整个分支，修复重要问题并复测，推送功能分支后开分阶段 PR。三端真实准入不在本轮通过项内，阻塞和验收入口见[联合验收记录](../../../test/e2e/agent_connection/README.md)。
