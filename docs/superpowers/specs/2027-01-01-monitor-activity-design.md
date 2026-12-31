# 任务实况展示优化设计（2027-01-01）

## 1. 背景与已证实根因

在最新 `origin/master`（`eb7201138`）上阅读代码与运行 Fiber/Huma 探针确认：

1. **图表未占满可用屏幕**
   - `Player` 根容器只有 `flex flex-col`，没有视口高度约束；主卡片 `Card` 是 `shrink-0` 高度自适应，不会随剩余视口伸展。
   - `ActivityList` 行高写死为 `clamp(34px, calc((100svh - 24rem)/12), 58px)`：行高上限 58px 且依赖 `-24rem` 猜剩余空间。大屏下卡片主体停在约 732px，底部留出大片空白；矮屏或展开详情时行高与真实剩余空间不一致。
   - 与概览页 `MonitorOverview` 已有的 `xl:h-[calc(100dvh-5rem)]` 写法不一致。
2. **操作粒度只有 Web API / CLI API**
   - `TraceMiddleware` 的 `requestOperation` 按 URL 前缀把 `/api/web/v1/*`、`/api/cli/v1/*` 归为 `web_api`、`cli_api`，前端 `t("activity.op." + op)` 翻译成 `Web API`、`CLI API`。
   - 同时存在 `op.startsWith("POST /v1/") ? op.slice(9) : op` 截断，导致模型请求只显示 `responses` 而非完整路径。
   - 直接改 `op` 不可行：`op` 被用于 `ValidOp` 白名单、`span.op` 分支判断（`Begin` 判断 SSE）、`RuntimeTraceActivity` 日志三段式格式，且前端 `identifier` 正则不允许空格与斜杠。
3. **全屏模式鸡肋**：用户明确要求删除，不再保留 `requestFullscreen` 与 `fullscreen:*` 分支。
4. **无事件时跳成“正在监听”**：`Player` 在 `rows.length === 0` 时用 `min-h-60` 的文字块整体替换掉 `ActivityTimeline` + `ActivityList` 网格，导致画布消失、出现/消失时布局跳变。

## 2. 范围与非目标

- 做：桌面端（`xl+`）任务实况卡片按剩余视口高度撑满；时间线与 12 行列表精确对齐；删除全屏；增加具体接口路由标签；无事件时保留完整空图表；同步 i18n、OpenAPI TS 类型、领域词汇与旧设计文档。
- 不做：不改实时推送协议（保留 NDJSON，理由见下节）；不改全局主体宽度（仍遵守 `max-w-[1600px]` 与页面外层边距契约）；不新增 Glass 依赖、不运行 `shadcn add`、不改 `op` 词表语义；不提交、不推送（提交、MR、推送权限留给用户）。

## 3. 后台流协议评估：保留 NDJSON，不改成 SSE

结论：**不改 SSE，继续使用 fetch ReadableStream + NDJSON**。依据：

1. **鉴权与刷新**：浏览器原生 `EventSource` 不能携带 `Authorization: Bearer` 请求头，也不能在 401 时走现有 `fetchWithAuth`（`withSessionRetry`）令牌刷新。本页监控只面向管理员 Bearer JWT 鉴权。
2. **fetch + SSE 也无净收益**：若用 fetch 解析 `text/event-stream`，仍需自写 `data:` / 多行拼接解析器；SSE 的核心增值点 `Last-Event-ID` 断点续传在本协议里不成立——`seq` 在每条连接内从 0 递增，重连语义本来就是“新快照全量替换 + 后续增量”，且 `bootId` 区分进程重启。
3. **项目契约已围绕 NDJSON 对齐**：`fetchWithAuth` 对 `application/x-ndjson` 有专门的 401 / 10001 续期分支；`readNdjsonLines` 提供 1 MiB 单行上限、跨 chunk UTF-8 fatal 解码、EOF 未闭合行检测；`agent-stream.ts`、`dataset.ts` 也复用这套 NDJSON 基建。响应已带 `Cache-Control: no-store`、`X-Accel-Buffering: no` 和 `ImmediateHeaderFlush`，代理缓冲问题已解决。换 SSE 只会增加 framing 开销与回归面，不改变流式行为。

## 4. 具体接口粒度：独立 `route` 字段 + Huma 全局中间件

### 备选方案对比

