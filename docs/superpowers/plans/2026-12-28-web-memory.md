# Web 记忆管理实施计划

> **执行说明**：按 Superpowers `subagent-driven-development` 分任务实施和独立评审，或用 `executing-plans` 在当前会话执行。用 `- [ ]` 记录待办，只有验证通过才勾选。

**目标**：在控制台直接维护本人的项目、三类记忆与跨项目偏好，和现有 CLI 双向可见。

**架构**：Web 入口以 JWT 明确绑定本人身份，复用现有 Huma DTO、Memory 服务和事务授权；CLI 继续按 Key 认证。静态导出的 React 页面通过共享 API 客户端按需读目录和正文，写入前在本地预览，使用版本与创建回执避免误覆盖和重复提交。

**技术栈**：Go 1.25.1、Fiber v3、Huma、GORM、PostgreSQL、Sonic；Next.js 16、React 19、TypeScript、Tailwind v4、Base UI / shadcn、Vitest、Playwright。

**设计依据**：[已确认的 Web 记忆管理设计](../specs/2026-12-28-web-memory-design.md)。计划与设计一并阅读，工作树已跟进 `f28e9afe`，按主线 `1ccb74c1` 的规则保留有效 Key 对本人记忆的读写，不重建已取消的 Key 分级。

## 全局约束

- 只在 `.worktrees/web-memory-2026-12-28` 工作。以下路径和命令相对该树根；命令使用仓库的 RTK 前缀，当前 shell 无 `rtk` 时执行原命令。遵守 `AGENTS.md` 与 `docs/agents/`；先做红灯测试、再最小实现、再绿灯。跨文件语义重构用 Serena；Go 修改前按清单加载技能并完整运行现代 Go `list`，HTTP 绑定遵循 `huma-dto-conventions`。
- `/web/memory/` 单列。**固定个人偏好 | 横滑的各个项目名**，无独立偏好按钮、页内侧栏、下拉框或项目总标签。正文原行展开。保留中英日三语、现有主题、键盘及 320、390、768、1280 像素布局；不增加运行依赖，不改全局导航框架、Key 配置、数据库结构或 CLI。
- `/api/web/v1/memory` 根资源不带尾斜杠，`jwtAuth`、`PermissionUser`、`64 KiB`、拒绝未知查询参数。账号以认证上下文为准，普通用户和管理员只读写本人；Demo、待审和失效用户无权。CLI 缺 Key 不得提升为 Web。响应 `no-store`；不记录原始请求、偏好或正文，不持久化内容与草稿，不把文本交给模型。
- `limit=20`，只按 `nextCursor` 手动追加；正文按 ID 与版本单独取。项目名 1–64 单行、项目描述 1–200、记忆名称 1–80、适用场景 1–120、正文非空。LF、去首尾空白、按 Unicode 码点计，拒绝 NUL 和无效文本。知识 20/1,000/12,000，任务 10/2,000/12,000，经验 50/1,200/30,000（条数/每条/累计），偏好独立 1,000；以上为测试基准，显示及预检取服务端配额。
- 确认之前不发写请求。项目、单条、偏好分别使用各自版本；创建有 UUID，超时先核对，非创建不重放。登录身份改变必须丢弃旧状态。生产数据不得用于测试。

## 评审重点

1. **R1**：只有用户 ID 的 CLI 请求、被降权但缓存尚未失效的 JWT 均不能读；不得泄露其他用户同名项目（任务 1）。
2. **R2**：带 `+ / # &` 的项目名和多码点文字可往返；条数已满时缩短原文仍可提交（任务 2）。
3. **R3**：项目 A → B → A 时最早的 A 详情最后返回，不得覆盖新窗口；换号后没有旧文或旧错误（任务 3、4）。
4. **R4**：超时、双击、同名重建以及已保存后刷新失败，都不能造成第二次创建或静默覆盖（任务 2、3、4）。
5. **R5**：超长名称、多页、拖动结束与键盘移动焦点时，偏好和竖线不动且不误切；确认放弃前偏好草稿不消失（任务 3、4）。

