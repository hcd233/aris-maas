# Aris MaaS

[English](README.md) | **简体中文**

Aris 是面向个人的 **MaaS 模型聚合网关**。用一个网关地址和模型别名调用不同供应商的模型，在 Web 控制台审计用量、整理对话并导出训练数据。

换设备继续工作时，可以用 **Memory** 查阅自己发布的项目资料，也可以用 **Agent Connector** 从浏览器接着操作原电脑上的 Codex 或 Pi 会话。给常用工具安装 **Aris Skill** 后，Agent 还能按需查阅记忆、诊断 CLI。三项能力可以独立使用。

## 核心能力

- **模型聚合与统一入口**：Endpoint/Model 两级配置（用户级多租户，普通用户管理自己的端点与模型，admin 可按用户过滤与代建），模型别名屏蔽上游差异，一个别名可关联多个 Endpoint；同时提供 OpenAI Chat Completions、OpenAI Responses、Anthropic Messages 兼容入口，并支持 OpenAI 与 Anthropic 之间的跨协议转换（含 SSE 流式事件）。[Google Interactions](docs/google/gateway.md) 使用单独的原生转发入口，不参与协议互转。
- **数据沉淀与治理**：模型交互聚合为 Session，Message/Tool 以协议无关结构存储并按 checksum 内容寻址去重；支持评分、分享链接、会话筛选与 ShareGPT NDJSON 流式导出（含图片内联），为私有模型 SFT 沉淀数据资产。
- **审计与运行监控**：每次调用记录 Token 四类用量、首 Token 延迟、流式时长、上游状态码和 Trace ID；提供趋势/成功率/吞吐/用量统计、Cron 审计，以及跨 Pod 的 QPS、CPU、内存、协程和网络收发监控。
- **订阅账号 OAuth 接入（Claude Code / Codex）**：订阅账号以独立的端点类型（`oauth_anthropic` / `oauth_openai`）经官方 OAuth 授权接入。access token 自动刷新（请求路径 3 分钟提前量 + 维护 Cron），凭据以 AES-256-GCM 密文存储；熔断键使用端点级稳定身份，token 轮换不会重置熔断状态。模型别名像普通端点一样绑定——调度、fallback、审计、计价与数据治理零改动复用；订阅窗口用量（Claude 5h/7d、Codex primary/secondary）由 Cron 探测并在管理端展示。
- **客户端配置导出**：`aris model export` 从服务端启用模型列表生成 OpenCode、Claude Code、Codex、Pi、DSH、Qoder、MiniMax Code 的接入配置，幂等 patch、`.bak` 备份、原子替换、凭证文件 `0600`。
- **官方 Skill**：`aris skill install` 将 [aris-memory](internal/client/skills/catalog/aris-memory/SKILL.md) 和 [aris-cli](internal/client/skills/catalog/aris-cli/SKILL.md) 安装到 Codex、Claude Code、Pi 等 12 种工具。前者按项目查资料，后者检查版本、连接、配置发现和本机 Agent 状态。两者都只读，安装不需要 API Key。
- **项目记忆（Memory）**：通过 Web 或 CLI 发布项目知识、任务进度和工程经验，个人偏好跨项目共用。换设备后先看目录，再按 ID 和版本读取所需正文。网关不会把会话自动写成记忆，也不会把记忆自动注入模型请求。
- **本机连接（Agent Connector）**：从控制台选择在线设备、工作目录和原生会话，在本机 Codex 或 Pi 中新建、续聊、改名或归档。按工具上报的能力选择模型和推理强度，实时查看回复和工具调用。关页不中断任务，重连后可补读。
- **安全与治理**：GitHub/Google OAuth2 登录 + JWT 管理鉴权，Proxy API Key 调用鉴权，`pending`/`demo`/`user`/`admin` 四级权限与用户审核（demo 演示账户：模块白名单 + 会话白名单/全量脱敏双视角 + 一键登录 + 访问审计），Aho-Corasick 触发词拦截，Redis 令牌桶请求限流与 Token 用量限流。

## 同类项目横向对比