| 方案 | 优点 | 缺点 | 结论 |
| --- | --- | --- | --- |
| A. 保留 `op` 为操作类别，新增可选 `route`（`METHOD /路由模板`） | `op` 生命周期与回放标注兼容；快照/增量可独立更新 `route` 而不切断时间线步骤；向后兼容 | 需在 Task/Event/Segment 加 1 个可选字段 | **采用** |
| B. 直接把 `op` 改成 `GET /api/...` | 少一个字段 | 破坏 `ValidOp`、`Begin` 的 SSE 分支判断、trace 日志三段格式、前端 `identifier` 校验和翻译键 | 否决 |
| C. 为每个 Web/CLI 接口手写 `ActivityOp*` 常量与三语翻译 | 完全静态 | 百级路由持续同步三份枚举与翻译，维护成本高且违背 DRY/YAGNI | 否决 |

### 数据链路设计

- **值格式**：`route = "<METHOD> <route.Path>"`，例如 `GET /api/web/v1/session/list`、`GET /api/web/v1/session/:id`、`POST /api/cli/v1/agent/poll`。只取 Fiber 匹配后的注册路由模板，**绝不**读取 `OriginalURL`、查询串或路径参数实际值，避免泄露 ID、token 或用户数据。
- **采集位置**：在 `api.NewHumaAPI` 中通过根 `huma.API.UseMiddleware` 注册 `middleware.ActivityRouteMiddleware()`（探针已验证：根 API 上注册的 Huma 中间件对之后 `huma.NewGroup` 的 Web、CLI、OpenAI 分组及根路径路由全部生效，且在参数解析、业务 handler 之前执行，此时 `humafiber.Unwrap(ctx).Route()` 的 `IsMiddleware=false`、`Path` 已是匹配后的模板路径）。非 Huma 路由或 `metrics` 自身请求（`requestOperation` 已排除）自动无标签。
- **Activity 协议**：
  - `Task` 与 `Event` 增加 `Route string`（`json:"route,omitempty"`）；新增未导出事件类型 `eventRoute = "route"`。
  - `activity.ValidRoute(route)`：长度 ≤ 160，且匹配 `^[A-Z]{3,8} /[A-Za-z0-9/_.:*{}~-]*$`（不含 `?`、`#`、`%`、连续空格、控制字符）。
  - `activity.Route(ctx, route)`：仅当存在活动 span、未结束、标签合法且与已存值不同时，写入 `span.route`（`atomic.Pointer[string]`）并投递 `route` 事件；不开启新阶段。若在录制且已开始执行，额外写 `trace.Log(ctx, constant.RuntimeTraceRoute, taskID+"|"+route)`。
  - `feed.apply` 在 `eventRoute` 时更新活动表 `Task.Route`，使中途加入的观众在快照里立即看到路由；`eventEnd` 删除活动表项的行为不变。
  - `RuntimeTraceSegment` DTO 增加 `Route`；`trace_replay.go` 解析 `RuntimeTraceRoute` 日志时校验 taskID 与当前区间一致且 `ValidRoute` 通过，再写入 `s.Route`；新任务开始或结束时清空 `Route`。运行 `make api-gen` 同步 `types.gen.ts`。
- **前端解码与展示**：
  - `Lane`、`Step` 增加可选 `route`；`decodeActivity` 对快照任务与 `route` 事件用同一严格正则与长度校验（非法帧按协议损坏丢弃并触发重连，与现有策略一致）。`route` 事件只更新 `lane.route`，不改动 `steps`。
  - `ActivityList` 优先显示 `row.route ?? row.lastTask?.route`，无路由的后台子任务（SSE 流、消息持久化、审计、定时任务）或非 Huma 回退仍显示 `t("activity.op." + op)`；去掉 `slice(9)` 前缀裁剪。Tooltip 在有 `route` 时同时给出完整路由与类别/操作名。
  - `ActivityInspector` 当前有 `route` 时展示完整路由（容器可换行 `break-all`）+ 阶段；无 `route` 时保持原有 `step.op` 逻辑，未标注区间不误套最近任务的操作。
  - 行网格列宽从 `4rem + 7rem` 收紧为 `3.25rem + 5.75rem`，右侧列表列宽调为 `clamp(23rem,36%,30rem)`，给接口路径让出主显示宽度，截断统一走 `TruncatedText` Tooltip 兜底。
  - `activity.op` 表头文案改为「接口 / 操作」；删除失去引用的 `activity.expand`、`activity.idle`、`activity.empty` 三语文案（`web_api/cli_api/api` 作为无路由回退保留）。

## 5. 布局与视觉设计计划

