# 三端（API / Web / CLI）系统性重构设计

- 日期：2026-12-31
- 基线：`origin/master`（`b27017f5`）
- 范围：API 服务端（`internal/` 服务端分层、`internal/router`、`internal/infrastructure`）、Web 前端（`web/src/`）、CLI 客户端（`cmd/client/`、`internal/client/`）
- 交付：单一 GitHub PR 合入 `master`，外部行为与架构分层保持不变。

## 1. 目标与非目标

### 目标
1. 收敛三端已经完成一半或尚未接入公共件的重复代码：能复用现有共享组件/hook/泛型函数/工具包的不新造平行轮子。
2. 按仓库分层归属合理抽象高复用方法：优先组合标准库（`slices`、`maps`、`cmp`）与已锁定依赖 `github.com/samber/lo`、`github.com/samber/mo`；跨包纯通用高抽象逻辑沉淀到 `internal/util`（仅限符合其导入边界者）或既有职责明确的工具包；Web 通用纯函数按契约放 `src/lib/utils.ts`，hooks 放 `src/hooks/`；CLI 扩展既有 `internal/client/api`、`internal/client/model`、`internal/client/setup`、`internal/client/ui` 等包。
3. 提升可读性与可解释性：消除 16 个同构请求方法、43 条 JWT 路由注册、9+ 处上游开流失败审计块、4 处 trigger deny 审计块、非分页拉取状态机等手抄样板；对 3 个职责混杂的 800~970 行文件做同包纯移动拆分。
4. 全程外部契约与行为不变：HTTP OpenAPI schema 字节级一致、CLI 命令/flag/stdout/stderr/退出码/文件权限/备份语义一致、Web 渲染 class/i18n key/交互顺序一致。

### 非目标（明确不做）
- 不改变 DDD/CQRS 分层方向，不绕过 port 接口或 Fx 依赖注入，不合并不同语义的 HTTP 传输层（`Client.get`、`memoryRequest`、`postAgent` 各自保留），不合并文件事务提交（`model/commit.go` 双文件回滚、`skills` 的 `os.Root` 防逃逸写入保留原样）。
- 不重写已收敛的基础设施：`runWithFallback`、`CanSwitchEndpoint`、`streamTimer`、`recordModelCall`、`WithStreamLifecycle`、`response.NewHumaBizError`、`response.WrapHTTPResponse`、`atomicfile.Write`、`usePaginatedList` 主流程、Skill 12 目标表、i18n 三语 501 key 表。
- 不修改源码正则守护测试锁死的结构（如 `sessions/page.tsx` 的行 JSX）、`agent/use-agent-session.ts`、`memory/use-memory-view.ts`、`upstream` 表单层、`liquid-glass`、`components/ui`、`lib/motion`、DSH 保注释行切片、MiniMax YAML AST 锚点、Codex/Pi 不同 RPC 帧协议。
- 不新增 cobra 命令、不新增第三方依赖、不改 `go.mod`/`go.sum`/`package-lock.json`、不手改 `web/src/lib/api/generated/types.gen.ts`、不放宽任何 lint 规则或 eslint-disable 配置、不新增或修改任何图片文件。

## 2. 分层与工具边界（硬约束）

1. `lint conv` + 架构守护测试（`test/unit/architecture_refactor`、`test/unit/dependency_injection`、`test/unit/llmproxy_usecase/architecture_test.go`）全部通过：
   - `domain` 不 import `internal/util`、`internal/dto`、`infrastructure`；`domain` 可依赖 `internal/common/util`。
   - `internal/util` 不 import `internal/dto`、`internal/application`、`internal/api`、huma、fiber；也不放依赖 GORM `database/model` 或具体业务 DTO 的函数。
   - `handler` 不直接 DB/DAO 调用（注意 `handler` 目录内任何 `.Where`/`.Find`/`.Create`/`.Save` 调用都会被 `handler_db` 扫中，因此 `handler` 目录内不要写 `lo.Find`），只 import `application/*/port` 与 DTO/response。
   - `application/llmproxy/usecase` 不 import `infrastructure/transport`、huma、fiber、`internal/api/response`、`infrastructure/metrics`；`converter` 不 import `usecase`/`infrastructure`。
   - `infrastructure` 之外不 import `infrastructure/database/model`（含 `dbmodel` 的泛型分页 helper 只能放 `internal/infrastructure/repository` 包内）。
   - 接口层（handler/middleware/router/dto/application）不新增 `context.Background()` / `context.TODO()`。
