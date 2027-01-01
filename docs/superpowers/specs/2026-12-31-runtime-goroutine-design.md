# Runtime 的 Goroutine 活动

## 入口与读图方式

`/web/monitor/` 默认展示概览，原有 KPI、趋势、时间范围和自动刷新保持原口径。管理员从同级「Goroutine 活动」进入，也可以直达 `/web/monitor/?tab=goroutine`。获准查看监控的演示账号只能使用页面内明确标记的模拟数据，可切换正常、上游变慢和异步积压三个场景。

| 视角 | 每行含义 | 适用问题 |
| --- | --- | --- |
| 任务实况 | T 编号标识一段已埋点的工作，显示墙钟耗时 | 请求在等上游、回传数据还是排队写入？ |
| Goroutine 回放 | g 编号标识一次录制内的真实 Go 协程 | 执行、就绪、等待和系统调用分别占了多久？池内同一条 G 先后做了哪些工作？ |
| 概览 | 每个 Pod 的汇总趋势 | 哪个实例的协程总量持续升高？ |

以流式请求为例，入口进入候选端点尝试，再等待上游响应头。成功交接后，在实际响应回调所在的协程标记流式任务。首个有效增量和成功写入分别驱动阶段切换与脉冲。提交到 Pond 时创建排队中的子任务，由执行闭包上报开始和结束，拒绝提交也有独立终态。响应结束后，存储与审计可能仍在进行。定时任务从成功获取锁后开始计时。

只在明确交接处连接父子任务。父任务结束不会关闭子任务。实况中的持续时间包含等待，不能用来推算 CPU 占用。先前已经开始且没有观测到起点的工作不会被虚构成新请求。没有业务标记的协程仍可在录制中查看调度状态。

## 接口

三个路径共用 `/api/web/v1/metrics` 前缀。

| 方法与路径 | 触发时机 | 返回内容 |
| --- | --- | --- |
| `GET /runtime?range=1h&since=0` | 概览可见 | 现有跨 Pod 汇总与增量游标 |
| `GET /runtime/activity/stream` | 管理员打开活动页 | 承接长连接的进程通过 SSE 发送任务消息 |
| `POST /runtime/trace/capture` | 管理员主动录制 | 录制完成后返回单个 JSON 响应 |

新增接口使用 Web JWT 和管理员权限校验，返回 `Cache-Control: no-store`。沿用业务错误信封与 X-Trace-Id。业务成功字段直接位于响应顶层。监控路径本身不产生业务任务。API 的 `op` 与 `phase` 标签只允许固定枚举；`route` 路由标签只允许 `METHOD /静态路由模板`（长度 ≤ 160，字符白名单不含 `?`、`#`、`%` 或空白）。任何标签都不传请求参数实际值、原始 URL、查询串、密钥、用户信息、SQL、堆栈和原始追踪文件。

### 任务实况

握手成功后立即刷出响应头，使用 `text/event-stream` 和 `X-Accel-Buffering: no`。每条 SSE 消息的 `data` 字段包含一个 JSON 对象，以空行结束并立即刷新。网络读块可以跨越消息边界。下例展示请求 T7 将流式回调交给 T8，T8 又把写入交给 T9。

```text
data: {"type":"snapshot","seq":0,"pod":"api-01","bootId":"05b06d6c-bf33-4a65-9f09-1d02a26318ac","atMs":12000,"sampleRate":1,"dropped":0,"tasks":[{"taskId":"T7","op":"responses","phase":"waiting_headers","startedMs":11840,"phaseMs":11865,"attempt":1}]}

data: {"type":"batch","seq":1,"atMs":12100,"dropped":0,"events":[{"type":"start","taskId":"T8","parentTaskId":"T7","op":"sse","phase":"queued","atMs":12025},{"type":"end","taskId":"T7","outcome":"handed_off","atMs":12026},{"type":"phase","taskId":"T8","phase":"waiting_first_chunk","atMs":12028}]}

data: {"type":"batch","seq":2,"atMs":12200,"dropped":0,"events":[{"type":"phase","taskId":"T8","phase":"streaming","atMs":12121},{"type":"pulse","taskId":"T8","atMs":12153},{"type":"start","taskId":"T9","parentTaskId":"T8","op":"message_store","phase":"queued","atMs":12186},{"type":"end","taskId":"T8","outcome":"ok","atMs":12187}]}

data: {"type":"batch","seq":3,"atMs":12300,"dropped":0,"events":[{"type":"phase","taskId":"T9","phase":"processing","atMs":12210},{"type":"end","taskId":"T9","outcome":"ok","atMs":12256}]}

data: {"type":"heartbeat","seq":4,"atMs":12400,"dropped":0}

```

Web 端通过 `fetchWithAuth` 发起 GET 请求，携带 `Authorization` 和 `Accept: text/event-stream`，握手遇到登录过期时刷新令牌。重连后以新快照替换旧窗口。`seq` 只在本次连接内有效，服务端不发送 `id`，也不依赖 `Last-Event-ID`。

