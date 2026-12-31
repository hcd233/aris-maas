# 三端系统性重构实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 在不改变架构分层与外部行为的前提下，对 API、Web、CLI 三端做高复用抽象收敛与同包职责拆分，并通过全部测试、lint 与契约检查提交 PR。

**Architecture:** 保留 handler → application(port/usecase/command/query) → domain → infrastructure(repository/transport) 与 Fx 装配；Web 保持 组件 → hooks/lib → `api-client.ts` 分层；CLI 保持 `cmd/client` → `internal/client/*` 包边界。跨文件编辑使用 Serena `s.edit.replace_content` / `s.edit.replace_in_files`（session `43fd4bcb`，active project 为 worktree，不调用 `activate_project`），代码理解用 CodeGraph MCP。

**Tech Stack:** Go 1.26.12、Fiber v3、Huma v2.41、GORM、`samber/lo` v1.39.0、`samber/mo` v1.17.0、sonic；Next.js 16、React 19.2、TypeScript、Tailwind v4、Vitest。

**Spec:** `docs/superpowers/specs/2026-12-31-three-tier-refactor-design.md`

## Global Constraints

- 所有开发与验证在 `/Users/centonhuang/Desktop/code/aris-proxy-api/.worktrees/three-tier-cleanup-2026-12-31` 进行，分支 `refactor/three-tier-cleanup-2026-12-31`。
- 外部 API/OpenAPI、CLI 命令与输出、Web 交互/样式/i18n 文案 key、错误类型与 TraceID 语义全部保持不变。
- 严格遵守设计文档第 2 节分层与 `lint conv` / `golangci-lint` 规则；不修改 lint 配置或测试守护规则来让代码过关。
- 跨文件符号移动与批量替换使用 Serena `s.edit.*`；Serena 会话固定 `43fd4bcb`，禁止调用 `activate_project` 切换根目录；Serena 当前未挂 Go LSP，不依赖 `s.lsp.*` 的 Go 结果，引用查找可用 CodeGraph 或 `gopls` CLI 辅助。
- 子任务 worker **不执行 `git add` / `git commit` / `git push` / `git stash` / `git checkout`**（统一由 root 按波次提交，避免共享 index 竞争），不改 `go.mod`/`go.sum`/`package-lock.json`，不运行 `npm ci`，不新增图片，不新建 `common.go`。
- 并行 worker 文件所有权互斥；静态检查统一带 `PATH="$PWD/build/tools/bin:$PATH"` 与各 worker 独立的 `GOLANGCI_LINT_CACHE="$PWD/build/golangci-cache-<tier>"`。

## Review Focus

1. 上游开流前失败与跨协议转换后失败的 HTTP 状态码/审计 protocol 字段混淆 → `llmproxy_usecase` 审计断言与 `endpoint_fallback`、`chat_to_response` 单测钉住。
2. `Paginate` 参数由指针改成值导致调用方 `Page`/`Sort` 回写丢失，或 `dao` 与 `model` tag 差异影响绑定 → 保留 `*model.CommonParam` 指针，跑 `dao_paginate` 与 OpenAPI 字节 `cmp`。
3. JWT 路由把 `PermissionAdmin` 但走 `WithDemo` 的路由误改用普通权限中间件 → `withDemo` 显式字段 + OpenAPI JSON 字节相等 + `make api-check`。
4. React 19 Compiler lint 拦截 effect 内同步 setState 或留下失效 eslint-disable → 采用 render 期 key 派生 + 微任务发起零豁免实现，跑全量 eslint（`reportUnusedDisableDirectives: "error"`）。
5. `useAsyncAction` 把 `onSuccess` 内刷新报错当保存失败 toast、或同 tick 双击重入 → 新 hook 单测覆盖 `onSuccess` 抛错不触发 `onError`、同 tick 单飞与卸载安全。
6. CLI Pi/Qoder 列表 upsert 的 index 更新差异、重试 confirm 出错优先级、`memory` 校验失败 `TraceID` 为空被顺手改掉 → 参数化/保留分支并先补表驱动测试。
7. GET `signal` 透传改变未传 signal 调用方的 `request(url)` mock 断言形状 → 仅在 signal 存在时附加 `{ signal }` 或逐测核对原调用断言。

---

## Task 0: CLI memory API 方法层收敛（root 已完成并验证）

**Files:**
- Create: `internal/client/api/query.go`
- Modify: `internal/client/api/memory.go`
- Test: `test/unit/client/api/memory_query_test.go`