---

## 文件与依赖

| 任务 | 职责 | 下游使用 |
| --- | --- | --- |
| 1 | 可信来源、授权事务、Web 路由与日志隐私 | 任务 2 按相同 DTO 实现调用 |
| 2 | 前端协议、字段预算、诊断与回执判定 | 任务 3 使用具名 API 和纯函数 |
| 3 | 导航、分页阅读、预览及写入交互 | 任务 4 只依赖可见行为和接口 |
| 4 | 静态产物浏览器验证与故障注入 | 合并前复跑 |

每项通过后检查 `git diff --check` 和测试证据，独立审阅该项差异。遵守项目先审查再提交的约定，最终仅提交本功能文件，保留钩子；不将本地工具、数据库、草图、图片或报告加入 Git。

### Task 1: 新增本人 Web 入口，锁住授权与日志边界

**文件**：修改 `internal/common/memoryview/input.go:5`、`internal/infrastructure/repository/memory_access.go:18-48`、`internal/handler/memory.go:18-23` 及调用点、`internal/router/webapi.go:20-87`、`internal/router/memory.go`、`internal/middleware/agent.go`、`internal/middleware/log.go`、`CONTEXT.md`。新增 `test/unit/memory/web_test.go`、`test/e2e/memory/web_test.go`，请求样本置于 `test/e2e/memory/fixtures/requests/`。复用 `postgres_test.go` 的 `databaseFor`、`actor` 和 `routes_test.go` 凭据辅助。

**接口**：输入现有 `handler.MemoryHandler` 与 `jwtGroup`；新增值接收者 `ForWeb() MemoryHandler`、私有 `actor(ctx context.Context) m.Actor`、`initMemoryWebRouter(api huma.API, h handler.MemoryHandler)`。输出设计 §3 的 15 个 Web 操作，使用现有 `internal/dto/memory.go` 和 `internal/common/memoryview/view.go`；不暴露 `/identity`。

- [x] **1.1 先测**：写 `TestMemoryWebRoutes`、`TestMemoryWebAccess`、`TestMemoryWebIsolation`、`TestMemoryWebPrivacy` 和 `TestMemoryWebRoundTrip`。用真实注册和临时库，验证以下断言（测试表记法）：

```text
Web(user, noKey).project.list → success；CLI(user, noKey) → denied；Web(user, keyID>0) → denied
Web(demo|pending|deleted|demoted) → denied；Admin(B).get(A.id) == get(missing)
GET /memory/identity → 未注册；POST body > 65536 或未知 query → 拒绝
Web.publish → CLI(同账号有效 Key).get.body == 原文；CLI.update → Web.get.version == 2
失败和成功的 Cache-Control == no-store；日志不包含样本标记、查询值或伪造 model
```

- [x] **1.2 红灯**：独立本地 PostgreSQL 设置 `ARIS_MEMORY_TEST_DSN` 后执行 `go test -count=1 -v -run TestMemoryWeb ./test/unit/memory ./test/e2e/memory`；确认失败在缺失 Web 入口或授权，不能以数据库跳过或构建环境故障代替。
- [x] **1.3 授权**：`Actor` 加显式 `WebSession bool`（零值为 Key 模式），仅 JWT 注册绑定的 handler 副本置真；上下文保留真实 Key ID 以拒绝混用。`withAccess` 拒绝无用户、身份冲突和 CLI 缺 Key；事务内先复核有效用户和角色，再按来源走本人或原 Key 检查。CLI `Identity` 保留主线兼容的身份自查，Web 不走自查。用既有服务，不新增 DI 层。
- [x] **1.4 路由**：按设计 §3 的表保持根 `GET/POST/PATCH/DELETE`、`/list`、`/quota`、`/creation`、`/project`、`/project/list`、`/preference`，独立 operation ID；继承 JWT 限流并附加最低用户权限。保持 CLI 路径与参数不变。鉴权、验证失败前也设置不可缓存；按完整路径段保护原始和解析后路径，排除查询与请求体的采集，保留安全结果字段。更新词汇表说明 Web 与 Key 的区别。
- [x] **1.5 绿灯**：`go test -count=1 -v ./test/unit/memory ./test/e2e/memory ./test/unit/bootstrap` 以及 `make lint-conv`；要求新增用例、CLI 原用例、真实跨端与并发最后一格测试实际通过。核对匿名、角色、同名重建、未授权响应也不能泄漏样本文本。