- `route` 是可选的接口路由标签：Huma 全局中间件在业务执行前把匹配到的路由模板通过 `activity.Route` 写入活动任务并发送 `type: "route"` 增量事件（快照任务与录制片段同样可带 `route` 字段）。该事件只更新标签，不开启新阶段，重复同值去重。没有 `route` 的后台子任务继续显示 `op` 对应的操作类别。
- `bootId` 区分进程重启。时间取相对进程内单调时钟的毫秒偏移。`seq` 在每条连接内从零连续递增，同一批按数组顺序应用。新连接只收到活动快照和后续增量，快照保留当前阶段和已知任务起点。
- `start` 建行，`phase` 更新阶段，`attempt` 标记候选端点序号，`pulse` 表示本时间桶内观察到输出。`end` 包含 `ok`、`error`、`canceled`、`rejected` 或 `handed_off`。最后一项表示完成任务交接。
- 无观众且未追踪时关闭采集。进程最多 8 位观众，活动表最多 1024 项，业务投递队列和每位观众的待发队列各限 2048 个定长或枚举字段组成的事件。单个慢读者只使自己的增量失效。源队列丢失事件时清空不可信活动，避免遗漏终态使任务永久延伸。
- 每 100 ms 合批，最后一条任务移出 60 秒窗口前继续推进播放边界。无活动后每 5 秒保活。当前不做主动抽样。出现序号缺口、`dropped` 增加或 15 秒无帧时停止推进，按 1、2、4 秒退避重连，上限 15 秒。新快照替换旧窗口，换进程后提示。切换页面或浏览器隐藏时释放连接，暂停只冻结显示。
- 播放器限制每帧 1 MiB，任务窗口最长 60 秒，最多保留 2048 行，每行最多 256 个阶段和 256 个脉冲。高并发时优先展示等待、活动任务及选中链路，按页查看其余轨道。

### 限时录制

```json
{"durationMs":3000,"expectedBootId":"05b06d6c-bf33-4a65-9f09-1d02a26318ac","requestId":"c2ee6198-b31d-4921-ac08-7a8d4c9b36cf"}
```

`durationMs` 默认 3000，范围 1000 至 5000。`expectedBootId` 来自实况快照，`requestId` 为每次点击生成的 UUID。请求经负载均衡到达其他进程时，返回 10003 并拒绝启动录制。重复请求返回 10004，冷却或订阅超限返回 10005，参数错误返回 10006，其他录制占用追踪器时返回 10009。客户端不因网络超时重放 POST。

```json
{"pod":"api-01","bootId":"05b06d6c-bf33-4a65-9f09-1d02a26318ac","captureId":"b49e4796-1bbb-4c3b-ba2c-c3d49a5f076a","durationUs":3000000,"truncated":false,"segments":[{"goId":"4853","startUs":420,"endUs":510,"state":"running","op":"responses","taskId":"T7"},{"goId":"4853","startUs":510,"endUs":20000,"state":"waiting","reason":"network","op":"responses","taskId":"T7"}]}
```

- 进程内互斥，结束后冷却 30 秒，按管理员和请求 ID 去重 5 分钟。JWT 到期或实例排空时取消。浏览器取消等待后，服务端可能仍需完成已启动的限时录制。
- 使用 Go 1.26.12 的 `runtime/trace`，解析器为 `golang.org/x/exp/trace` 的 `3dfff04db8fa` 版本。按状态转换的目标 G 重建区间。只有任务实际执行者写入开始与结束标记，提交者不能替池中的工作协程标注。录制开始前已进入任务的 G 可能缺少业务标记。
- `goId` 使用字符串。区间按 G 和起点排序，相对录制起点使用微秒，左闭右开。状态为 `running`、`runnable`、`waiting`、`syscall` 或 `unknown`，等待原因仅输出白名单类别。原始数据仅存在内存中，最多 8 MiB。按 2 MiB 预算返回最多 8192 个片段，优先保留业务标注。触顶时显示截断提示，若首个分代不完整，可能没有可确认的片段。

## 组件与交互

`RuntimeActivityPanel` 负责实况、录制与回放切换。桌面端（`xl+`）主卡片锁定在主滚动容器可用视口高度内，时间线与右侧 12 行列表按同一剩余高度均分轨道、逐行对齐；窄屏自然纵向排布并保留最小行高。没有可见任务时始终保留空画布网格与空轨道列表，不替换成「正在监听」文字块；界面不提供全屏切换。行内操作优先显示 `route`（截断时悬停显示完整路由与类别），详情同步展示完整路由。`useRuntimeActivity` 管理连接、退避与页面可见性。`ActivityTimeline` 以 Canvas 绘制轨道，按单调时间定位，右端固定为已确认的播放时刻。React 列表和详情使用同一游标，不提前显示未来结果。点击、键盘和触屏均可选择任务，暂停查看关联和耗时。回放初始定位在最近一个有业务标记的片段内，可拖动、重新播放和调整倍速。

两套主题复用现有 Tab、卡片、字体和语义色。Anthropic 使用暖色纸面和赤陶色选中链，Moonshot 使用深色卡片与高亮细线。处理为短条，等待为细线，流输出为刻线，排队为斜纹，交接为虚线。遵循项目的动效等级和系统减弱动态偏好。

## 验证与范围

- `make lint`、`make test`、`make web-lint` 覆盖静态检查、接口类型同步和回归。运行 `go test -race -count=1 ./test/unit/activity ./test/unit/metrics ./test/e2e/metrics` 检查并发订阅、业务关联、真实录制和 HTTP 鉴权。
- 构建出 `web/out` 后，在可用 Chrome 和 Playwright 的环境运行 `node --test test/e2e/runtime_activity/web.cjs`，检查双主题、演示数据隔离及概览切换。
- 当前提供单进程任务实况和限时调度回放。跨实例点选需要额外的同实例路由或内部中继。持续逐 G 追踪需要单独压测。上线评估应比较关闭、单观众、多观众与录制时的 CPU、内存分配、请求 P99 和首段延迟。