2. Go lint 细则：
   - 非 `enum`/`vo`/`dto` 包禁止 `type X = Y` 与 `type X 底层类型`（含具名函数类型与 `type CommonParam = model.CommonParam` 别名）；只允许 struct / interface 类型定义。
   - 按 2027-01-01 更新的 [Go 后端编码契约](../../agents/go-backend.md#代码契约)，`internal/`、`cmd/` 的非测试代码只允许在 `internal/common/constant` 或 `internal/common/enum` 中声明 `const`。未导出常量和函数内常量同样受限。两个包都禁止 `const X = otherPkg.Y` 转发。
   - `cmd/client` 与 `internal/client` 非测试文件里函数体中的任何字符串/数字字面量（含 `0`、`1`、`"GET"`）必须使用上述公共包或标准库中的具名常量。
   - 非豁免包避免 len≥2 字符串字面量与 `>=30` 整数裸字面量（包级 `var` 或 `const` 声明内豁免，logger、`ierr.New/Wrap*` 首参豁免）；禁止函数内非空匿名 struct；struct 命名不得以 `Req`/`Rsp`/`Request`/`Response` 结尾（除非在 `internal/dto`）。
   - 业务错误用 `ierr`（禁 `fmt.Errorf`、`errors.New`），JSON 用 `sonic`（禁 `encoding/json`），注释不写 `@param` 等模板 tag，不新建 `common.go` 堆场文件。
   - `golangci-lint`（本地固定用 go1.26.12 编译的 v2.12.2 + 独立 `GOLANGCI_LINT_CACHE` 防跨 worktree 缓存串扰）：关注 `unparam`（参数不要所有调用点传同一常量）、`gocognit`(<25)、`nestif`(<5)、`errcheck`（含 `check-blank`）、`nolintlint`（精确 linter + 理由、不冗余）、`revive` `unexported-return`、`musttag`、`gosec`。
3. 测试契约：所有 `*_test.go` 只放 `test/unit/<topic>/` 或 `test/e2e/<topic>/`；标准库 `testing`（`t.Parallel()`、helper 首行 `t.Helper()`、`t.Context()`），禁 testify/gomock/`time.Sleep`/`encoding/json`；Go 指针构造用 `new(v)`（现代 Go 指南），业务 sentinel 判定用 `errors.Is`/`errors.AsType`。

## 3. lo / mo / utils 使用准则

- 以锁定版本真实导出为准：`lo v1.39.0` **没有** `lo.MapErr`（因此 `internal/util/slice.go` 的 `util.MapErr` 保留继续用），已有 `lo.Map`/`Filter`/`FilterMap`/`FlatMap`/`Reduce`/`GroupBy`/`KeyBy`/`MapValues`/`Uniq`/`UniqBy`/`Find`/`FindOrElse`/`Ternary`/`Compact` 等可用（使用前以 `go doc` 核对签名）。
- `mo v1.17.0` 已在仓库使用：`mo.TupleToOption(v, ok).OrElse(...)`、`mo.PointerToOption`、`mo.TupleToResult`、`mo.Option` 用于可空/可选值链式处理；不要为两三行直白 `if` 强套 Monad，也不要为了炫技给热路径循环增加闭包分配。
- 集合查找/去重/映射优先 `lo`（如 `lo.FindIndexOf` 替代手写 index 循环、`lo.FilterMap` 替代 filter+map 双循环）；需要短路错误传播的切片转换用既有 `util.MapErr`；分页或切片窗口等纯通用且跨 ≥3 个包重复的逻辑可封装进 `internal/util/` 对应职责文件（禁止写成签名完全相同的纯转发 wrapper）。
- Web 通用纯辅助函数放 `src/lib/utils.ts`（遵守其既有测试 `utils.test.ts`）；有状态复用优先扩展 `src/hooks/` 现有 hook；请求封装仍在 `src/lib/api/` 与 `src/lib/api/core.ts` 内，业务组件禁止直接 `fetch`。

## 4. 各端方案摘要

### API 端
- **A1 `usecase` `forwardCall` 收口**（新 `internal/application/llmproxy/usecase/forward_call.go`）：未导出 struct `forwardCall` 聚合 `sub`/`met` 等依赖、`base callOutcome`、`kind enum.ProtocolKind`、`fb []byte` 等固定字段（避免 `unparam`），方法 `fail`/`jsonOK`/`convFail` 返回 `(port.Result, error)`。严格区分转换失败 500 与上游失败 `ProxyErrorFromUpstream`；后续审查统一了 `forwardResponseViaChatUnary` 的协议记录。无论成功还是失败，入口协议均为 Responses，上游协议均为 Chat。迁移 `openai_chat.go`、`openai_response.go`、`anthropic_message.go`、`openai_chat_response.go`、`anthropic_response.go`、`openai.go` 中对应重复块。不动 `runWithFallback`/`recordModelCall`/`streamTimer`。
- **A2 trigger deny / capture / omit 收敛**（`trigger_capture.go`、`openai.go`、`anthropic.go`）：独立 `submitTriggerDenyAudit`（`UpstreamStatusCode` 不设为 200，保持零值）与 `submitCaptureAudit` 分开；泛型 `checkLastPromptCapture[T]`、`lastPromptIndex[T]`（T 为 DTO 元素类型，只在本包私有使用，组合 `lo`/`mo` 处理切片/可选值）。历史转换循环保留原直白 `for` 实现（审查发现泛型 `collectHistory` 为适配返回切片会给每条消息多分配一个堆上切片，且只合并 2 处约 5 行循环收益不足）。保持 `IncrementHits → deny → capture 短路 → omit&capture → omit 写 SkipStore（替换外层 ctx）→ runWithFallback` 顺序；Response 字符串 input 特例与 Anthropic `isAnthropicToolResult` 排除保留。
- **A3 DAO/Repository 去重**：删除冗余 `dao/param.go`（先全量核实 `dao.CommonParam`/`PageParam`/`QueryParam`/`SortParam`/`PageInfo` 的所有引用不涉及 huma 或 JSON tag 差异敏感点；若 `QueryParam`/`SortParam` 等仍有 tag 敏感调用方，则只迁移确认安全的类型，不强行删文件），`baseDAO.Paginate` 参数改为 `*model.CommonParam` **指针**（保留原地回写 `Page`/`PageSize`/`Sort`/`SortField` 语义）。`cron_audit_repository.go` 与 `demo_access_audit_repository.go` 的分页/filter 骨架抽到 `internal/infrastructure/repository/audit_list.go` 的泛型 `paginateAuditRows[T]`（T 为 DB model，故只能在 `repository` 包内）；保留 `int64(offset) >= pageInfo.Total` 提前返回、`deleted_at = 0`、cron/demo 的 LIKE 语义与 `applyAuditKeyword` 的 `ESCAPE` 区别、不碰带 count 缓存的 `audit_repository.paginate`。
- **A4 JWT 路由泛型注册**：新 `internal/router/jwt_route.go`（`jwtRouteSpec` + `demoMWDeps` + 泛型 `registerJWT[Req, Rsp]`），显式 `withDemo bool` 选 `LimitUserPermissionWithDemoMiddleware` 或 `LimitUserPermissionMiddleware`，禁止按 perm/demoModule 推断（`listCronCallAudits` 是 `PermissionAdmin` 但走 `WithDemo`）。先迁 `audit.go`、`endpoint.go`、`user.go` 有权限中间件的 7 条、`session.go` JWT 部分；逐条核对 `serviceName == OperationID`、`Tags`/`Security`/`Summary`/`Description`/`Method`/`Path` 完全原值。验收以重构前后 `webschema` 输出 OpenAPI JSON 的 `cmp` 字节级相等 + `make api-check` 为准。
- **A5 同包纯移动拆文件**（先确认无测试 `os.ReadFile` 锁文件名）：
  - `repository/session_repository.go`：读侧移 `session_read_repository.go`，Distinct/统计 option 查询移 `session_option_repository.go`，尾部导出函数并入已有 `session_dataset_export.go`。
  - `converter/response.go`：工具映射子系统移 `response_tool_map.go`。
  - `handler/session.go`：7 个分享相关 handler 方法移 `session_share.go`（同接收者 `*sessionHandler`，清理各文件 import；注意 `handler` 新文件仍禁 `.Find` 等字样与直接依赖违规）。
- **A6 `internal/util` 纯通用高抽象补充**：仅在找到 ≥3 个不同包的真实重复纯函数模式（如分页 offset/limit 纯计算或带零值过滤的转换）时，以 `lo`/`mo`/标准库 `min`/`max`/`cmp` 封装到 `internal/util/` 职责明确的新文件并补 `test/unit/` 单测；若无 ≥3 处真实调用则不强行添加（YAGNI）。

### Web 端
- **W1 `useApiResource`**（新 `src/hooks/use-api-resource.ts`）：非分页拉取 hook。零 `set-state-in-effect` 豁免实现（render 期 `prevKey !== key` 守卫派生重置 + effect 内微任务发起且先查 `signal.aborted`，StrictMode 首轮不多发）；cleanup `abort()`，过期响应不落地不弹错；同 key 因 `<Activity>` 暂停/恢复重跑 effect 时保留已有 `data` 不闪骨架。接口：
  `useApiResource<T, E = unknown>(key: string | null, fetcher: (signal: AbortSignal) => Promise<T>, options?: { mapError?: (err: unknown) => E; onError?: (err: E) => void })` 返回 `{ data, loading, error, reload }`。
  迁移 `session-detail-client.tsx`（metadata 与 questionList，重试通过本地 retry 序号拼入 key 同步派生重置，`metadata` 与 `metadataFailure` 保持互斥，接 `classifyMetadataFailure`/`fetchSessionMetadata`）、`app/share/page.tsx`、`demo-config-card.tsx`、`dataset/page.tsx`（preview 与 sample）。`useDashboardQuery` 经独立审查核实其「刷新/换 key 保留旧 `data` 与已落定 `scope` + `replaceEqualDeep` 结构共享」属于专用状态机（强套通用 hook 会整屏闪骨架与图表双次重建），**保留基线实现不动**。先查各目标文件是否被 `readFileSync` 测试断言锁定。
- **W2 `useAsyncAction`**（新 `src/hooks/use-async-action.ts`）：
  `useAsyncAction<A extends unknown[], R>(fn: (...args: A) => Promise<R>, options?: { errorTitle?: string; onSuccess?: (result: R, args: A) => void | Promise<void>; onError?: (err: unknown) => void })` 返回 `{ run, busy }`。用 `inFlight` ref 防同 tick 重入，`busy` state 驱动按钮态；`fn` 抛错走 `onError`（默认 `showErrorToast`，传 `errorTitle` 透传）并复位；`onSuccess` 放在 catch 范围外，避免 `onSuccess` 里的刷新异常被误报成保存失败。
  迁移 `harness/page.tsx`、`session-detail-client.tsx`（评分/删分，保留与 loading 互斥）、`cron/page.tsx`（保留 ResourceLocked 特判）、`apikeys/page.tsx`、`trigger/page.tsx` 中语义匹配的 `setX(true) → try/catch/finally` 动作；不动失败关窗语义不同的 `useDeleteConfirm`/`AlertDialogAction`。
- **W3 扩展 `usePaginatedList` 筛选胶水**：在 `src/hooks/use-paginated-list.ts` 增导出 `useFilterListLoad`（内部跨模块调用已有 `load`/`reload`，返回 `{ reloadCurrent, onPageChange }`），支持首屏页码 `"one" | "stored"` 两档；迁移 `apikeys`、`cron`、`users`（首屏第 1 页档）与 `trigger` 刷新；`shares` 与 `sessions` 特殊快照逻辑不迁。显式把新 query 传给 `load(1, pageSize, query)`，避免闭包旧值。
- **W4 API query / signal / NDJSON 与 `utils.ts` 复用**：
  - `cron.ts` 复用 `auditListQuery`（先确认参数子集与顺序字节一致），`dataset.ts` 内提私有 `recipeQuery`（保持参数顺序与 `minScore:0` 省略规则）。
  - `getSessionMetadata`、`getRuntimeMetrics`、`previewDataset`、`previewDatasetFormat` 末尾追加可选 `signal?: AbortSignal`：仅当 `signal !== undefined` 时传 `{ signal }`（或按现有测试精确断言的形状处理），保证未传 signal 的旧调用 `request` 第二参数形状完全不变。
  - 新建 `src/lib/ndjson-lines.ts` 收敛 `runtime-activity.ts` 与 `api/agent-stream.ts` 的重复字节分帧逻辑；`TextDecoder` 的 `fatal` 配置、单行字节上限、`finally` `releaseLock()`、EOF 残行策略按两处各自原语义参数化或保留差异，不强行统一 EOF 行为。两处继续走 `fetchWithAuth`。
  - 纯通用格式化/query 辅助若在两处以上重复且无编码差异，按 `web-frontend.md` 契约放 `src/lib/utils.ts` 并在 `utils.test.ts` 补测。
- **W5 纯展示拆分（仅无源码测试耦合处）**：
  - `monitor/runtime-activity-panel.tsx` 的 `rowGrid`/`rowSize` 与纯展示 `ActivityList`/`ActivityInspector` 移新 `src/components/monitor/activity-lanes-view.tsx`（先确认无 `<Table fit>` 源码扫描或文件名断言受影响），`Player` state/定时器留原处。
  - `audit/model/page.tsx` 移动卡片 JSX 抽同目录纯展示 `AuditMobileCard`（`expandedId` 留父级），`formatProtocol` 的内联 map 提模块常量。

### CLI 端
- **C1（已完成并提交）**：`internal/client/api/memory.go` 拆出 `query.go`（`mo.Option[queryField]` 表达可选 query，`buildQueryFields` 汇总），`queryMemory`/`bodyMemory` 收敛无 body/带 JSON body 请求与 `hasMemoryWriteStamp` 校验，`memoryRequest` 逐字未动，16 个方法签名不变。继续补 `agent.go` 的 `postAgentChecked` 收敛 `Register`/`Report`/`Poll`/`Offline` 的 `postAgent` + `withAgentTrace` 样板（`Event` 保留 `EventReceipt` 包装），`Poll`/`Report` 校验公式逐字保留。
- **C2 `model export` 合并与列表查找收敛**：在 `batch.go` 加 `(b *batch) editJSON(fn func(map[string]any)) error` 收敛 `readJSONObject → childMap/修改 → Marshal → b.add`；Pi/Qoder 等手写 index 查找循环改用 `lo.FindIndexOf`/`lo.Find` 收敛查找，但**保留各目标原有 upsert 差异**（如 Pi 追加不更新 `index`、Qoder 更新；DSH 删未选模型而 Pi/Qoder 保留用户模型；OpenCode modern/legacy 结构、Codex 容量上限等），先补重复 alias/边界测试再改。target profile 表只在确能减少 switch 重复且不引入巨型配置 struct 时采用（函数类型内联不写 `type X func`）。
- **C3 `setup/wizard.go` 双 init 重试循环**：抽 `retrySpec` struct + `runWithRetry`，合并 `checkHealthWithRetry`/`checkAPIKeyWithRetry`，保留每轮 `RunWithSpinner`、`maxAttempts=5`、末次先打 `lastKey` 再返回原 `err`、`confirm` 取消返回原 `err`、`confirm` 出错返回 `confirmErr` 的顺序。所有文案走现有常量（`cmd/client`/`internal/client` 零字面量规则）。
- **C4 `cmd/client` 输出分支窄收敛**：`output.go` 加 `writeView`（用 `ui.JSONEncoder` 处理 JSON 分支），迁移 `agent.go` `startAgent`/`showAgentStatus`/`stopAgent` 三处同构 JSON-vs-Markdown 输出，notice 分支与特殊格式不动；同步核对 `--json`/`--interactive` 测试。

## 5. 验收门禁

1. OpenAPI 契约：重构前后 `go run ./internal/tool/webschema` 输出 JSON `cmp` 完全一致；`make api-check` 通过（`types.gen.ts` 无 diff）。
2. Go：`sh script/test-go.sh ./cmd/... ./internal/... ./test/unit/...` 全绿；自包含 E2E 聚焦包（`test/e2e/clientcmd` 相关用例、`test/e2e/demo_access_audit` 若本地具备依赖则跑，不具备时记录）通过；`make lint`（`lint conv` + go1.26.12 构建的 `golangci-lint v2.12.2` + 独立缓存）0 issues。改动包交叉编译四平台客户端或服务端构建通过（用 `go build ./cmd/server ./cmd/client` 或 `GOOS` 交叉编译到 `build/` 下验证）。
3. Web：`make web-lint`（api-check + eslint + prettier format:check + tsc + vitest）全绿；在 worktree 用 `npx next build --webpack` 配合字体代理环境变量验证静态导出构建成功。
4. 提交前：`ponytail-review` 审查本次 diff 的投机抽象/死代码，`requesting-code-review` 做独立审查，确认无分层破坏、无外部行为变化、无图片/密钥误入库。