- [x] 钉住测试覆盖 query 省略/保留差异、`ExpectedVersion=0` 的 Get/Delete 差异、`nil` body 编码 `"null"`、回包版本/时间/项目校验与 `TraceID` 为空。
- [x] Serena 编辑 + `mo.Option` 构建 query，测试、`lint conv`、`golangci-lint` 全绿。

## Task 1: API Usecase 失败/JSON 构造与 trigger 块收敛（API worker 包 A）

**Files:**
- Create: `internal/application/llmproxy/usecase/forward_call.go`
- Modify: `internal/application/llmproxy/usecase/{openai,openai_chat,openai_response,anthropic,anthropic_message,openai_chat_response,anthropic_response,trigger_capture}.go`（仅限必要文件）
- Test: `test/unit/llmproxy_usecase/` 下既有或新增聚焦用例

**Interfaces:**
- Produces（包内未导出）：`type forwardCall struct`（字段含 `sub`、`met` 或原块所需依赖、`base callOutcome`、`kind enum.ProtocolKind`、`fb []byte` 等，按源码精确类型定义）；`(*forwardCall).fail` / `jsonOK` / `convFail` 返回 `(port.Result, error)`；`submitTriggerDenyAudit`；`checkLastPromptCapture[T]`、`lastPromptIndex[T]`（`collectHistory[T]` 经审查逃逸分析确认每条多一次堆切片分配、收益不足，已回退为原直白循环）。

- [ ] 先跑并补必要钉住测试（开流失败审计、转换失败 500、deny 审计 `UpstreamStatusCode` 为 0、capture/omit 短路顺序）。
- [ ] Serena 编辑实现，用 `lo`/`mo` 收敛切片查找与可选值处理，跑 `go test -count=1 ./test/unit/llmproxy_usecase/` 及 trigger 相关包。
- [ ] 跑 `lint conv` 与该范围静态检查，确认无新 Warning 与架构违规。

## Task 2: API DAO/Repository 去重、JWT 路由注册与拆文件（API worker 包 B）

**Files:**
- Modify: `internal/infrastructure/database/dao/base.go`、`internal/infrastructure/database/dao/param.go`（删除或保留安全子集）、`internal/infrastructure/repository/` 相关文件、`internal/infrastructure/repository/audit_list.go`
- Create: `internal/router/jwt_route.go`
- Modify: `internal/router/{audit,endpoint,user,session}.go`
- Pure-move: `repository/session_repository.go`、`converter/response.go`、`handler/session.go` 拆分目标新文件
- Test: `test/unit/dao_paginate/`、`test/unit/audit_*`、`test/unit/cron*`、`test/unit/demo_access_audit/`、`test/unit/web_router/`、`test/unit/session_*` 等

- [ ] 先全量查 `dao.CommonParam` 等 5 个类型引用与目标拆分文件的 `os.ReadFile`/文件名测试锁定；核实 `Paginate` 指针回写语义。
- [ ] Serena 跨文件替换 `dao.CommonParam` → `model.CommonParam`（仅安全范围），保留 `Paginate` 指针签名；抽 `paginateAuditRows[T]`（仅 `repository` 包内）。
- [ ] Serena 实现 `registerJWT` 并迁移 4 个 router 文件约 43 条路由；root 或 worker 本地验证 `go run ./internal/tool/webschema` 输出与 `build/openapi-baseline.json` 字节 `cmp` 相等（worker 输出写到 `build/openapi-worker-check.json` 避免覆盖基线）。
- [ ] 同包纯移动拆 3 个长文件并清理 import；跑聚焦单测与 lint。

## Task 3: API `internal/util` 纯通用抽象核查（并入 API worker）

- [ ] 用 CodeGraph / 只读脚本找 ≥3 个不同包重复的纯函数逻辑（例如纯数值分页 limit/offset 计算或集合非空变换）；若确实存在，封装进 `internal/util/<focused>.go`（内部用 `lo`/`mo`/标准库，不 import dto/app/api/huma/fiber，不做纯签名转发），补 `test/unit/` 单测并迁移调用方；不存在则不做。

## Task 4: Web 数据拉取与变更 hooks 抽象（Web worker）