### Task 2: 类型化 Web 客户端与预览规则

**文件**：修改 `web/src/lib/types.ts`、`web/src/lib/api-client.ts`；新增 `web/src/lib/api/memory.ts`、`web/src/lib/memory.ts` 及对应 `memory.test.ts`。不改共享会话重试策略。

**接口**：复用 `request<T>(path: string, options?: RequestInit): Promise<T>`。`memoryApi` 方法采用 `api.memoryXxx(input: MemoryXxxReq, signal?: AbortSignal): Promise<MemoryXxxRsp>`；`Xxx` 为 `ListProjects/GetProject/CreateProject/UpdateProject/DeleteProject/Quota/List/Get/Publish/Update/Delete/GetPreference/PutPreference/ClearPreference/Creation`。Web 输入把查询键和 JSON 字段放同一对象，内部只把设计 §3 列出的写入字段序列化，偏好 GET 传 `{}`，响应按顶层字段解析。提供 `MemoryProject`、`MemoryKind`、`MemoryEntryMeta`、`MemoryEntry`、`MemoryText`、`MemoryPartition`、`MemoryTaskStatus`、`MemoryDiagnostic`，沿用现有类型，不重复声明。

- [x] **2.1 先测**：在 `api/memory.test.ts` 使用现有 API 测试的模拟请求，在 `lib/memory.test.ts` 覆盖纯函数。校验 15 个操作的 method、路径、查询、body 白名单；HTTP 200 业务错误不能当成功，未知错误不得回显内容。

```ts
expect(new URL(sent.url).searchParams.get('project')).toBe('A+B / #&中文');
expect(sent.json).toEqual({ expectedVersion: 3, status: 'done' });
expect(memoryChars(' 甲\r\n😀 ')).toBe(3);
expect(memoryChars('👩‍💻')).toBe(3);
expect(checkEntryBudget(full, shortText, longerText)).toBeNull();
expect(checkEntryBudget(full, shortText)?.dimension).toBe('count');
expect(creationAction('absent')).toBe('reconfirm');
expect(creationAction('renamed')).toBe('stop');
```

- [x] **2.2 红灯**：`npm --prefix web test -- src/lib/api/memory.test.ts src/lib/memory.test.ts` 应因缺少资源模块和纯函数失败。
- [x] **2.3 协议**：注册上述方法，根使用 `${API_PREFIX}/memory`；`URLSearchParams` 编码、空游标及全部状态省略，首次偏好版本 0 必须发送。新增 `memoryDiagnostic(error: unknown): MemoryDiagnostic | undefined`，安全读取结构化原因和配额数值；不直接展示 `ApiError.body`。读写继续走共享 `request`，读可续期，写不自动重放。
- [x] **2.4 规则**：`normalizeMemoryText(value: string): string`、`memoryChars(value: string): number`；`checkEntryBudget(partition: MemoryPartition, next: MemoryText, previous?: MemoryText): { dimension: 'itemChars' | 'count' | 'totalChars'; overBy: number } | null` 按单条、条数、总量检查差额。`creationAction(state: string): 'refresh' | 'reconfirm' | 'stop' | 'check'` 分别映射 `created`、`absent`、`renamed/deleted`、未知。加边界和四状态断言。
- [x] **2.5 绿灯**：复跑 2.2 及 `npm --prefix web run typecheck`；验证测试全过，URI 与请求体不存在多余字段。

### Task 3: 固定偏好、横向项目栏与完整管理交互

