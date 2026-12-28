# Aris MaaS

**English** | [简体中文](README.zh-CN.md)

Aris is a **MaaS gateway for personal use**. Call models from different providers through one gateway URL and model alias, then use the web console to audit usage, curate conversations and export training data.

When switching devices, use **Memory** to look up project notes you published, or **Agent Connector** to continue a Codex or Pi session on the original machine. Install **Aris skills** to let your tools read selected notes or diagnose the CLI. The three features work independently.

## Core Capabilities

- **Model aggregation & single entry point**: two-level Endpoint/Model configuration (user-level multi-tenancy — ordinary users manage their own endpoints and models, admins can filter by user and create on their behalf); model aliases hide upstream differences, and one alias can be bound to multiple endpoints. Provides OpenAI Chat Completions, OpenAI Responses, and Anthropic Messages compatible entry points, plus cross-protocol translation between OpenAI and Anthropic (including SSE streaming events). [Google Interactions](docs/google/gateway.md) uses a dedicated native-only Google endpoint; it is not part of the translation matrix.
- **Data curation & governance**: model interactions are aggregated into Sessions; Messages/Tools are stored in a protocol-neutral structure and deduplicated by checksum content addressing. Supports rating, share links, session filtering, and ShareGPT NDJSON streaming export with image inlining — curating data assets for private-model SFT.
- **Audit & runtime monitoring**: every call records four categories of token usage, time to first token, streaming duration, upstream status code, and Trace ID. Provides trend / success-rate / throughput / usage statistics and cron auditing, plus cross-pod runtime monitoring of QPS, CPU, memory, goroutines, and network I/O.
- **Subscription account OAuth (Claude Code / Codex)**: subscription accounts join as a dedicated endpoint type (`oauth_anthropic` / `oauth_openai`) via official OAuth flows. Access tokens refresh automatically (request-path with a 3-minute skew, plus a maintenance cron) and credentials are stored AES-256-GCM encrypted; the breaker key uses a stable per-endpoint identity, so token rotation never resets circuit state. Model aliases bind them like any endpoint — scheduling, fallback, auditing, pricing, and data curation apply unchanged — and subscription quota windows (Claude 5h/7d, Codex primary/secondary) are probed on a cron and shown in the console.
- **Client config export**: `aris model export` generates OpenCode, Claude Code, Codex, Pi, DSH, Qoder, and MiniMax Code connection configs from the server's enabled model list — idempotent patching, `.bak` backups, atomic replacement, credential files at `0600`.
- **Official skills**: `aris skill install` installs [aris-memory](internal/client/skills/catalog/aris-memory/SKILL.md) and [aris-cli](internal/client/skills/catalog/aris-cli/SKILL.md) for 12 tools including Codex, Claude Code and Pi. The former reads selected project notes; the latter checks versions, connectivity, configuration discovery and local Agent status. Both are read-only. Installation needs no API key.
- **Project Memory**: publish knowledge, task handoffs and engineering experience from the web console or CLI. Personal preferences apply across projects. On another device, list summaries and fetch the entry you need by ID and version. Aris neither turns sessions into memories automatically nor injects memories into model requests.
- **Agent Connector**: select an online device, workspace and native session in the console. Create, resume, rename or archive Codex and Pi sessions on that machine. Choose a model and reasoning effort when the tool supports them, follow replies and tool calls, and catch up after closing the tab without stopping the task.
- **Security & governance**: GitHub/Google OAuth2 login + JWT admin auth, Proxy API Key call auth, four-tier `pending`/`demo`/`user`/`admin` permissions with user approval (demo account: module whitelist + session-whitelist / full-masking dual views + one-click login + access auditing), Aho-Corasick trigger-word blocking, and Redis token-bucket request rate limiting plus token-usage limiting.

## Comparison with Similar Projects