**2026-12-28 核对**：以 [New API v1.0.0-rc.53](https://github.com/QuantumNous/new-api/tree/v1.0.0-rc.53)（Go / React，AGPLv3 及第 7 条附加条款）、[LiteLLM v1.115.1](https://github.com/BerriAI/litellm/tree/v1.115.1)（Python / React，MIT 及企业授权）、[OmniRoute v3.8.56](https://github.com/cheaper-inference/OmniRoute/tree/v3.8.56)（TypeScript / SQLite，MIT）和 [Sub2API v0.2.33](https://github.com/Wei-Shaw/sub2api/tree/v0.2.33)（Go / Vue，LGPLv3）为版本基线。另参考各项目持续更新的官方文档和独立 Skill 仓库。以下是文档与源码对照，不是实机横评。

选择时，先区分三种需求：

- **整理训练数据**：Aris 按会话评分并导出 ShareGPT。LiteLLM Lens 从调用轨迹整理评测样本，OmniRoute 可以导出带正文的调用日志。三者导出的数据单位不同。
- **控制费用**：New API 和 Sub2API 管理配额与订阅，LiteLLM 可设置多级预算，OmniRoute 可按 Key 设置消费上限。Aris 记录估算费用，限流不等于按金额停用。
- **跨设备继续工作**：取回项目资料看记忆的归属与检索方式；继续原电脑上的对话则要看能否选择在线设备和已有会话。安装 Skill 本身不授予远程访问权。

标记：✅ 覆盖该项 · ◐ 只覆盖部分流程或适用范围有限 · — 在所列版本和官方资料中未找到对应入口，不代表所有版本均不支持。编号见下方[说明](#说明)。

| 维度 | Aris | new-api | LiteLLM | OmniRoute | sub2api |
| --- | --- | --- | --- | --- | --- |
| **协议入口覆盖** [1] | ◐ | ✅ | ✅ | ✅ | ✅ |
| **跨协议转换** [2] | ✅ | ✅ | ✅ | ✅ | ◐ |
| **上游渠道类型（API Key / 订阅 OAuth）** [3] | ✅ | ◐ | ✅ | ✅ | ✅ |
| **模型别名与多端点绑定** [4] | ✅ | ✅ | ✅ | ✅ | ◐ |
| **路由与调度** [5] | ✅ | ✅ | ✅ | ✅ | ✅ |
| **熔断 / 隔离 / 降级** [6] | ✅ | ◐ | ◐ | ✅ | ◐ |
| **多租户与权限** [7] | ✅ | ✅ | ✅ | ◐ | ✅ |
| **认证与登录** [8] | ✅ | ✅ | ✅ | ✅ | ✅ |
| **限流与并发控制** [9] | ✅ | ✅ | ✅ | ✅ | ✅ |
| **用量计量与配额强控** [10] | ◐ | ✅ | ✅ | ✅ | ✅ |
| **调用审计与用量统计** [11] | ✅ | ✅ | ✅ | ✅ | ✅ |
| **对话正文落库** [12] | ✅ | — | ◐ | ◐ | — |
| **对话数据集导出（ShareGPT/SFT）** [13] | ✅ | — | ◐ | — | — |
| **内容安全与脱敏** [14] | ✅ | ✅ | ✅ | ✅ | ◐ |
| **可观测性与运行时监控** [15] | ✅ | ◐ | ✅ | ◐ | ◐ |
| **Token 压缩** [16] | ✅ | — | ◐ | ✅ | — |
| **MCP / A2A** [17] | — | — | ✅ | ✅ | ◐ |
| **部署与水平扩展** [18] | ✅ | ✅ | ✅ | ✅ | ✅ |
| **扩展机制** [19] | ◐ | ✅ | ✅ | ✅ | ✅ |
| **官方 Skill 安装与版本分发** [20] | ✅ 离线包 / Release | ◐ 官方仓库 | ✅ Skills Hub | ◐ 技能目录 | ◐ 管理技能 |
| **跨设备项目记忆与个人偏好** [21] | ✅ 项目 / 账号 | — | ◐ 用户 / 团队 | ◐ API Key | — |
| **在线设备的原生会话连接** [22] | ✅ 设备与会话 | — | ◐ SDK 会话 | ◐ 主机 CLI | — |

### 说明

**1 · 协议入口覆盖** — Aris 提供 Chat、Responses、Messages、Decisions 和 Google Interactions。此项也考察独立的媒体生成等接口。New API、LiteLLM 和 OmniRoute 覆盖多类媒体接口；[Sub2API 路由](https://github.com/Wei-Shaw/sub2api/blob/v0.2.33/backend/internal/server/routes/gateway.go)还包括图片生成、编辑和异步任务。

**2 · 跨协议转换** — Aris 在 Chat、Responses 和 Messages 间提供 3 条原生、6 条转换路径，支持 SSE；Google 单独转发。New API 使用 RelayKit，LiteLLM 和 OmniRoute 按目标提供商转换。Sub2API 的转换取决于所选平台和请求入口。

**3 · 上游渠道类型** — Aris 将 Claude Code 和 Codex 订阅作为独立端点类型。New API 的 [Codex 适配器](https://github.com/QuantumNous/new-api/blob/v1.0.0-rc.53/relay/channel/codex/adaptor.go)支持订阅凭据，但不直接接收 Chat Completions 或 Messages。[LiteLLM](https://docs.litellm.ai/docs/subscriptions)、OmniRoute 和 Sub2API 均有订阅接入路径。登录控制台的 OAuth 不计入此项。

**4 · 模型别名与多端点绑定** — Aris 的一个别名可绑定多个带优先级和权重的端点。New API 通过渠道映射，LiteLLM 通过模型组，OmniRoute 通过组合路由；Sub2API 的 [Composite Groups](https://github.com/Wei-Shaw/sub2api/blob/v0.2.33/docs/COMPOSITE_GROUPS.md) 先确定平台，再选择账号。

**5 · 路由与调度** — Aris 按租户与优先级筛选，结合加权洗牌、订阅额度和缓存亲和排序。New API 支持权重及渠道亲和；[LiteLLM Router](https://docs.litellm.ai/docs/routing) 在部署间负载均衡；OmniRoute 支持组合策略；Sub2API 支持粘性会话。

**6 · 熔断 / 隔离 / 降级** — Aris 的 `Guard` 组合三态熔断、并发隔离和跨端点回退，流式请求在读取响应体期间仍占用并发槽。New API 有[渠道探测和自动停用](https://github.com/QuantumNous/new-api/blob/v1.0.0-rc.53/controller/channel-test.go)，LiteLLM 有冷却和回退，Sub2API 有[账号冷却及有限次切换](https://github.com/Wei-Shaw/sub2api/blob/v0.2.33/deploy/config.example.yaml)。OmniRoute 支持按提供商熔断、按连接冷却和按模型隔离。

**7 · 多租户与权限** — Aris 按账号隔离自有端点、记忆和设备。New API 与 Sub2API 按用户和分组授权；LiteLLM 区分组织、团队、用户和虚拟 Key。OmniRoute 的 [Team](https://github.com/cheaper-inference/OmniRoute/blob/v3.8.56/docs/guides/TEAM_COST_CENTERS.md) 汇总费用，Key 分组管理模型访问，两者不能直接推定为独立用户工作区。

**8 · 认证与登录** — Aris 使用 GitHub / Google OAuth2 和 JWT。New API 支持 OIDC、通行密钥和双因素认证；LiteLLM 支持 SSO；OmniRoute 区分[控制台会话、管理令牌和推理 Key](https://github.com/cheaper-inference/OmniRoute/blob/v3.8.56/docs/guides/MANAGEMENT-AUTH.md)；Sub2API 提供[双因素和通行密钥登录](https://github.com/Wei-Shaw/sub2api/blob/v0.2.33/backend/internal/server/routes/auth.go)。

**9 · 限流与并发控制** — Aris 按 IP / Key 限制请求，另有上游并发保护；[Token 默认阈值](internal/common/constant/ratelimit.go)为每分钟一亿，实际通常不构成限制。New API 支持模型请求限流，LiteLLM 和 OmniRoute 支持请求与 Token 限制，Sub2API 另有用户和账号并发上限。

**10 · 用量计量与配额强控** — Aris 按调用时的模型定价估算成本，不按余额拦截。New API 和 Sub2API 以额度或订阅结算。[LiteLLM 预算](https://docs.litellm.ai/docs/proxy/proxy_budget)可覆盖代理、团队和 Key；[OmniRoute](https://github.com/cheaper-inference/OmniRoute/blob/v3.8.56/docs/guides/USAGE_QUOTA_GUIDE.md) 区分告警阈值与超限返回 429 的硬限制。预算拦截不保证并发请求零超支。

**11 · 调用审计与用量统计** — Aris 逐次记录 Token、首 Token 延迟、流式时长、上游状态、Trace ID 和估算费用。其他项目也有请求级数据，见 [New API 用量日志](https://docs.newapi.ai/en/docs/guide/console/usage-log)、[LiteLLM 成本追踪](https://docs.litellm.ai/docs/proxy/cost_tracking)、[OmniRoute 用量记录](https://github.com/cheaper-inference/OmniRoute/blob/v3.8.56/docs/guides/USAGE_QUOTA_GUIDE.md)和 [Sub2API 的 UsageLog](https://github.com/Wei-Shaw/sub2api/blob/v0.2.33/backend/ent/schema/usage_log.go)。

**12 · 对话正文落库** — 此项看能否按完整对话回读。Aris 按 Session 聚合消息与工具调用，触发 `omit` 或使用 Playground 时不入库。LiteLLM 可[开启请求与响应日志](https://docs.litellm.ai/docs/proxy/ui_logs)，OmniRoute 的[调用日志](https://github.com/cheaper-inference/OmniRoute/blob/v3.8.56/docs/frameworks/LOG-EXPORT.md)可附带正文。New API 用量日志和 Sub2API 提示审计事件不能证明会保存完整对话。

**13 · 对话数据集导出** — Aris 支持按评分、模型和时间筛选，一行一个会话导出 ShareGPT NDJSON，保留工具调用和内联图片。[LiteLLM Lens](https://docs.litellm.ai/docs/proxy/lens/datasets) 从轨迹创建评测集。通用日志外发不计为训练集导出。

**14 · 内容安全与脱敏** — Aris 用触发词执行 `deny`、`omit`、`capture`，并限制 Demo 可见内容。New API 提供[请求脱敏和审核](https://docs.newapi.ai/en/docs/guide/feature-guide/admin/request-processing)；[LiteLLM](https://docs.litellm.ai/docs/proxy/guardrails/quick_start) 和 [OmniRoute](https://github.com/cheaper-inference/OmniRoute/blob/v3.8.56/docs/security/GUARDRAILS.md) 支持个人信息保护与提示注入检查。Sub2API 有[内容审核和提示审计](https://github.com/Wei-Shaw/sub2api/blob/v0.2.33/backend/internal/server/routes/admin.go)，未据此推定具备通用正文脱敏。

**15 · 可观测性与运行时监控** — Aris 提供跨 Pod 运行指标和 Prometheus，LiteLLM 提供 [Prometheus 指标](https://docs.litellm.ai/docs/proxy/prometheus)。另三者的依据分别是 New API 性能统计、[OmniRoute 监控与审计](https://github.com/cheaper-inference/OmniRoute/blob/v3.8.56/docs/architecture/MONITORING_SECTIONS.md)及 Sub2API 运维看板；不能仅凭管理页推定指标采集范围相同。

**16 · Token 压缩** — Aris 在转发前压缩工具输出。OmniRoute 支持[多种压缩引擎与组合](https://github.com/cheaper-inference/OmniRoute/blob/v3.8.56/docs/compression/COMPRESSION_ENGINES.md)；LiteLLM 提供 [SDK 提示压缩函数](https://docs.litellm.ai/docs/completion/prompt_compression)。图片缩放、HTTP 压缩和提示缓存不计入。

**17 · MCP / A2A** — LiteLLM 提供 MCP 与 [A2A 网关](https://docs.litellm.ai/docs/a2a)；[OmniRoute](https://github.com/cheaper-inference/OmniRoute/blob/v3.8.56/docs/frameworks/AGENT_PROTOCOLS_GUIDE.md) 同时提供两种协议。Sub2API 提供默认关闭、需 OAuth 授权的[平台管理 MCP](https://github.com/Wei-Shaw/sub2api/blob/v0.2.33/docs/mcp.md)。普通插件或 Aris 的设备轮询协议均不算 MCP / A2A。

**18 · 部署与水平扩展** — Aris 通过 PostgreSQL 与 Redis 共享状态。New API 多节点共用主库与认证密钥；[LiteLLM](https://docs.litellm.ai/docs/proxy/deploy) 提供 Helm 与自动扩缩指引；[OmniRoute](https://github.com/cheaper-inference/OmniRoute/blob/v3.8.56/docs/architecture/cluster-decisions.md) 有多副本方案，共享向量状态需要额外配置。Sub2API 的[部署配置](https://github.com/Wei-Shaw/sub2api/blob/v0.2.33/deploy/config.example.yaml)要求对驻留单机内存的临时媒体保持请求亲和。

**19 · 扩展机制** — Aris 通过 models.dev 导入和 Fx 装配扩展，Skill 位于客户端。New API 支持 JavaScript 插件，LiteLLM 支持[自定义回调](https://docs.litellm.ai/docs/observability/custom_callback)，OmniRoute 提供插件市场，Sub2API 提供[版本化插件清单](https://github.com/Wei-Shaw/sub2api/blob/v0.2.33/docs/PLUGIN_DEVELOPMENT.md)。

**20 · 官方 Skill 安装与版本分发** — 此项看外部工具能否安装官方 `SKILL.md`，以及是否有面向用户的版本分发机制。只提供源码或目录计为部分支持。Aris 可离线安装或按 Release 校验下载；LiteLLM 的 [Skills Hub](https://docs.litellm.ai/docs/skills_gateway) 支持安装和[版本管理](https://docs.litellm.ai/docs/skills_gateway/api)。New API 用 `npx skills add` 安装[官方技能](https://github.com/QuantumNous/skills)；OmniRoute 提供 [Agent Skills 目录](https://github.com/cheaper-inference/OmniRoute/blob/v3.8.56/docs/frameworks/AGENT-SKILLS.md)，与[网关内执行的 Skills](https://github.com/cheaper-inference/OmniRoute/blob/v3.8.56/docs/frameworks/SKILLS.md)不同；Sub2API 随源码提供 [sub2api-admin](https://github.com/Wei-Shaw/sub2api/blob/v0.2.33/skills/sub2api-admin/SKILL.md)。

**21 · 跨设备项目记忆与个人偏好** — Aris 的 Web 和 CLI 共享按项目发布的知识、任务和经验，个人偏好跨项目通用。仅支持通用记忆、未见项目分区和账号偏好两者齐备的，计为部分支持。LiteLLM 支持[用户或团队记忆](https://docs.litellm.ai/docs/memory_management)和[个人偏好](https://docs.litellm.ai/docs/proxy/memory)；OmniRoute 的[持久记忆](https://github.com/cheaper-inference/OmniRoute/blob/v3.8.56/docs/frameworks/MEMORY.md)按 API Key 隔离，可提取和注入上下文。在 [New API](https://github.com/QuantumNous/new-api/blob/v1.0.0-rc.53/router/api-router.go) 和 [Sub2API](https://github.com/Wei-Shaw/sub2api/blob/v0.2.33/backend/internal/server/routes/user.go) 的账号路由中未找到对应的项目记忆入口。

**22 · 在线设备的原生会话连接** — 完整流程指从浏览器选择在线设备、发现已有原生会话、续聊并补读事件。Aris 用本机守护进程连接 Codex / Pi。[LiteLLM Harness](https://docs.litellm.ai/docs/harness/sessions) 可恢复由 SDK 管理的[沙箱会话](https://docs.litellm.ai/docs/harness/sandboxes)；[OmniRoute ACP](https://github.com/cheaper-inference/OmniRoute/blob/v3.8.56/docs/frameworks/ACP.md) 可启动服务主机上的 CLI，[Remote Mode](https://github.com/cheaper-inference/OmniRoute/blob/v3.8.56/docs/guides/REMOTE-MODE.md) 则是本地 CLI 访问远端网关。二者都只计部分能力。[New API 的 Codex 配置](https://docs.newapi.ai/en/docs/apps/codex-cli)和 Sub2API 的粘性路由不等于设备会话接管。

## 系统架构

以下 16 张图分为五组。查看 Agent 相关流程时，可从 02 的身份认证、06 的数据归属、13 的在线交互和 15 的 Skill 分发读起。

| 视角 | 图号 | 关注问题 |
| --- | --- | --- |
| 系统与接入 | 01–02 | Web、CLI、本机守护进程和模型客户端分别如何接入 |
| 代理与上游 | 03–05 | 调用如何转发，端点如何调度，订阅凭据如何维护 |
| 数据资产 | 06–08 | 如何区分项目记忆、原生会话与网关会话，哪些内容可导出 |
| 治理与观测 | 09–12 | 谁能读写记忆、操作设备，如何审计和维护服务 |
| 交付与生命周期 | 13–16 | 网页如何续读回复，CLI 和 Skill 如何发布，服务端如何下线 |

### 系统与接入

**01 · 系统总览**：后端按 DDD 分层，Fiber / Huma 将请求交给应用用例，领域层定义接口，基础设施层实现存储和上游访问。Fx 负责装配与生命周期。Skill 安装在本地，只有工具调用 `aris` 查询服务时才经过 CLI API。[Archify 图源](docs/diagrams/archify/01-system-overview.architecture.json)

```mermaid
flowchart TB
    Skills["aris-memory / aris-cli"] -->|调用只读命令| CLI["aris CLI"]
    CLI -->|API Key| API["Fiber / Huma"]
    Web["Web 控制台"] -->|JWT| API
    Clients["模型客户端"] -->|代理请求| API
    API --> Cases["应用用例与领域接口"]
    Cases --> Gateway["LLM 代理"] --> Upstream["上游模型"]
    Cases --> Records["网关会话 / Memory"] --> DB[(PostgreSQL)]
    Cases --> Connector["Agent Connector"] --> Bus[(Redis)]
    Local["本机 aris Agent"] -->|轮询与回传| API
    Local -->|本机执行| Tools["Codex / Pi"]
```

**02 · 接入分区与认证**：Web 公开路由与 JWT 路由分开注册。浏览器凭登录态管理本人的记忆和设备；CLI 使用 Bearer API Key，本机守护进程还要提供设备凭据。Proxy 按协议认证，Ops 提供探针、指标和安装脚本。[Archify 图源](docs/diagrams/archify/02-access-authentication.architecture.json)

```mermaid
flowchart LR
    Browser["Web"] -->|公开| Public["登录、刷新、分享"]
    Browser -->|JWT| User["Web API"]
    CLI["aris CLI"] -->|Bearer API Key| Key["CLI API"]
    Daemon["本机守护进程"] -->|API Key + X-Aris-Device| Device["设备校验"]
    User --> Memory["Memory"]
    Key --> Memory
    User --> Agent["Agent Connector"]
    Device --> Agent
```

### 代理与上游

**03 · LLM 代理主链**：API Key 鉴权 → 请求与 Token 双层限流 → 触发词 → 候选解析 → 跨协议转换 → Guard / 重试 / fallback → 上游。Chat、Responses 和 Messages 共支持 9 条转发路径（3 条原生、6 条转换），另有 Decision 原生转发。JSON / SSE 同步返回，会话与审计只在收尾移交异步任务。[交互 HTML](docs/diagrams/archify/aris-arch-03.html)

![LLM 代理转发核心链路](docs/diagrams/archify/aris-arch-03.gif)

**04 · 上游调度与容错**：别名按自有租户 → public 池 → 可选共享池解析，候选按 priority 分档、A-Res 加权、订阅账号额度重排与缓存感知亲和排序。Guard 使用脱敏的稳定 key：API Key 端点为 `BaseURL|sha256(APIKey)前8位`，订阅端点为 `BaseURL|oauth:{endpointID}`。同端点指数退避后再跨端点 fallback；SSE 租约覆盖整个 body，慢流持续占槽、断流计入熔断。[交互 HTML](docs/diagrams/archify/aris-arch-04.html)

![上游调度与容错](docs/diagrams/archify/aris-arch-04.gif)

**05 · 订阅 OAuth 生命周期**：Claude Code / Codex 通过 PKCE + 一次性 state 绑定，verifier 仅保存在服务端，端点与 AES-256-GCM 凭据同事务创建。请求路径提前 3 分钟刷新 access token，维护 Cron 主动刷新并按 30 分钟节流探测额度；授权、刷新、探测与模型请求可共用 `OAUTH_SUBSCRIPTION_PROXY`。token 轮换不改变熔断身份，额度快照可用于同优先级订阅端点的排序。[交互 HTML](docs/diagrams/archify/aris-arch-05.html)

![订阅账号 OAuth 凭据生命周期](docs/diagrams/archify/aris-arch-05.gif)

### 数据资产

**06 · 会话与内容模型**：网关 Session 按 `api_key_id` 确定归属，Message / Tool 按 checksum 去重，图片按 SHA-256 去重。续写合并保留会话 ID、评分和分享。Memory 只保存用户明确发布的内容；原生会话由本机工具维护。三者的 ID 和访问权限不能互换。[Archify 图源](docs/diagrams/archify/06-session-data-model.architecture.json)

```mermaid
flowchart TB
    Proxy["模型调用"] --> Session["网关 Session"] --> Export["评分、分享、ShareGPT 导出"]
    Publish["Web / CLI 确认发布"] --> Account["账号 Memory"]
    Account --> Project["按项目：知识、任务、经验"]
    Account --> Pref["跨项目：个人偏好"]
    Tool["本机 Codex / Pi"] --> Native["原生会话与归档"]
    Tool -->|守护进程回传| Replay["Redis 任务与限时回放"]
```

**07 · 异步持久化**：`MessageStoreTask`、`ModelCallAuditTask`、`DemoAccessAuditTask` 共用有界 `Pond storePool`，但不共用持久化路径。会话事务完成引用清洗、图片外置、引用锁定和 checksum 去重，提交后再合并前缀；审计按终局结果记录 4 维 token、2 段延迟、上游状态与估算费用。[交互 HTML](docs/diagrams/archify/aris-arch-07.html)

![异步任务与持久化数据流](docs/diagrams/archify/aris-arch-07.gif)

**08 · 图片与数据集**：客户端自带的 `aris-blob:` 引用先降级为文本，合法 base64 图片由服务端生成 ImageRef，并经 pending / uploaded 状态写入 DB 与 S3 兼容对象存储。详情读取与数据集导出共用 ImageReader；导出按 API Key 归属过滤，一会话一行 NDJSON，图片恢复为 base64，`X-Total-Sessions` 用于完整性校验。[交互 HTML](docs/diagrams/archify/aris-arch-08.html)

![图片外置与数据集导出数据流](docs/diagrams/archify/aris-arch-08.gif)

### 治理与观测

**09 · 权限、归属与 Demo**：`pending < demo < user < admin`。Demo 受模块白名单、会话白名单或全量脱敏限制，并记录访问审计。记忆与设备仅向 `user`、`admin` 开放，管理员也不能跨账号访问。Memory 在事务中复核身份、版本和配额；Agent 在领取任务和回传时复核授权。[Archify 图源](docs/diagrams/archify/09-access-governance.architecture.json)

```mermaid
flowchart LR
    Who{"账号角色"} -->|pending| Wait["等待审核"]
    Who -->|demo| Demo["白名单与脱敏"]
    Who -->|user / admin| Own["校验本人身份"]
    Own -->|账号归属| Memory["项目记忆与偏好"]
    Own -->|设备在线且清单有效| Agent["原生会话操作与回放"]
    Demo --> Block["不可访问记忆或设备"]
```

**10 · 触发词热更新**：DB 变更通过 `Publish(trigger:changed)`、`INCR(trigger:version)`、2 秒轮询和 5 分钟兜底驱动各 Pod 全量重建 Aho-Corasick。`deny` 返回协议原生拦截响应，`omit` 只跳过会话存储，`capture` 保存此前上下文且不请求上游；混合命中优先级为 deny > capture > omit。[交互 HTML](docs/diagrams/archify/aris-arch-10.html)

![触发词热更新](docs/diagrams/archify/aris-arch-10.gif)

**11 · 日志、审计与运行时指标**：三条事实链彼此独立——结构化日志经 `X-Trace-Id` 进入 CLS，模型调用经 Pond 写入 PostgreSQL 审计，Prometheus Registry 每 5 秒快照到 Redis。Monitor 当前展示 QPS / CPU / 内存 / 协程 / 网络，`/metrics` 则由 `promhttp.Handler` 直读本 Pod Registry。[交互 HTML](docs/diagrams/archify/aris-arch-11.html)

![日志、审计与运行时指标](docs/diagrams/archify/aris-arch-11.gif)

**12 · 后台任务**：`CronManager` 支持热重载与手动触发，Redis 锁协调跨 Pod 执行。注册表包含终态清理、软删清理、Think 提取、触发词命中回写、图片补传、OAuth 维护和模型健康探测。会话前缀合并在存储提交后执行；本机 Agent 主动轮询，不靠 Cron 派单。[Archify 图源](docs/diagrams/archify/12-cron-execution.workflow.json)

```mermaid
flowchart LR
    Admin["管理端"] -->|配置或触发| Cron["CronManager"]
    Cron -->|cron:reload| Peers["其他 Pod"]
    Cron --> Lock["Redis 锁"] --> Job["执行已启用的任务"] --> Audit["CronCallAudit"]
```

### 交付与生命周期

**13 · Web 前端运行时**：Next.js 静态导出控制台，`src/lib` 统一调用 API。记忆管理按 ID 和版本展开正文；连接页用 NDJSON 接收消息与工具事件。短断网后从最后已应用序号续读，重开页面从头回放；设备离线时停止读取，不会重发提问。Playground 使用 SSE，数据集导出使用 NDJSON。[Archify 图源](docs/diagrams/archify/13-web-frontend.architecture.json)

```mermaid
sequenceDiagram
    participant W as 连接页
    participant A as Aris API
    participant D as 本机守护进程
    participant T as Codex / Pi
    D->>A: 注册设备，上报工具与会话清单
    W->>A: 选择目标并提交任务
    D->>A: 主动轮询
    A-->>D: 在轮询响应中交付任务
    D->>T: 调用原生工具
    T-->>D: 回复与工具事件
    D->>A: 按序回传事件
    A-->>W: NDJSON 事件流
    W->>A: 在线续读，after 为已应用序号
    A-->>W: 只返回后续事件
```

**14 · 前端构建与内嵌交付**：`next build` 输出 `/web` 静态产物，`make web-build` 拷贝并逐文件 `gzip -9`，再由 `embed.FS` 随服务端二进制发布。`/web/*` 显式协商 gzip，静态资源未命中返回 404，页面路径回落 `index.html`；Maple Mono CN 字体由 Cloudflare R2 托管，不进入二进制。[交互 HTML](docs/diagrams/archify/aris-arch-14.html)

![前端构建与内嵌交付](docs/diagrams/archify/aris-arch-14.gif)

**15 · 部署与发布**：服务端构建将 Web 静态资源嵌入 Go 二进制，发布 linux/amd64 镜像到 GHCR。生产按 digest 滚动部署，检查 `/health` 与 `/web/`。版本标签还触发独立的客户端发布：四个平台的 CLI 和官方 Skill 包来自同一版本。[Archify 图源](docs/diagrams/archify/15-deploy-topology.architecture.json)

```mermaid
flowchart TB
    Server["服务端构建"] --> GHCR["GHCR 镜像"] -->|digest| K8s["Kubernetes 滚动发布"]
    Catalog["官方 SKILL.md 目录"] --> CLI["四平台 aris CLI"]
    Catalog --> Pack["aris-skills.tar.gz + SHA-256"]
    CLI -->|默认离线安装| Install["aris skill install"]
    Pack -->|指定版本并校验| Install
    Install --> Target["项目、用户或自定义目录"]
```

**16 · 优雅退出**：Pod 的 480 秒宽限期含 10 秒 `preStop`。收到 SIGTERM 后，服务端拒绝新业务请求、停止 Cron、排空在途请求，再关闭 HTTP 和协程池；Fx 总时限为 450 秒。这个流程不负责停止用户设备上的守护进程；`aris agent restart` 等当前任务结束，`aris agent stop` 则中断任务。[Archify 图源](docs/diagrams/archify/16-graceful-shutdown.workflow.json)

```mermaid
flowchart TB
    Sig["服务端 SIGTERM"] --> Drain["拒绝新请求、停止 Cron"] --> Wait["在途请求 300 秒 + 取消收尾 30 秒"]
    Wait --> HTTP["关闭 HTTP"] --> Pool["停止协程池与指标"] --> DB["同步日志、停止触发词同步、关闭 DB 和 Redis"]
    Local["本机 aris Agent"] -->|restart| Finish["等任务完成后换版或重启"]
    Local -->|stop| Stop["中断任务并停止自启"]
```

## 技术栈

| 层 | 技术 |
| --- | --- |
| 后端 | Go 1.25 · Fiber v3 · Huma v2 · Cobra · Viper · Uber Fx |
| 数据 | PostgreSQL + GORM（会话、项目记忆与偏好）· Redis（缓存、限流、Cron 锁、设备清单与任务回放）· SQLite（测试）· Pond 协程池 |
| 客户端 | `aris` CLI · 内嵌 `SKILL.md` · 本机守护进程 · Codex app-server / Pi RPC · NDJSON 事件流 |
| 可观测 | Zap + Lumberjack · 腾讯云 CLS · Prometheus · fgprof · `X-Trace-Id` 链路追踪 |
| 前端 | Next.js 16 (App Router) · React 19 · TypeScript · Tailwind CSS 4 · Base UI/shadcn · Recharts · Mermaid |
| 交付 | 前端静态产物 gzip 预压缩 + `embed.FS` 内嵌 · Docker 多阶段构建（Distroless nonroot）· Docker Compose · Kubernetes · GitHub Actions |

## 快速开始

### 环境要求

- Go 1.25+、Node.js 22+（仅前端开发/构建需要）
- PostgreSQL、Redis（可用 Docker Compose 启动）
- 可选：在 macOS 或 Linux 上安装 `aris`。只有连接本机会话时，目标设备才需要安装并配置 Codex 或 Pi；管理记忆不需要启动守护进程。

### 启动依赖与配置

```bash
git clone https://github.com/hcd233/aris-mass.git
cd aris-mass
go mod download

# 准备配置（按需修改数据库、Redis、JWT Secret、OAuth2 等）
cp env/api.env.template env/api.env
cp env/postgresql.env.template env/postgresql.env
cp env/redis.env.template env/redis.env

# 启动 PostgreSQL 和 Redis
docker volume create postgresql-data && docker volume create redis-data
docker compose -f docker/docker-compose-full.yml up -d
```

### 迁移并启动服务

```bash
# 数据库迁移
go run ./cmd/server database migrate

# 构建前端并嵌入（生产模式必需；纯后端开发可跳过）
make web-build

# 启动服务
go run ./cmd/server server start --host localhost --port 8080
```

启动后访问：

- 管理后台 `http://localhost:8080/`
- 健康检查 `/health` · 就绪检查 `/ready` · SSE 健康检查 `/ssehealth`
- 开发环境 API 文档 `/docs`、OpenAPI `/openapi.json`（生产环境自动关闭）

首次调用模型：通过 OAuth2 登录管理后台 → 管理员审核用户 → 创建 Proxy API Key → 配置 Endpoint 和 Model → 使用模型别名调用兼容接口。

已有账号时，按目标选择入口，不必依次完成以下步骤。CLI 可从 [Releases](https://github.com/hcd233/aris-mass/releases) 下载，或用 `make build-client` 在本机构建。

| 想做什么 | 从哪里开始 | 需要什么 |
| --- | --- | --- |
| 给工具安装官方 Skill | [运行安装向导](#安装-aris-skill)，确认目标工具和目录 | 仅需 `aris`，默认离线安装 |
| 在多台设备间交接项目 | 「更多 → 智能体 → 记忆管理」`/web/memory/`，或用 [CLI 发布与读取](#常用命令) | Web 使用登录态；CLI 用 `aris init` 配置同一账号的 API Key |
| 从网页继续本机会话 | 在目标设备的工作目录执行 `aris agent start`，再[从网页连接](#从网页连接本机-codex-和-pi)（`/web/agent/connections/`） | 可信服务、已配置的 CLI、在线设备与受支持的本机工具 |

### 前端独立开发

```bash
cd web && npm ci && npm run dev   # http://localhost:3000
```

## 常用命令

| 命令 | 说明 |
| --- | --- |
| `make build` | 生产构建服务端 + 四平台 `aris` 客户端 |
| `make build-server` / `make build-client[-all]` | 分别构建服务端 / `aris` 客户端 |
| `make web-build` | 构建前端到 `internal/web/dist` 并 gzip 预压缩 |
| `make test` / `make test-cover` | 全量测试 / 覆盖率报告 |
| `make lint` | 自定义规范 lint（`lint conv`）+ 静态检查（vet/staticcheck/golangci-lint） |
| `make web-lint` / `make web-format` | 前端 ESLint / Prettier |
| `make fgprof` | 拉取远程 fgprof profile 并打开火焰图 |
| `aris init` · `aris status --json` · `aris model export` · `aris update` | 配置服务和 Key、检查连接与配置发现、导出模型配置、升级客户端 |
| `aris skill list` · `aris skill install` | 查看官方 Skill 及支持的工具，预览或安装到所选目录 |
| `aris project list --limit 10 --json` · `aris project get demo --json` | 列出账号下的项目，按名称查看指定项目 |
| `aris memory quota --project demo --json` | 查看项目知识、任务记忆、工程经验三个分区的条数和字符用量 |
| `aris preference get --json` · `aris preference set --interactive --if-version 0` | 读取或首次设置跨项目偏好；修改已有偏好时使用读取到的版本 |
| `aris agent start` · `aris agent status` · `aris agent logs -n 20` | 连接本机，核对进程、连接与清单同步状态，查看最近 20 条事件 |
| `aris agent restart` · `aris agent stop` | 等待当前任务完成再重启，或中断任务并下线 |

服务端命令：`server start`、`database migrate`、`object migrate`（`cmd/server`）；规范与静态分析：`lint conv/static`（`cmd/lint`）。

**用 Memory 交接一项任务。** 在控制台新建项目，选择「项目知识」`knowledge`、「任务记忆」`task` 或「工程经验」`experience`，预览后确认发布。换台设备登录同一账号，展开目录中的一条记录即可查看正文。任务可标记完成或重新开启；已完成的任务仍占用配额。「个人偏好」不属于某个项目。

也可以在独立的本机终端操作。以下用 `demo` 举例，两台设备均已通过 `aris init` 配置同一账号。`--project` 是服务端项目名，不从当前目录推断。

```sh
# 设备 A：已有项目可跳过 create；按终端提示输入、预览并确认
aris project create demo --interactive
aris memory publish --project demo --kind task --interactive

# 设备 B：先看进行中的任务，再用列表中同一条记录的 id 和 version 读取
aris memory list --project demo --kind task --status active --json
aris memory get --project demo m3 --if-version 2 --json
```

请把 `m3` 和 `2` 换成实际 ID 和版本。完成任务后，可用 `aris memory update --project demo m3 --status done --if-version 2` 预览并确认状态变更。遇到版本冲突，重新列出目录并核对内容。查阅工程经验用 `--kind experience`，查项目知识用 `--kind knowledge`，两者都不带 `--status`。

**权限提醒：** 本账号的任一有效 API Key 都能读写和删除本人所有项目记忆与偏好。官方 Skill 只执行读取，并不把 Key 变成只读凭据。请勿把密钥写入项目记忆。

### 安装 Aris Skill

`aris skill install` 打开向导，空格多选，回车继续，核对安装路径后确认。安装后重新加载目标工具。`aris skill list` 列出当前版本支持的工具标识；能安装 Skill 不代表能通过 Agent Connector 远程操作该工具。

| 官方 Skill | 调用场景 | 只读范围 |
| --- | --- | --- |
| [aris-memory](internal/client/skills/catalog/aris-memory/SKILL.md) | 查架构约束、接续任务、参考排障经验 | 先确认项目名，列目录，再按 ID 和版本取所需条目；单独读取个人偏好 |
| [aris-cli](internal/client/skills/catalog/aris-cli/SKILL.md) | 排查客户端配置、鉴权或 Agent 离线 | `aris version`、`aris status --json`、`aris agent status`；不导出配置、不启停进程 |

```sh
aris skill list
aris skill install
aris skill install --all --agent codex,pi --project . --dry-run
aris skills add -s aris-memory -a codex,claude-code -g -y
aris skill install --all --dir ./custom-skills --version latest --dry-run
```

- `aris skills add` 是 `aris skill install` 的别名。用 `--all` 选择包中全部 Skill，或用名称、`-s` 选择部分。`--agent` 可重复或用逗号分隔。部分工具共用 `.agents/skills`。
- 安装默认面向当前项目。此处 `--project` 指**本地项目根目录**；`-g` 指当前用户；`--dir` 直接写入 `<目录>/<名称>/SKILL.md`，无需选工具。三种范围互斥。`--dry-run` 只预览，`-y` 跳过交互，覆盖不同内容还需 `--force`。
- 默认使用 CLI 内嵌的 `bundled` 包。`--version latest` 先确定发布标签；也可用 `--version vX.Y.Z` 固定版本。安装器从同一标签下载 `aris-skills.tar.gz` 与 `.sha256` 并校验。升级或回退前先预览，再用同一标签安装。

### 从网页连接本机 Codex 和 Pi

1. 在目标机器配置好 Codex 或 Pi，用 `aris init` 连接可信的 Aris 服务。已有有效配置可跳过初始化。
2. 进入工作目录，运行 `aris agent start`。用 `aris agent status` 确认设备已连接、工具清单已同步；异常时用 `aris agent logs --level warn -n 20` 查看最近的警告和错误。
3. 在同一账号的控制台打开「更多 → 智能体 → 连接」，选择设备、工具和工作目录。打开现有会话，或选择新建并发送第一条消息。可跟随本机设置，或从设备上报的列表选择模型和推理强度。会话菜单支持改名和归档，实际操作以工具能力为准。
4. 关页只断开订阅。设备在线时重开页面可回放回复；设备离线后不能继续读取清单、历史或回放。`aris agent stop` 会中断执行并停止自启，重开不会自动重发任务。结果不明时先检查本机会话与文件。

**升级与重启**　运行 `aris update` 后，运行中的 Agent 会自动切换到新版本，已停止的 Agent 不会被唤醒。也可以用 `aris agent restart` 手动重启，它使用已安装的版本，不重新下载；未运行时等同于 `aris agent start`。两种切换都会等当前任务结束。看到「已安排重启」后可关闭终端，用 `aris agent status` 查看进度和版本。其间执行 `aris agent stop` 会取消重启。

**旧版授权迁移。** 如果旧版的 `~/.aris/agent/autostart` 是空文件，需要重新授权。请暂停派发新任务，等当前任务完成，再依次执行 `aris agent stop`、`aris update` 和 `aris agent start`。已升级并停机的设备直接执行 `aris agent start` 即可。更换服务地址、API Key 或实际读取的配置文件后，也需要重新启动授权。

**授权范围**　`start` 会尝试安装用户级自启服务（macOS LaunchAgent / Linux systemd user）。连接后，同一账号可以使用本机工具的权限操作文件，工作目录不是沙箱。归档只移动本机原生会话，不会删除网关会话或项目记忆。详见[本机授权](docs/superpowers/specs/2026-12-23-agent-connections-cli-design.md)与[兼容范围、归档恢复及联调](test/e2e/agent_connection/README.md)。

## API 概览

开发环境可在 `/docs` 查看 Huma 生成的 OpenAPI。下表中的 Bearer API Key 指 `Authorization: Bearer <API Key>`，与 Web 登录用的 JWT 不通用。安装官方 Skill 是本地文件操作，不需要调用 Aris 服务端。

| 前缀 | 认证 | 说明 |
| --- | --- | --- |
| `/api/openai/v1` · `/api/anthropic/v1` | Bearer API Key | Chat Completions、Responses、Decisions、Messages、Token 计数和模型列表 |
| `/api/google/v1beta` | `x-goog-api-key` | [Google Interactions 原生入口](docs/google/gateway.md) |
| `/api/cli/v1/model/list` · `/api/cli/v1/aris/client/check` | Bearer API Key | CLI 获取可用模型、校验客户端 Key |
| `/api/cli/v1/project` · `/api/cli/v1/preference` | Bearer API Key | 项目列表与管理、跨项目个人偏好的读取、设置和清空 |
| `/api/cli/v1/memory` | Bearer API Key | 记忆目录、按版本读取、发布、更新、删除、配额与创建回执；`/identity` 仅 CLI 提供 |
| `/api/web/v1/memory` | JWT，仅本人 | [记忆管理](docs/superpowers/specs/2026-12-28-web-memory-design.md)：与 CLI 共用数据，项目和偏好分别挂在此路径下的 `/project` 和 `/preference` |
| `/api/cli/v1/agent` | Bearer API Key + `X-Aris-Device` | [守护进程](internal/router/agent.go)：`register`、`report`、`poll`、`event`、`offline` |
| `/api/web/v1/agent` | JWT，仅本人 | 设备、清单、提交与查询任务；`GET /task/stream` 通过 `after` 续读 NDJSON 事件 |
| `/api/web/v1/oauth2` · `/token` | 公开（限流） | OAuth2 登录/回调、Token 刷新 |
| `/api/web/v1/user` | JWT | 个人资料；管理员可列表、审核（approve/demote）、删除用户 |
| `/api/web/v1/apikey` · `/session` · `/dataset` | JWT + Owner 隔离 | API Key、会话/分享、数据集导出 |
| `/api/web/v1/endpoint` · `/model` · `/upstream` | JWT（用户级多租户） | 端点、模型（用户隔离，admin 可按用户过滤与代建）、上游聚合视图 |
| `/api/web/v1/trigger` · `/cron` · `/audit/cron` · `/metrics` | JWT + admin | 触发词、Cron 管理/触发、Cron 审计、运行时指标 |
| `/api/web/v1/audit` | JWT | 模型调用审计与统计（管理员可见全局） |
| `/health` `/ready` `/ssehealth` `/metrics` `/install.sh` | 公开 | 探针、Prometheus 指标、`aris` 客户端安装脚本 |

## 部署

- **单机 Compose**：`docker compose -f docker/docker-compose-single.yml up -d`（需 `env/api.env`、`IMAGE_TAG` 和外部网络 `1panel-network`，迁移容器成功后 API 才启动，宿主机 `7070` → 容器 `8080`）；开发环境用 `docker-compose-dev-single.yml`（`7060` 端口）。
- **Kubernetes**：滚动更新期间，多个副本共用 PostgreSQL 和 Redis。Memory 持久化到 PostgreSQL；设备清单、任务与回放事件经 Redis 跨副本共享。服务端排空受退出时限约束，原生工具仍运行在用户设备上。
- **CI**：GitHub Actions 发布 GHCR 镜像。`v*.*.*` 标签另由 [release-client.yml](.github/workflows/release-client.yml) 发布 macOS / Linux（amd64、arm64）客户端、`aris-skills.tar.gz`、兼容单包 `aris-memory-skill.tar.gz` 和各自的 SHA-256 校验文件。服务端 `/install.sh` 提供 CLI 安装脚本。

## 项目结构

```text
cmd/server        服务端入口（start / database migrate / object migrate）
cmd/lint          规范与静态分析入口
cmd/client        aris CLI（模型配置、Skill、项目记忆、偏好、Agent 连接）
internal/
  router/         路由注册（Huma Operation + 中间件绑定）
  handler/        HTTP 适配层
  application/    用例编排（identity / session / llmproxy / memory / agentconnection 等）
  client/         aris 客户端实现
    skills/       版本解析、校验、安装；catalog/ 存放官方 SKILL.md
    memory/       项目、记忆与偏好的读取、预览和确认
    agent/        守护进程、设备同步、Codex 与 Pi 适配器
  domain/         领域模型与规则
  infrastructure/ GORM Repository、Redis、JWT、LLM Transport、OAuth、对象存储、协程池
  cron/           维护任务（清理、Think、触发词、图片、OAuth、模型健康探测）
  bootstrap/      Fx 依赖注入与生命周期
  web/dist        前端构建产物（embed.FS）
web/              Next.js 管理后台源码
  src/app/        App Router（含 (dashboard)/memory 与 (dashboard)/agent/connections）
  src/components/ 记忆目录和编辑器、原生会话阅读器、聊天、图表、数据集与 Playground
  src/lib/        api-client · auth-context · i18n · theme · types（后端 DTO 镜像）
docker/           Dockerfile 与 Compose 配置
env/              环境变量模板
docs/             设计文档与架构图
test/             单元测试与 E2E（含 e2e/memory、e2e/agent_connection）
```

## 文档

- 架构图集：[Archify 图源](docs/diagrams/archify/)。本文直接展示更新后的 Mermaid 图；同编号的旧 GIF / HTML 是历史快照。
- 官方 Skill：[安装目标与路径](docs/superpowers/specs/2026-12-27-aris-skill-install-design.md) · [发布目录](internal/client/skills/catalog/)
- Memory：[Web 管理与权限](docs/superpowers/specs/2026-12-28-web-memory-design.md) · [CLI 读取示例](internal/client/skills/catalog/aris-memory/SKILL.md) · [两端路由](internal/router/memory.go)
- Agent Connector：[原生模型与消息](docs/superpowers/specs/2026-12-25-agent-connections-models-messages-design.md) · [后台自启](docs/superpowers/specs/2026-12-25-agent-autostart-design.md) · [联调与恢复](test/e2e/agent_connection/README.md)
- 设计与排障文档：[docs/](docs/)
- 开发规范（面向贡献者与 AI Agent）：[AGENTS.md](AGENTS.md) 与 [docs/agents/](docs/agents/)

## License

[Apache License 2.0](LICENSE)