**文件**：新增 `web/src/app/(dashboard)/memory/page.tsx`、`web/src/components/memory/` 下的 `memory-workspace.tsx`、`project-strip.tsx`、`entry-list.tsx`、`preference-pane.tsx`、`memory-editor.tsx`、`use-memory-directory.ts`、`memory-state.ts`、`memory-state.test.ts` 和 `memory-workspace.test.tsx`。修改 `web/src/lib/nav.ts:98-102`、`web/src/lib/nav.test.ts`、`web/src/locales/{zh,en,ja}.json`、`web/CONTEXT.md`。行为按设计 §§1、2、4、5；可在本目录内按职责拆分，不改变对外路由。

**接口**：消费任务 2 的 `api.memoryXxx` 与纯函数。导出 `MemoryWorkspace(): React.JSX.Element`，页面由 `PermissionGuard` 包裹并按已验证身份隔离。`ProjectStrip` 输入项目数组、`selection: string | null`（项目名或偏好）、选择回调、加载更多状态和回调；项目空态不冒充偏好已选。`useMemoryDirectory` 封装两套独立 `usePaginatedList`。`mergeDirectory<T>(prior: T[], page: T[], key: (item: T) => string): T[]` 保序去重；`canRestore(saved: MemoryProject, current: MemoryProject): boolean` 同名同版本方可恢复。其余组件用具名 props 传具体状态和回调，不新建全局 store。

- [x] **3.1 先测**：用 Vitest 的 `nav.test.ts`、`memory-state.test.ts`、现有 TSX 测试模式验证目录与过期状态、文案、交互组件路径；真实 DOM 交互放任务 4。

```ts
expect(mergeDirectory([a,b], [b,c], x=>x.id).map(x=>x.id)).toEqual(['m1','m2','m3']);
expect(canRestore(project, {...project, version: project.version + 1})).toBe(false);
expect(canRestore(project, {...project, name:'other'})).toBe(false);
expect(demoItem.locked).toBe(true);
expect(userItem.href).toBe('/memory/');
```

- [x] **3.2 红灯**：`npm --prefix web test -- src/lib/nav.test.ts src/components/memory` 应因导航缺失或目录模块不存在失败。
- [x] **3.3 导航**：读本地 Next `app/guides/static-exports.md`，复用 `PageHeader`、`TruncatedText`、`ListEmptyState` 等组件。在「更多 → 智能体」增加 `nav.memory`，不设 `fixed` 或 `demoModule`，不改默认常用位；中文为「记忆管理」。完成「个人偏好 | 各项目名」同一行的手动激活导航：固定区不进 `overflow-x-auto`；箭头仅溢出显示，支持横滑、拖动防误选、键盘左右聚焦和 Enter/空格选中，追加列表保留滚动位置。长名称提示全文，标题行新建项目。
- [x] **3.4 阅读**：项目首项默认选中「项目知识」，按 `kind` 匹配分区。两个目录显式传查询、游标和已有行，`extra` 返回下一游标；禁用持久化和自动拉页。分类或项目变化清任务筛选，切项目保留类别；手动刷新、加载更多、空态、无效游标与失败重试分开。`active/done` 只用于任务。单行按 ID、版本取详情，纯文本保留换行。切范围立即废弃旧请求与正文，不能只比项目名；回原项目先核版本，未变恢复分类、筛选、目录、滚动位置并重读展开行，否则刷新并提示。无项目也能切偏好。
- [x] **3.5 写入**：项目和三类记忆使用居中表单，偏好原页查看、编辑、预览，切入才读。按设计 §2 校验长度、Unicode 和多行文本，显示账号、目标、最终文本、变更与最新配额；预览前核对项目及配额版本，禁止静默换版本。处理取消、Esc、背景关闭、偏好切项目及新建项目的放弃确认，重编辑需再预览。任务状态只提交状态和版本；删单条、清偏好、删项目分别确认，整项目核对三类总数和完整名称。处理中禁重复、禁切换，换号直接清空。
- [x] **3.6 恢复**：确认创建才生成 `crypto.randomUUID()`，冻结原请求和目标。结果不明查 `memoryCreation`，仅 `absent` 且原目标、版本、内容一致可再确认复用 ID。其他写入结果不明先查现状，业务冲突保留草稿供核对。成功后按设计刷新，刷新失败只重读；权限丢失和过期响应不回填。三语错误用安全原因、配额差额与追踪号，不输出原始响应。
- [x] **3.7 绿灯**：复跑 3.2、`npm --prefix web run typecheck`、`make web-lint`，检查静态构建 `npm --prefix web run build -- --webpack` 产出 `web/out/memory/index.html`。