- **色彩与字体**：不引入新色板/字体，沿用语义 token（`--background`、`--card`、`--border`、`--primary-ink`、`--positive`、`--warning`）与 Maple Mono 等宽字体；字号 ≥ 11px（行内 12px `text-xs`、表头/坐标 11px）。
- **纵向填充契约**：
  - 桌面布局主滚动容器在 `lg+` 下高为 `100dvh`、上下内边距共 `5rem`（`lg:p-10`），与概览页一致：`Player` 根设 `xl:h-[calc(100dvh-5rem)] xl:min-h-[40rem]`，窄于 `lg` 保持自然流式高度、手机行高 `min-h-11`。
  - 根 `header`、卡片上下状态/图例条、底部游标条（仅暂停/回放时）、`ActivityInspector`、底部说明行全部 `shrink-0`；主 `Card` 改为 `min-h-0 flex-1`，中间轨道网格容器为 `min-h-0 flex-1 grid-rows-[minmax(0,1fr)]`。
  - `ActivityList` 改为 `flex min-h-0 flex-col`，表头 `h-9 shrink-0`，行容器 `grid min-h-0 flex-1 grid-rows-[repeat(12,minmax(0,1fr))]`，行按钮不再设固定桌面高度（`min-h-11 lg:min-h-0`）。
  - `ActivityTimeline` 根加 `min-h-0`、画布外层 `relative min-h-0 flex-1`；两侧表头同为 `h-9`，画布 `PAGE_ROWS` 等分绘制与列表 12 个等比网格轨道逐像素对齐。
- **空图常驻**：删除 `rows.length > 0 ? … : 文字占位` 三元分支，始终渲染轨道网格与列表。0 任务时 Canvas 画网格与时间刻度、右侧显示 12 条空轨道分隔线，顶部状态徽标继续表达连接/运行状态，底部 `显示 0/0`；任务到来/结束只在原轨道里增减内容，不再发生“图表 ↔ 正在监听文字块”跳变。
- **全屏移除**：删除 `Maximize/Minimize` 图标、`full` state、`fullscreenchange` 监听、全屏按钮与根节点 `fullscreen:*` 类名。
- **Liquid Glass / shadcn 边界**：按 `liquid-glass` skill 的版式原则「面板与时间线用普通平面元素，玻璃只作用于控件」和仓库 `shadcn` 覆盖规则（禁止 `shadcn add` 与第三方 registry），复用现有已 vendor 的 `Card`、`Button`、`SegmentedChoice`、`Tabs` 及其 `data-slot` 动效语法层；不给时间线或面板套 `GlassCard`，不新写 shader/backdrop-filter。无纯文字加载态，保留轨道网格/时间刻度/骨架反馈。

## 6. 验收标准与测试计划

1. **后端单测 / E2E（TDD）**：
   - `ValidRoute` 正反例（拒绝查询串、空格、控制字符、小写方法、超长字符串）。
   - `activity.Route` 产生 `route` 事件、不改阶段、更新快照 `Task.Route`、结束后忽略、重复同值去重。
   - 经 `api.NewHumaAPI` + `TraceMiddleware` 的真实 Fiber 请求（带 `?token=supersecret` 与路径参数 `12345`）产出 `GET /api/web/v1/session/:id` 模板标签，序列化结果不包含 `supersecret` 与 `12345`；监控自身路由不产生事件。
   - 录制回放带 `Route` 且拒绝注入的 `private-data` 路由日志；`go test -race` 通过。
2. **前端单测（Vitest）**：
   - 解码快照与增量 `route` 字段，`route` 事件不新增 `steps`；拒绝带 `?`、非法字符、超长的 `route` 帧；`traceRecording` 透传片段 `route`。
   - `ActivityList` / `ActivityInspector` 组件渲染测试验证优先显示具体路由、后台任务回退类别。
3. **Chrome E2E（`test/e2e/runtime_activity/web.cjs` 扩展）**：
   - 管理员实时模式 mock NDJSON 流：0 事件时 Canvas 与右侧列表可见且无“正在监听”替换文案；推入 `web_api` + `route` 帧后行内出现 `GET /api/web/v1/session/list`；全屏按钮数量为 0。
   - 1440×900、1920×1080 桌面下 Canvas 高度随剩余空间增长且底部贴近主滚动区底部（不留大片空白、不出现卡片内部裁切/垂直溢出）；1360/768/390/320 无横向溢出；双主题与演示数据隔离保持通过。
4. **静态门禁**：`make api-check`、`npm run lint`、`npm run format:check`、`npm run typecheck`、`npm test`（清除本机宿主泄漏的 `NEXT_PUBLIC_API_BASE_URL` 后运行）、`next build --webpack`（配置字体代理）、相关 Go lint / 测试。