**Files:**
- Create: `web/src/hooks/use-api-resource.ts`、`web/src/hooks/use-async-action.ts`
- Modify: `web/src/hooks/use-paginated-list.ts`、迁移 `session-detail-client.tsx`、`app/share/page.tsx`、`demo-config-card.tsx`、`dataset/page.tsx`、`harness/page.tsx`、`cron/page.tsx`、`apikeys/page.tsx`、`trigger/page.tsx`、`users/page.tsx` 中指定范围（`use-dashboard-query.ts` 因刷新保留旧 `data`/`scope` 专用契约保留基线不动）
- Test: `web/src/hooks/use-api-resource.test.ts`、`use-async-action.test.ts`、扩展 `use-paginated-list.test.ts`（复用 `web/test/render-hook.ts`）

- [ ] 读 `web/test/render-hook.ts` 与现有 hook 测试写法；先写新 hook 单测（竞态、abort、Activity 同 key 重跑保留 data、单飞、onSuccess 异常隔离）。
- [ ] 确认目标文件是否被 `readFileSync` 测试源码锁定；实现 hook 并用 `npx eslint` 确认零豁免通过。
- [ ] 分批迁移调用点并跑聚焦 Vitest 与 tsc。

## Task 5: Web API query/signal、NDJSON 分帧与纯展示拆分（Web worker）

**Files:**
- Create: `web/src/lib/ndjson-lines.ts`（或确认更合适位置）、`web/src/components/monitor/activity-lanes-view.tsx`、`web/src/app/(dashboard)/audit/model/audit-mobile-card.tsx`
- Modify: `web/src/lib/api/{cron,dataset,session,metrics}.ts`、`web/src/lib/runtime-activity.ts`、`web/src/lib/api/agent-stream.ts`、`web/src/components/monitor/runtime-activity-panel.tsx`、`web/src/app/(dashboard)/audit/model/page.tsx`、必要时 `web/src/lib/utils.ts`
- Test: 对应新增/扩展 Vitest 测试

- [ ] 核对 `audit.test.ts`、NDJSON 两处 EOF/`fatal` 语义、源码扫描测试范围；先补 NDJSON 跨 chunk UTF-8/超长行/EOF/abort 与 query URL 快照测试。
- [ ] 实现并迁移；跑 `npm run lint && npm run format:check && npm run typecheck && npm run test`。

## Task 6: CLI 其余高价值收敛（CLI worker）

**Files:**
- Modify: `internal/client/api/agent.go`（`postAgentChecked` 收敛，不改 `memory.go`/`query.go`/`consts.go` 中 memory 部分）
- Modify: `internal/client/model/{provider_targets,qoder_target,text_targets,batch,protocol,direct}.go`（按实际证据选择，不大改结构）
- Modify: `internal/client/setup/wizard.go`、`cmd/client/{output,agent}.go`（各自 `consts.go` 可增未导出常量）
- Test: `test/unit/client/api/`（新测试文件名，不覆盖 `memory_query_test.go`）、`test/unit/client/model/`、`test/unit/client/setup/`、`test/unit/clientcmd/` 或既有 `test/e2e/clientcmd/` 自包含用例

- [ ] 分别为 `postAgentChecked`（含 Poll/Report 原校验公式）、model 列表 upsert（重复 alias / index 更新差异）、setup 重试（末次提示顺序、confirm 取消/出错返回原值）补或确认既有钉住测试先跑绿。
- [ ] 用 Serena 跨文件编辑实施，所有 CLI 字面量入 `const` 块/未导出 const，组合 `lo`/`mo` 函数，跑聚焦单测与 conv/static lint。

## Task 7: 集成验证、独立审查与提交 MR（root 执行）

- [ ] 汇总各 worker 结果，检查 `git status`/`git diff` 无越界文件、无 lint 放宽、无图片与密钥。
- [ ] 跑 OpenAPI `cmp`、`make api-check`、`make lint`（独立缓存 + go1.26 golangci-lint）、`sh script/test-go.sh ./cmd/... ./internal/... ./test/unit/...`、四平台客户端交叉编译/服务端编译、Web `make web-lint` 与 `npx next build --webpack`。
- [ ] `ponytail-review` 审查 diff 复杂度与死代码，`requesting-code-review` 独立审查并按需修复。
- [ ] 分逻辑提交（保留 Task 0 已有 commit 与后续清晰 commit）、推送分支 `refactor/three-tier-cleanup-2026-12-31` 到 `origin`，用 GitHub REST API（凭据来自 `git credential fill`，不输出 token）创建 PR 到 `master`，跟踪 CI required checks 并汇报 PR URL。