**Reviewed 2026-12-28** against [New API v1.0.0-rc.53](https://github.com/QuantumNous/new-api/tree/v1.0.0-rc.53) (Go / React, AGPLv3 with Section 7 terms), [LiteLLM v1.115.1](https://github.com/BerriAI/litellm/tree/v1.115.1) (Python / React, MIT and enterprise licensing), [OmniRoute v3.8.56](https://github.com/cheaper-inference/OmniRoute/tree/v3.8.56) (TypeScript / SQLite, MIT) and [Sub2API v0.2.33](https://github.com/Wei-Shaw/sub2api/tree/v0.2.33) (Go / Vue, LGPLv3). The tagged repositories are the baseline, supplemented by current official documentation and separately maintained skill repositories. This is a documentation and source review, not a deployment benchmark.

Three distinctions matter when choosing a gateway:

- **Curating training data**: Aris rates and exports whole sessions in ShareGPT format. LiteLLM Lens builds evaluation cases from traces. OmniRoute can export individual call logs with payloads. These exports have different units of analysis.
- **Controlling spend**: New API and Sub2API manage quotas and subscriptions. LiteLLM supports layered budgets and OmniRoute can cap spend per key. Aris estimates cost; a request rate limit is not a spending cap.
- **Continuing work on another device**: retrieving project notes depends on memory ownership and lookup. Resuming a conversation on the original computer requires access to an online device and its existing sessions. Installing a skill alone grants no remote access.

Legend: ✅ covers the capability · ◐ covers part of the workflow or a narrower scope · — no matching entry point found in the cited versions and documentation, not a claim about all versions. Numbers refer to [Notes](#notes).

| Dimension | Aris | new-api | LiteLLM | OmniRoute | sub2api |
| --- | --- | --- | --- | --- | --- |
| **Ingress protocols** [1] | ◐ | ✅ | ✅ | ✅ | ✅ |
| **Cross-protocol translation** [2] | ✅ | ✅ | ✅ | ✅ | ◐ |
| **Upstream channel types (API key / subscription OAuth)** [3] | ✅ | ◐ | ✅ | ✅ | ✅ |
| **Model alias & multi-endpoint binding** [4] | ✅ | ✅ | ✅ | ✅ | ◐ |
| **Routing & scheduling** [5] | ✅ | ✅ | ✅ | ✅ | ✅ |
| **Circuit breaking / isolation / degradation** [6] | ✅ | ◐ | ◐ | ✅ | ◐ |
| **Multi-tenancy & permissions** [7] | ✅ | ✅ | ✅ | ◐ | ✅ |
| **Authentication & login** [8] | ✅ | ✅ | ✅ | ✅ | ✅ |
| **Rate limiting & concurrency** [9] | ✅ | ✅ | ✅ | ✅ | ✅ |
| **Usage metering & quota enforcement** [10] | ◐ | ✅ | ✅ | ✅ | ✅ |
| **Call audit & usage stats** [11] | ✅ | ✅ | ✅ | ✅ | ✅ |
| **Conversation body persisted** [12] | ✅ | — | ◐ | ◐ | — |
| **Conversation dataset export (ShareGPT/SFT)** [13] | ✅ | — | ◐ | — | — |
| **Content safety & masking** [14] | ✅ | ✅ | ✅ | ✅ | ◐ |
| **Observability & runtime monitoring** [15] | ✅ | ◐ | ✅ | ◐ | ◐ |
| **Token compression** [16] | ✅ | — | ◐ | ✅ | — |
| **MCP / A2A** [17] | — | — | ✅ | ✅ | ◐ |
| **Deployment & horizontal scaling** [18] | ✅ | ✅ | ✅ | ✅ | ✅ |
| **Extensibility** [19] | ◐ | ✅ | ✅ | ✅ | ✅ |
| **Official skill installation and versioned distribution** [20] | ✅ Bundle / Release | ◐ Official repo | ✅ Skills Hub | ◐ Catalog | ◐ Admin skill |
| **Cross-device project memory and personal preferences** [21] | ✅ Project / account | — | ◐ User / team | ◐ API key | — |
| **Native sessions on connected devices** [22] | ✅ Device and session | — | ◐ SDK sessions | ◐ Host CLI | — |

### Notes

**1 · Ingress protocols** — Aris serves Chat, Responses, Messages, Decisions and Google Interactions. This row also considers separate media generation APIs. New API, LiteLLM and OmniRoute offer several media endpoints. [Sub2API routes](https://github.com/Wei-Shaw/sub2api/blob/v0.2.33/backend/internal/server/routes/gateway.go) include image generation, edits and async jobs.

**2 · Cross-protocol translation** — Aris has three native and six translated paths across Chat, Responses and Messages, including SSE. Google is native only. New API uses RelayKit. LiteLLM and OmniRoute translate for the target provider. Sub2API conversions depend on the selected platform and endpoint.

**3 · Upstream channel types** — Aris represents Claude Code and Codex subscriptions as endpoint types. New API’s [Codex adapter](https://github.com/QuantumNous/new-api/blob/v1.0.0-rc.53/relay/channel/codex/adaptor.go) accepts subscription credentials but does not directly accept Chat Completions or Messages. [LiteLLM](https://docs.litellm.ai/docs/subscriptions), OmniRoute and Sub2API also support subscription accounts. Console OAuth does not count here.

**4 · Model alias & multi-endpoint binding** — An Aris alias can bind multiple prioritized, weighted endpoints. New API uses channel mappings, LiteLLM model groups and OmniRoute combos. Sub2API [Composite Groups](https://github.com/Wei-Shaw/sub2api/blob/v0.2.33/docs/COMPOSITE_GROUPS.md) resolve the platform before selecting an account.

**5 · Routing & scheduling** — Aris filters by tenant and priority, then combines weighted ordering, subscription quota and cache affinity. New API uses weights and channel affinity, [LiteLLM Router](https://docs.litellm.ai/docs/routing) balances deployments, OmniRoute supports routing combos and Sub2API offers sticky sessions.

**6 · Circuit breaking / isolation / degradation** — Aris `Guard` combines a three-state breaker, concurrency isolation and endpoint fallback. Streaming calls hold their slots while the body is read. New API has [channel checks and automatic disabling](https://github.com/QuantumNous/new-api/blob/v1.0.0-rc.53/controller/channel-test.go), LiteLLM has cooldowns and fallback, and Sub2API has [account cooldowns and bounded failover](https://github.com/Wei-Shaw/sub2api/blob/v0.2.33/deploy/config.example.yaml). OmniRoute combines provider breakers, connection cooldown and model lockout.

**7 · Multi-tenancy & permissions** — Aris scopes private endpoints, memory and devices to the account. New API and Sub2API use users and groups. LiteLLM distinguishes organizations, teams, users and virtual keys. OmniRoute [Teams](https://github.com/cheaper-inference/OmniRoute/blob/v3.8.56/docs/guides/TEAM_COST_CENTERS.md) attribute costs while key groups control model access. This alone does not establish separate user workspaces.

**8 · Authentication & login** — Aris uses GitHub / Google OAuth2 and JWT. New API supports OIDC, passkeys and two-factor authentication. LiteLLM supports SSO. OmniRoute separates [dashboard sessions, management tokens and inference keys](https://github.com/cheaper-inference/OmniRoute/blob/v3.8.56/docs/guides/MANAGEMENT-AUTH.md). Sub2API supports [two-factor and passkey login](https://github.com/Wei-Shaw/sub2api/blob/v0.2.33/backend/internal/server/routes/auth.go).

**9 · Rate limiting & concurrency** — Aris limits requests by IP / key and protects upstream concurrency. Its [default token threshold](internal/common/constant/ratelimit.go) of 100 million TPM rarely binds. New API supports model request limits, LiteLLM and OmniRoute support request and token limits, and Sub2API also caps concurrency per user and account.

**10 · Usage metering & quota enforcement** — Aris estimates cost from pricing at call time without blocking on balances. New API and Sub2API settle against quotas or subscriptions. [LiteLLM budgets](https://docs.litellm.ai/docs/proxy/proxy_budget) can cover the proxy, a team or a key. [OmniRoute](https://github.com/cheaper-inference/OmniRoute/blob/v3.8.56/docs/guides/USAGE_QUOTA_GUIDE.md) separates warning thresholds from hard limits returning 429. Budget checks do not guarantee zero overshoot under concurrency.

**11 · Call audit & usage stats** — Aris records tokens, time to first token, streaming duration, upstream status, trace ID and estimated cost per call. The other projects also record request-level data: [New API usage logs](https://docs.newapi.ai/en/docs/guide/console/usage-log), [LiteLLM cost tracking](https://docs.litellm.ai/docs/proxy/cost_tracking), [OmniRoute usage records](https://github.com/cheaper-inference/OmniRoute/blob/v3.8.56/docs/guides/USAGE_QUOTA_GUIDE.md) and [Sub2API UsageLog](https://github.com/Wei-Shaw/sub2api/blob/v0.2.33/backend/ent/schema/usage_log.go).

**12 · Conversation body persisted** — Full credit requires reading back a complete conversation. Aris aggregates messages and tool calls by session, excluding `omit` and Playground requests. LiteLLM can [retain requests and responses](https://docs.litellm.ai/docs/proxy/ui_logs), and OmniRoute [call logs](https://github.com/cheaper-inference/OmniRoute/blob/v3.8.56/docs/frameworks/LOG-EXPORT.md) can include payloads. New API usage logs and Sub2API prompt audit events alone do not establish full conversation retention.

**13 · Conversation dataset export** — Aris filters by rating, model and time, then exports one ShareGPT conversation per NDJSON line with tool calls and inline images. [LiteLLM Lens](https://docs.litellm.ai/docs/proxy/lens/datasets) creates evaluation datasets from traces. General log forwarding is not a training dataset export.

**14 · Content safety & masking** — Aris supports `deny`, `omit` and `capture` plus restricted Demo views. New API supports [redaction and moderation](https://docs.newapi.ai/en/docs/guide/feature-guide/admin/request-processing). [LiteLLM](https://docs.litellm.ai/docs/proxy/guardrails/quick_start) and [OmniRoute](https://github.com/cheaper-inference/OmniRoute/blob/v3.8.56/docs/security/GUARDRAILS.md) offer PII and prompt injection controls. Sub2API exposes [content moderation and prompt audits](https://github.com/Wei-Shaw/sub2api/blob/v0.2.33/backend/internal/server/routes/admin.go); these do not establish general payload masking.

**15 · Observability & runtime monitoring** — Aris provides cross-pod metrics and Prometheus. LiteLLM exposes [Prometheus metrics](https://docs.litellm.ai/docs/proxy/prometheus). For the other projects we found New API performance statistics, [OmniRoute monitoring and audit views](https://github.com/cheaper-inference/OmniRoute/blob/v3.8.56/docs/architecture/MONITORING_SECTIONS.md) and Sub2API operations dashboards. A dashboard alone does not establish equivalent metrics coverage.

**16 · Token compression** — Aris compresses tool output before forwarding. OmniRoute offers [multiple compression engines and combinations](https://github.com/cheaper-inference/OmniRoute/blob/v3.8.56/docs/compression/COMPRESSION_ENGINES.md). LiteLLM exposes the [SDK prompt compression function](https://docs.litellm.ai/docs/completion/prompt_compression). Image resizing, HTTP compression and prompt caching do not count.

**17 · MCP / A2A** — LiteLLM offers MCP and [A2A gateways](https://docs.litellm.ai/docs/a2a). [OmniRoute](https://github.com/cheaper-inference/OmniRoute/blob/v3.8.56/docs/frameworks/AGENT_PROTOCOLS_GUIDE.md) serves both protocols. Sub2API offers an opt-in [management MCP server with OAuth](https://github.com/Wei-Shaw/sub2api/blob/v0.2.33/docs/mcp.md). General plugins and Aris device polling are neither MCP nor A2A.

**18 · Deployment & horizontal scaling** — Aris shares state via PostgreSQL and Redis. New API nodes share a database and auth secrets. [LiteLLM](https://docs.litellm.ai/docs/proxy/deploy) documents Helm and autoscaling. [OmniRoute](https://github.com/cheaper-inference/OmniRoute/blob/v3.8.56/docs/architecture/cluster-decisions.md) supports multiple replicas; shared vector state requires additional setup. [Sub2API configuration](https://github.com/Wei-Shaw/sub2api/blob/v0.2.33/deploy/config.example.yaml) calls for affinity for temporary media held in one instance’s memory.

**19 · Extensibility** — Aris uses models.dev imports and Fx wiring; skills run on the client. New API supports JavaScript plugins, LiteLLM supports [custom callbacks](https://docs.litellm.ai/docs/observability/custom_callback), OmniRoute has a plugin marketplace and Sub2API supports [versioned plugin manifests](https://github.com/Wei-Shaw/sub2api/blob/v0.2.33/docs/PLUGIN_DEVELOPMENT.md).

**20 · Official skill installation and versioned distribution** — This row checks installation of official `SKILL.md` files into external tools and user-facing version distribution. Source files or a catalog alone count as partial support. Aris offers offline or checksum-verified release bundles. LiteLLM [Skills Hub](https://docs.litellm.ai/docs/skills_gateway) supports installation and [version management](https://docs.litellm.ai/docs/skills_gateway/api). New API distributes [official skills](https://github.com/QuantumNous/skills) via `npx skills add`. OmniRoute’s [Agent Skills catalog](https://github.com/cheaper-inference/OmniRoute/blob/v3.8.56/docs/frameworks/AGENT-SKILLS.md) is distinct from its [in-gateway Skills runtime](https://github.com/cheaper-inference/OmniRoute/blob/v3.8.56/docs/frameworks/SKILLS.md). Sub2API ships [sub2api-admin](https://github.com/Wei-Shaw/sub2api/blob/v0.2.33/skills/sub2api-admin/SKILL.md) in its source tree.

**21 · Cross-device project memory and personal preferences** — Aris Web and CLI share explicitly published knowledge, tasks and experience per project, plus account-wide preferences. General memory without evidence of both project partitions and shared preferences counts as partial support. LiteLLM supports [user or team memory](https://docs.litellm.ai/docs/memory_management) and [personal preferences](https://docs.litellm.ai/docs/proxy/memory). OmniRoute [persistent memory](https://github.com/cheaper-inference/OmniRoute/blob/v3.8.56/docs/frameworks/MEMORY.md) is scoped by API key and can extract and inject context. The account routes reviewed for [New API](https://github.com/QuantumNous/new-api/blob/v1.0.0-rc.53/router/api-router.go) and [Sub2API](https://github.com/Wei-Shaw/sub2api/blob/v0.2.33/backend/internal/server/routes/user.go) did not expose an equivalent project memory interface.

**22 · Native sessions on connected devices** — Full coverage means selecting an online device in a browser, discovering existing native sessions, continuing one and catching up on events. Aris connects Codex / Pi via a local daemon. [LiteLLM Harness](https://docs.litellm.ai/docs/harness/sessions) resumes SDK-managed [sandbox sessions](https://docs.litellm.ai/docs/harness/sandboxes). [OmniRoute ACP](https://github.com/cheaper-inference/OmniRoute/blob/v3.8.56/docs/frameworks/ACP.md) can launch CLIs on the server host; [Remote Mode](https://github.com/cheaper-inference/OmniRoute/blob/v3.8.56/docs/guides/REMOTE-MODE.md) lets a local CLI manage a remote gateway. Both cover part of the workflow. [New API’s Codex configuration](https://docs.newapi.ai/en/docs/apps/codex-cli) and Sub2API sticky routing do not confer control over device sessions.

## System Architecture

The 16 diagrams cover five perspectives. For Agent workflows, start with credentials in 02, data ownership in 06, the live interaction in 13 and skill distribution in 15.

| Perspective | Diagrams | Question |
| --- | --- | --- |
| System & access | 01–02 | How do the console, CLI, local daemon and model clients connect? |
| Proxy & upstream | 03–05 | How are calls forwarded, endpoints scheduled, and subscription credentials maintained? |
| Data assets | 06–08 | How do project memory, native sessions and gateway sessions differ? What can be exported? |
| Governance & observability | 09–12 | Who can modify memory or control a device? How is the service monitored and maintained? |
| Delivery & lifecycle | 13–16 | How do web streams resume, CLI builds and skills ship, and the server drain? |

### System & access

**01 · System overview**: Fiber and Huma route requests to application use cases. The domain defines ports, infrastructure implements storage and upstream access, and Fx manages wiring and lifecycle. Skills live on the client. Only commands that contact Aris use its API. [Archify source](docs/diagrams/archify/01-system-overview.architecture.json)

```mermaid
flowchart TB
    Skills["aris-memory / aris-cli"] -->|Read-only commands| CLI["aris CLI"]
    CLI -->|API key| API["Fiber / Huma"]
    Web["Web console"] -->|JWT| API
    Clients["Model clients"] -->|Proxy calls| API
    API --> Cases["Use cases and domain ports"]
    Cases --> Gateway["LLM proxy"] --> Upstream["Upstream models"]
    Cases --> Records["Gateway sessions / Memory"] --> DB[(PostgreSQL)]
    Cases --> Connector["Agent Connector"] --> Bus[(Redis)]
    Local["Local aris Agent"] -->|Poll and report| API
    Local -->|Run locally| Tools["Codex / Pi"]
```

**02 · Access partitions & authentication**: Public and authenticated web routes are separate. The browser uses its login session for memory and devices. The CLI sends a bearer API key; the daemon also presents a device credential. Proxy authentication depends on the protocol. Ops serves probes, metrics and the installer. [Archify source](docs/diagrams/archify/02-access-authentication.architecture.json)

```mermaid
flowchart LR
    Browser["Web"] -->|Public| Public["Login, refresh, shares"]
    Browser -->|JWT| User["Web API"]
    CLI["aris CLI"] -->|Bearer API key| Key["CLI API"]
    Daemon["Local daemon"] -->|API key + X-Aris-Device| Device["Device check"]
    User --> Memory["Memory"]
    Key --> Memory
    User --> Agent["Agent Connector"]
    Device --> Agent
```

### Proxy & upstream

**03 · LLM proxy path**: API-key auth → request/token rate limits → trigger words → candidate resolution → protocol conversion → Guard / retry / fallback → upstream. Chat, Responses and Messages have nine forwarding paths (three native, six translated), plus native Decision forwarding. JSON / SSE responses return synchronously; session and audit work is only handed off at completion. [Interactive HTML](docs/diagrams/archify/aris-arch-03.html)

![LLM proxy path](docs/diagrams/archify/aris-arch-03.gif)

**04 · Upstream scheduling & resilience**: aliases resolve through the private tenant → public pool → optional legacy shared pool, then use priority tiers, A-Res weighting, quota-aware ordering of subscription accounts, and cache-aware affinity. Guard keys are stable and redacted: `BaseURL|first8(sha256(APIKey))` for API-key endpoints and `BaseURL|oauth:{endpointID}` for subscriptions. Same-endpoint backoff precedes cross-endpoint fallback; the SSE lease covers the full body, retaining its slot and reporting mid-stream failures. [Interactive HTML](docs/diagrams/archify/aris-arch-04.html)

![Upstream scheduling and resilience](docs/diagrams/archify/aris-arch-04.gif)

**05 · Subscription OAuth lifecycle**: Claude Code / Codex accounts bind through PKCE and one-time state; the verifier stays server-side, while the endpoint and AES-256-GCM credential are created in one transaction. Request-path refresh uses a 3-minute skew, and the maintenance Cron refreshes proactively and probes quota with 30-minute throttling. Authorization, refresh, probing, and model calls can share `OAUTH_SUBSCRIPTION_PROXY`; token rotation does not reset breaker identity. Quota snapshots can reorder subscription endpoints within a priority tier. [Interactive HTML](docs/diagrams/archify/aris-arch-05.html)

![Subscription OAuth credential lifecycle](docs/diagrams/archify/aris-arch-05.gif)

### Data assets

**06 · Session & content model**: Gateway sessions belong to an `api_key_id`. Messages and tools deduplicate by checksum and images by SHA-256. Merging continuations preserves IDs, ratings and shares. Memory stores only explicit publications. Local tools own native sessions. The three stores do not share IDs or access rights. [Archify source](docs/diagrams/archify/06-session-data-model.architecture.json)

```mermaid
flowchart TB
    Proxy["Model traffic"] --> Session["Gateway session"] --> Export["Rate, share, export to ShareGPT"]
    Publish["Confirm in Web / CLI"] --> Account["Account Memory"]
    Account --> Project["Per project: knowledge, tasks, experience"]
    Account --> Pref["Personal preferences across projects"]
    Tool["Local Codex / Pi"] --> Native["Native history and archive"]
    Tool -->|Daemon events| Replay["Redis tasks and limited replay"]
```

**07 · Asynchronous persistence**: `MessageStoreTask`, `ModelCallAuditTask`, and `DemoAccessAuditTask` share the bounded `Pond storePool` but keep distinct persistence paths. The session transaction neutralizes forged references, externalizes images, locks references, and deduplicates by checksum before post-commit prefix merging. Audits record the final outcome with four token dimensions, two latency phases, upstream status, and estimated cost. [Interactive HTML](docs/diagrams/archify/aris-arch-07.html)

![Asynchronous tasks and persistence data flow](docs/diagrams/archify/aris-arch-07.gif)

**08 · Images & dataset export**: client-supplied `aris-blob:` references are downgraded to text; valid base64 images receive server-generated ImageRefs and move through pending / uploaded states across PostgreSQL and S3-compatible storage. Session details and export share ImageReader. Export filters by API-key ownership, writes one ShareGPT object per NDJSON line, restores images as base64, and uses `X-Total-Sessions` for completeness checks. [Interactive HTML](docs/diagrams/archify/aris-arch-08.html)

![Image externalization and dataset export data flow](docs/diagrams/archify/aris-arch-08.gif)

### Governance & observability

**09 · Permissions, ownership & Demo**: `pending < demo < user < admin`. Demo access is audited and limited by module allowlists and session restrictions or masking. Only users and admins can use Memory and Agent Connector, and only for their own account. Memory checks identity, versions and quotas in a transaction. Agent authorization is rechecked on delivery and event upload. [Archify source](docs/diagrams/archify/09-access-governance.architecture.json)

```mermaid
flowchart LR
    Who{"Account role"} -->|pending| Wait["Await approval"]
    Who -->|demo| Demo["Allowlists and masking"]
    Who -->|user / admin| Own["Verify account ownership"]
    Own -->|Own data| Memory["Project memory and preferences"]
    Own -->|Online device and valid catalog| Agent["Native sessions and replay"]
    Demo --> Block["No memory or device access"]
```

**10 · Trigger-word hot reload**: database changes drive full Aho-Corasick rebuilds through `Publish(trigger:changed)`, `INCR(trigger:version)`, 2-second polling, and a 5-minute fallback. `deny` returns a protocol-native refusal, `omit` skips session storage only, and `capture` saves prior context without calling upstream; mixed hits resolve as deny > capture > omit. [Interactive HTML](docs/diagrams/archify/aris-arch-10.html)

![Trigger-word hot reload](docs/diagrams/archify/aris-arch-10.gif)

**11 · Logs, audits & runtime metrics**: three fact chains stay independent—structured logs flow to CLS with `X-Trace-Id`, model calls reach PostgreSQL audits through Pond, and each Prometheus Registry snapshots to Redis every 5 seconds. Monitor currently shows QPS / CPU / memory / goroutines / network, while `/metrics` reads the local Registry through `promhttp.Handler`. [Interactive HTML](docs/diagrams/archify/aris-arch-11.html)

![Logs, audits, and runtime metrics](docs/diagrams/archify/aris-arch-11.gif)

**12 · Background jobs**: `CronManager` supports hot reload and manual runs. Redis locks coordinate execution across pods. The registry covers terminal cleanup, soft-delete purge, Think extraction, trigger-hit sync, blob retries, OAuth maintenance and model health probes. Prefix merging runs after session commits. Local Agents poll for tasks independently of Cron. [Archify source](docs/diagrams/archify/12-cron-execution.workflow.json)

```mermaid
flowchart LR
    Admin["Console"] -->|Configure or run| Cron["CronManager"]
    Cron -->|cron:reload| Peers["Other pods"]
    Cron --> Lock["Redis lock"] --> Job["Run enabled job"] --> Audit["CronCallAudit"]
```

### Delivery & lifecycle

**13 · Web frontend runtime**: Next.js statically exports the console. `src/lib` handles backend access. Memory loads entries by ID and version. Connections reads NDJSON events, resuming after the last applied sequence on a short disconnect or replaying from zero on a fresh page. Reads stop when the device goes offline. Resuming never resubmits a prompt. Playground uses SSE and dataset export uses NDJSON. [Archify source](docs/diagrams/archify/13-web-frontend.architecture.json)

```mermaid
sequenceDiagram
    participant W as Connections
    participant A as Aris API
    participant D as Local daemon
    participant T as Codex / Pi
    D->>A: Register device and report catalog
    W->>A: Select target and submit task
    D->>A: Poll for work
    A-->>D: Return task in poll response
    D->>T: Invoke native tool
    T-->>D: Reply and tool events
    D->>A: Upload events in order
    A-->>W: NDJSON event stream
    W->>A: Resume online after last applied sequence
    A-->>W: Return only subsequent events
```

**14 · Frontend build & embedded delivery**: `next build` emits `/web` assets, `make web-build` copies and pre-compresses each file with `gzip -9`, and `embed.FS` ships them in the server binary. `/web/*` negotiates gzip explicitly, returns 404 for missing assets, and falls back to `index.html` for pages. Maple Mono CN is hosted on Cloudflare R2 rather than embedded. [Interactive HTML](docs/diagrams/archify/aris-arch-14.html)

![Frontend build and embedded delivery](docs/diagrams/archify/aris-arch-14.gif)

**15 · Deployment & release**: The server build embeds the web assets and publishes a linux/amd64 image to GHCR. Rolling deployments use the image digest and check `/health` and `/web/`. A version tag also starts a separate client release: all four CLI builds and the official skill bundle come from that tag. [Archify source](docs/diagrams/archify/15-deploy-topology.architecture.json)

```mermaid
flowchart TB
    Server["Server build"] --> GHCR["GHCR image"] -->|Digest| K8s["Kubernetes rollout"]
    Catalog["Official SKILL.md catalog"] --> CLI["Four aris CLI builds"]
    Catalog --> Pack["aris-skills.tar.gz + SHA-256"]
    CLI -->|Offline by default| Install["aris skill install"]
    Pack -->|Select and verify release| Install
    Install --> Target["Project, user or custom directory"]
```

**16 · Graceful shutdown**: The 480-second pod grace period includes a 10-second `preStop`. On SIGTERM the server rejects new work, stops Cron and drains requests before closing HTTP and its worker pools. Fx limits shutdown to 450 seconds. The local daemon is separate: `aris agent restart` waits for active tasks, whereas `aris agent stop` interrupts them. [Archify source](docs/diagrams/archify/16-graceful-shutdown.workflow.json)

```mermaid
flowchart TB
    Sig["Server SIGTERM"] --> Drain["Reject new work and stop Cron"] --> Wait["Drain 300s + 30s for cancellation"]
    Wait --> HTTP["Close HTTP"] --> Pool["Stop pools and metrics"] --> DB["Flush logs, stop trigger sync, close DB and Redis"]
    Local["Local aris Agent"] -->|restart| Finish["Wait for tasks, then restart"]
    Local -->|stop| Stop["Interrupt tasks and disable autostart"]
```

## Tech Stack

| Layer | Technology |
| --- | --- |
| Backend | Go 1.25 · Fiber v3 · Huma v2 · Cobra · Viper · Uber Fx |
| Data | PostgreSQL + GORM (sessions, project memory and preferences) · Redis (cache, limits, Cron locks, device catalogs and task replay) · SQLite (tests) · Pond worker pools |
| Client | `aris` CLI · embedded `SKILL.md` files · local daemon · Codex app-server / Pi RPC · NDJSON events |
| Observability | Zap + Lumberjack · Tencent Cloud CLS · Prometheus · fgprof · `X-Trace-Id` request tracing |
| Frontend | Next.js 16 (App Router) · React 19 · TypeScript · Tailwind CSS 4 · Base UI/shadcn · Recharts · Mermaid |
| Delivery | Frontend static assets gzip pre-compressed + `embed.FS` embedding · Docker multi-stage build (Distroless nonroot) · Docker Compose · Kubernetes · GitHub Actions |

## Quick Start

### Requirements

- Go 1.25+, Node.js 22+ (only needed for frontend development/building)
- PostgreSQL, Redis (can be started via Docker Compose)
- Optional: install `aris` on macOS or Linux. Only the machine hosting native sessions needs a configured Codex or Pi installation. Memory works without the daemon.

### Start dependencies & configure

```bash
git clone https://github.com/hcd233/aris-mass.git
cd aris-mass
go mod download

# Prepare config (adjust DB, Redis, JWT Secret, OAuth2, etc. as needed)
cp env/api.env.template env/api.env
cp env/postgresql.env.template env/postgresql.env
cp env/redis.env.template env/redis.env

# Start PostgreSQL and Redis
docker volume create postgresql-data && docker volume create redis-data
docker compose -f docker/docker-compose-full.yml up -d
```

### Migrate & start the service

```bash
# Database migration
go run ./cmd/server database migrate

# Build and embed the frontend (required for production; skippable for backend-only dev)
make web-build

# Start the service
go run ./cmd/server server start --host localhost --port 8080
```

After startup:

- Admin console `http://localhost:8080/`
- Health `/health` · Readiness `/ready` · SSE health `/ssehealth`
- Dev-only API docs `/docs`, OpenAPI `/openapi.json` (auto-disabled in production)

First model call: sign in via OAuth2 → get admin approval → create a Proxy API Key → configure an Endpoint and a Model → call a compatible API using the alias.

Already have an account? Choose the entry point you need. Download the CLI from [Releases](https://github.com/hcd233/aris-mass/releases) or build it with `make build-client`.

| Goal | Start here | Requirements |
| --- | --- | --- |
| Install official skills | [Run the installer](#install-aris-skills) and confirm the target tools and paths | Just `aris` for the offline bundle |
| Hand off a project between devices | Open Memory at `/web/memory/` or [publish and read with the CLI](#common-commands) | Web login, or `aris init` with an API key for the same account |
| Continue a native session from the browser | Run `aris agent start` in the target workspace and open `/web/agent/connections/` | Trusted server, configured CLI, online machine and supported local tool |

### Frontend standalone development

```bash
cd web && npm ci && npm run dev   # http://localhost:3000
```

## Common Commands

| Command | Description |
| --- | --- |
| `make build` | Production build of server + four-platform `aris` client |
| `make build-server` / `make build-client[-all]` | Build the server / the `aris` client respectively |
| `make web-build` | Build the frontend into `internal/web/dist` and gzip pre-compress |
| `make test` / `make test-cover` | Full test suite / coverage report |
| `make lint` | Custom convention lint (`lint conv`) + static checks (vet/staticcheck/golangci-lint) |
| `make web-lint` / `make web-format` | Frontend ESLint / Prettier |
| `make fgprof` | Pull a remote fgprof profile and open the flame graph |
| `aris init` · `aris status --json` · `aris model export` · `aris update` | Configure the service and key, check connectivity and config discovery, export model settings, update the CLI |
| `aris skill list` · `aris skill install` | List official skills and supported tools, preview paths or install |
| `aris project list --limit 10 --json` · `aris project get demo --json` | List projects in your account and look up one by name |
| `aris memory quota --project demo --json` | Check entry counts and character usage for knowledge, tasks and experience |
| `aris preference get --json` · `aris preference set --interactive --if-version 0` | Read or first set shared preferences. Use the returned version for later edits |
| `aris agent start` · `aris agent status` · `aris agent logs -n 20` | Connect this machine, check the process, connection and catalog sync, and read the last 20 events |
| `aris agent restart` · `aris agent stop` | Wait for active tasks and restart, or interrupt them and disconnect |

Server CLI: `server start`, `database migrate`, `object migrate` (`cmd/server`); convention and static checks: `lint conv/static` (`cmd/lint`).

**Hand off a task with Memory.** Create a project in the console. Choose project knowledge (`knowledge`), a task (`task`) or engineering experience (`experience`), then preview and confirm publication. Sign in on another device and expand a directory entry to read it. Tasks can be completed or reopened; completed tasks still count toward quota. Personal preferences belong to the account, not a project.

Alternatively, work in a local terminal. This example uses a project named `demo` and assumes `aris init` points to the same account on both machines. `--project` names a server-side project and is never inferred from the working directory.

```sh
# Device A: skip create for an existing project. Enter, preview and confirm at the prompts.
aris project create demo --interactive
aris memory publish --project demo --kind task --interactive

# Device B: select an active task and use its id and version from the same list entry.
aris memory list --project demo --kind task --status active --json
aris memory get --project demo m3 --if-version 2 --json
```

Replace `m3` and `2` with the actual ID and version. When the task is complete, use `aris memory update --project demo m3 --status done --if-version 2` to preview and confirm the status change. On a version conflict, list again and review the entry. For past fixes use `--kind experience`; for project knowledge use `--kind knowledge`. Omit `--status` for both.

**Key permissions:** Any valid API key for your account can read, modify and delete all of its project memory and preferences. The official skills only read data; they do not turn the key into a read-only credential. Never publish secrets in Memory.

**Agent Connector: connect local Codex or Pi to the dashboard.**

1. Configure Codex or Pi on the target machine. Run `aris init` for a trusted Aris server unless already configured.
2. Run `aris agent start` in the workspace. Check the connection and catalog sync with `aris agent status`. For recent warnings and errors, run `aris agent logs --level warn -n 20`.
3. Sign in with the same account at `/web/agent/connections/`. Choose a device, tool and workspace. Open an existing session or send the first message to create one. Follow native settings or select an available model and reasoning effort. Rename and archive actions depend on the tool's reported capabilities.
4. Closing the tab stops the subscription, not the task. Reopen it while the device is online to catch up. Catalogs, history and replay are unavailable offline. `aris agent stop` interrupts tasks and disables autostart. Restarting never resends the prompt. Check the local session and files if the outcome is uncertain.

After `aris update`, a running Agent switches to the new binary once active tasks finish. `aris agent restart` reloads the installed version without downloading it, or starts a stopped Agent. Check progress with `aris agent status`; `aris agent stop` cancels a pending restart.

**Upgrading from an empty `~/.aris/agent/autostart` file requires fresh authorization.** Pause new tasks and let active tasks finish. Run `aris agent stop`, `aris update`, then `aris agent start`. If the updated Agent has already stopped, run `aris agent start` once. Changing the server address, API key, or active configuration file also requires a fresh start.

**Access scope:** `start` tries to install a per-user service (macOS LaunchAgent or Linux systemd user service). Your account can act with the local tool's permissions. A workspace is not a sandbox. Archiving moves the native session on the device; it does not delete gateway sessions or project memories. See [local authorization](docs/superpowers/specs/2026-12-23-agent-connections-cli-design.md) and [compatibility, archive recovery and integration tests](test/e2e/agent_connection/README.md).

### Install Aris skills

Run `aris skill install`, select skills and tools with Space, continue with Enter and confirm the paths. Reload the target tools after installation. `aris skill list` shows the tool IDs supported by this version. Installing a skill does not imply that Agent Connector can control that tool.

| Official skill | Use it to | Read-only scope |
| --- | --- | --- |
| [aris-memory](internal/client/skills/catalog/aris-memory/SKILL.md) | Check constraints, resume work or find past fixes | Confirm the project, list summaries and fetch selected entries by ID and version. Read preferences separately |
| [aris-cli](internal/client/skills/catalog/aris-cli/SKILL.md) | Diagnose CLI settings, authentication or an offline Agent | `aris version`, `aris status --json`, `aris agent status`. No config exports or process changes |

```sh
aris skill list
aris skill install
aris skill install --all --agent codex,pi --project . --dry-run
aris skills add -s aris-memory -a codex,claude-code -g -y
aris skill install --all --dir ./custom-skills --version latest --dry-run
```

- `aris skills add` aliases `aris skill install`. Select the whole bundle with `--all` or name individual skills with positional arguments or `-s`. Repeat `--agent` or use comma-separated IDs. Some tools share `.agents/skills`.
- Installation defaults to the current project. Here `--project` means a **local project root**. Use `-g` for your user account, or `--dir` to write `<directory>/<name>/SKILL.md` without selecting a tool. These three scopes are mutually exclusive. `--dry-run` only previews, `-y` skips prompts and replacing different content still requires `--force`.
- The CLI uses its embedded `bundled` package by default. `--version latest` resolves a release tag first; `--version vX.Y.Z` pins one. The installer retrieves `aris-skills.tar.gz` and `.sha256` from the same tag and verifies the checksum. Preview upgrades and rollbacks before installing the same tag.

## API Overview

In development, explore the Huma-generated OpenAPI at `/docs`. Bearer API key means `Authorization: Bearer <API Key>`; a web login JWT is not interchangeable with an API key. Skill installation writes local files and does not call the Aris server.

| Prefix | Auth | Description |
| --- | --- | --- |
| `/api/openai/v1` · `/api/anthropic/v1` | Bearer API key | Chat Completions, Responses, Decisions, Messages, token counting and model lists |
| `/api/google/v1beta` | `x-goog-api-key` | [Native Google Interactions](docs/google/gateway.md) |
| `/api/cli/v1/model/list` · `/api/cli/v1/aris/client/check` | Bearer API key | List available models and check the client key |
| `/api/cli/v1/project` · `/api/cli/v1/preference` | Bearer API key | List and manage projects; read, set or clear account-wide preferences |
| `/api/cli/v1/memory` | Bearer API key | List entries, read by version, publish, update, delete, check quota or retrieve creation receipts. Only the CLI has `/identity` |
| `/api/web/v1/memory` | JWT, owner only | [Memory management](docs/superpowers/specs/2026-12-28-web-memory-design.md) shares data with the CLI. Web nests `/project` and `/preference` under this prefix |
| `/api/cli/v1/agent` | Bearer API key + `X-Aris-Device` | [Daemon](internal/router/agent.go): `register`, `report`, `poll`, `event`, `offline` |
| `/api/web/v1/agent` | JWT, owner only | Devices, catalog, task submission and lookup. `GET /task/stream` resumes NDJSON events with `after` |
| `/api/web/v1/oauth2` · `/token` | Public (rate-limited) | OAuth2 login/callback, token refresh |
| `/api/web/v1/user` | JWT | Profile; admins can list, approve/demote, and delete users |
| `/api/web/v1/apikey` · `/session` · `/dataset` | JWT + owner isolation | API keys, sessions/sharing, dataset export |
| `/api/web/v1/endpoint` · `/model` · `/upstream` | JWT (user-level multi-tenancy) | Endpoints, models (user-isolated; admins can filter by user and create on their behalf), aggregated upstream view |
| `/api/web/v1/trigger` · `/cron` · `/audit/cron` · `/metrics` | JWT + admin | Trigger words, Cron management/triggering, Cron audit, runtime metrics |
| `/api/web/v1/audit` | JWT | Model-call audit & statistics (admins see global) |
| `/health` `/ready` `/ssehealth` `/metrics` `/install.sh` | Public | Probes, Prometheus metrics, `aris` client install script |

## Deployment

- **Single-host Compose**: `docker compose -f docker/docker-compose-single.yml up -d` (requires `env/api.env`, `IMAGE_TAG`, and the external network `1panel-network`; the API starts only after the migration container succeeds; host `7070` → container `8080`). Use `docker-compose-dev-single.yml` for development (port `7060`).
- **Kubernetes**: replicas share PostgreSQL and Redis during rolling upgrades. Memory persists in PostgreSQL. Redis shares device catalogs, tasks and replay events across replicas. Server draining has a deadline; native tools run on user devices.
- **CI**: GitHub Actions publishes images to GHCR. On `v*.*.*` tags, [release-client.yml](.github/workflows/release-client.yml) also publishes macOS and Linux binaries (amd64 and arm64), `aris-skills.tar.gz`, the legacy `aris-memory-skill.tar.gz` and their SHA-256 checksums. The server provides a CLI installer at `/install.sh`.

## Project Structure

```text
cmd/server        Server entry (start / database migrate / object migrate)
cmd/lint          Convention and static-analysis entry
cmd/client        aris CLI (model settings, skills, projects, memory, preferences and Agent connections)
internal/
  router/         Route registration (Huma Operation + middleware binding)
  handler/        HTTP adaptation layer
  application/    Use cases (identity / session / llmproxy / memory / agentconnection / ...)
  client/         aris client implementation
    skills/       Resolve, verify and install bundles; catalog/ contains official SKILL.md files
    memory/       Read, preview and confirm project, memory and preference changes
    agent/        Daemon, device sync, Codex and Pi adapters
  domain/         Domain models and rules
  infrastructure/ GORM Repository, Redis, JWT, LLM Transport, OAuth, object storage, goroutine pool
  cron/           Maintenance (cleanup, Think, triggers, images, OAuth, model health probes)
  bootstrap/      Fx dependency injection & lifecycle
  web/dist        Frontend build output (embed.FS)
web/              Next.js admin console source
  src/app/        App Router, including (dashboard)/memory and (dashboard)/agent/connections
  src/components/ Memory directory and editor, native session reader, chat, charts, dataset and Playground
  src/lib/        api-client · auth-context · i18n · theme · types (backend DTO mirrors)
docker/           Dockerfile and Compose configs
env/              Environment variable templates
docs/             Design docs and architecture diagrams
test/             Unit and E2E tests, including e2e/memory and e2e/agent_connection
```

## Documentation

- Architecture: [Archify sources](docs/diagrams/archify/). Updated diagrams appear inline as Mermaid. Older GIF and HTML exports with the same numbers are historical snapshots.
- Official skills: [installation targets and paths](docs/superpowers/specs/2026-12-27-aris-skill-install-design.md) · [release catalog](internal/client/skills/catalog/)
- Memory: [web management and permissions](docs/superpowers/specs/2026-12-28-web-memory-design.md) · [CLI read examples](internal/client/skills/catalog/aris-memory/SKILL.md) · [shared routes](internal/router/memory.go)
- Agent Connector: [native models and messages](docs/superpowers/specs/2026-12-25-agent-connections-models-messages-design.md) · [autostart](docs/superpowers/specs/2026-12-25-agent-autostart-design.md) · [integration and recovery](test/e2e/agent_connection/README.md)
- Design & troubleshooting docs: [docs/](docs/)
- Development standards (for contributors and AI agents): [AGENTS.md](AGENTS.md) and [docs/agents/](docs/agents/)

## License

[Apache License 2.0](LICENSE)