### Task 4: 在真实浏览器固定交互与异常路径

**文件**：新增 `test/e2e/web_memory/interactions.cjs`，需要时将模拟响应分离到同目录 `fixtures/`；参考 `test/e2e/web_glass/interactions.cjs`。只使用本地构建产物和模拟账号，不连生产。发现产品缺陷交回对应任务修复。

**接口**：使用 `node:test`、Playwright、静态导出的 `/web/memory/` 与任务 1 的 15 个端点。浏览器依赖在工作树忽略目录，`NODE_PATH` 指向其 `node_modules`，不改 web 锁文件。

- [x] **4.1 先测**：先让错误路径或错误坐标的负对照失败，再恢复正确目标。用页面可访问名称和可见行为断言，不用读取 React 私有状态。桌面与窄屏分别测试短列表、超长名字、超过 20 个项目、触摸和键盘。以下变量由真实 DOM 和请求记录取得。

```js
assert.deepEqual(after.fixedX, before.fixedX);
assert.ok(after.scrollLeft > before.scrollLeft);
assert.equal(after.selected, before.selected);
assert.equal(documentOverflow, 0);
assert.equal(writesBeforeConfirmation, 0);
assert.equal(new Set(createRequestIds).size, 1);
assert.equal(staleBodyVisible, false);
```

- [x] **4.2 场景**：覆盖 R3–R5、偏好切回恢复与变更、切换账号、未保存离开保护、空项目维护偏好、创建到删除、任务筛选、额度满、确认名称不符、预览取消不写、正文不渲染 HTML、无效游标、四种回执与刷新失败仅重读。检查两主题、三语和四档宽度，不把可横滑项目区误报为整页溢出。
- [x] **4.3 验证**：`node --test test/e2e/web_memory/interactions.cjs` 全过且无未捕获错误；`make lint`、`make test`、`make web-lint`、Webpack 构建和任务 1 的真实数据库回归通过，逐项记录实际跳过。必要时重建静态产物后再跑浏览器测试。
- [ ] **4.4 交付**：逐项及全分支独立评审，处理阻断问题；整理可复用的工程经验供本人预览，绝不代写远端记忆。按授权正常提交、推送源分支、向 `master` 创建 PR，核对 head、冲突与必需检查，成功后合并。确认远端已合并再清理该源分支和本任务工作树，跟踪自动发布；未合并或鉴权不足时保留源分支，列出确切阻塞。

## 可复用工程经验（供本人预览，未写入远端记忆）

**标题**：Web 与 CLI 共用记忆时，分开校验调用身份、对象版本与写入回执。

**简述**：用于接入新的本人数据入口、排查跨标签续期丢草稿或网络失败后重复创建。

**正文**：只从已认证的路由构造调用身份。缺少 Key 不是 Web 登录证明；事务内仍要复核角色与归属。无请求体字段的 Huma 操作也要在入口检查实际字节数，解码前拒绝无效 Unicode，错误不得回显原文。浏览器里用账号与权限隔离草稿，用凭据代次隔离请求；旧写请求先于续期通知结束也要保留创建 UUID 供核对。切回原项目先比项目版本，再按条目 ID 与版本重读正文。回归时分别模拟先换凭据和先收到响应，并用独立数据库验证跨端读写、撤权与同名重建。
