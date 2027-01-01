# Aris MaaS

**English** · [简体中文](README.zh-CN.md)

[![Build](https://github.com/hcd233/aris-maas/actions/workflows/build-and-publish.yml/badge.svg?branch=master)](https://github.com/hcd233/aris-maas/actions/workflows/build-and-publish.yml)
[![CLI](https://github.com/hcd233/aris-maas/actions/workflows/release-client.yml/badge.svg)](https://github.com/hcd233/aris-maas/releases)
[![Apache 2.0](https://img.shields.io/badge/license-Apache%202.0-blue)](LICENSE)

**A personal AI gateway for model access and coding agents.**

Give a model an alias and use it across your tools through one gateway URL. Open the console to check the estimated cost of a request, turn useful conversations into training data, or pick up a coding session on another computer.

[Try the console](https://api.lvlvko.top/web/login/) · [Preview the interface](https://api.lvlvko.top/web/#capabilities) · [Quick start](#quick-start) · [Download the CLI](https://github.com/hcd233/aris-maas/releases) · [Documentation](#documentation)

## Why Aris

| What you want to do | How Aris helps |
| --- | --- |
| Change providers without reconfiguring clients | [Bind one alias to several endpoints](#model-gateway). Aris translates protocols and can switch endpoints on failure. |
| Build a training set from useful conversations | [Filter sessions by rating, model and date](#data-and-observability). Export them as ShareGPT with tool calls and images. |
| Find a slow or expensive request | [Inspect the call audit](#call-audit-and-costs) for first-token latency, cache hits and estimated cost. |
| Pick up a project on a new computer | [Hand off a task with Memory](#hand-off-a-project-with-memory). Retrieve the notes, progress and lessons you need. |
| Keep coding away from your desk | [Connect to the original computer](#connect-to-local-codex-and-pi-sessions) and resume a native Codex or Pi session in your browser. |

[Agent workflows](#agent-workflows) · [Compare gateways](#comparison-with-similar-projects) · [Architecture](#system-architecture) · [Deployment](#deployment-and-operations) · [Development](#development)

## Quick start

**Already have an account?** [Configure a model](#configure-an-endpoint-and-model) or [send your first request](#send-your-first-request). To connect a coding tool, [install the Aris CLI](#install-the-aris-cli).

### Online demo

Explore the interactive examples on the [product page](https://api.lvlvko.top/web/). If the [login page](https://api.lvlvko.top/web/login/) offers a demo account, it gives you read-only access to the modules and sessions an administrator has enabled. Model calls require an approved personal account.

### Self-host locally

Run PostgreSQL and Redis with Docker Compose and serve the embedded console from Go. You need Docker Compose v2 with `--wait`, Go 1.26.12+, Node.js 22+ and Make.

<details>
<summary><strong>Local setup</strong> · Configure the services, start Aris and sign in</summary>

```sh
git clone https://github.com/hcd233/aris-maas.git
cd aris-maas
cp env/api.env.template env/api.env
cp env/postgresql.env.template env/postgresql.env
cp env/redis.env.template env/redis.env
```

Replace the placeholder values before starting. The database and cache publish host ports `5432` and `6379` by default. Run them on a trusted network.

- **Database and cache** — Set `POSTGRES_DATABASE` in `api.env` to the same value as `POSTGRES_DB` in `postgresql.env`. Match the database credentials and the Redis password across the files.
- **Console sign-in** — Set distinct values for `JWT_ACCESS_TOKEN_SECRET`, `JWT_REFRESH_TOKEN_SECRET` and `OAUTH2_STATE_STRING` in `api.env`. Configure a GitHub or Google OAuth app. Set its callback URL and the matching `OAUTH2_*_REDIRECT_URL` to `http://localhost:8080/web/login`.

```sh
docker volume create postgresql-data
docker volume create redis-data
docker compose -f docker/docker-compose-full.yml up -d --wait
make web-build
go run ./cmd/server database migrate
go run ./cmd/server server start --host localhost --port 8080
```

In another terminal, run `curl -fsS http://localhost:8080/ready` and open the [local console](http://localhost:8080/web/). New accounts start as `pending`. On a fresh instance, the operator must verify the first administrator's identity after sign-in, set that user's `permission` to `admin` in PostgreSQL and sign in again. The administrator can then approve other accounts in User Management.

</details>

### Configure an endpoint and model

1. Create a **Proxy API Key** in the console. Clients use it to call Aris. If a public model is already available, copy its alias and go straight to the request.
2. In Upstreams, add an API key endpoint with the provider's URL and key. This example uses an upstream that supports Chat Completions.
3. Enter the provider's model ID, set the alias to `my-chat` and enable the model.

### Send your first request

Set `ARIS_ORIGIN` to the gateway origin (`http://localhost:8080` locally, without an API path) and `ARIS_API_KEY` to the **Aris key** you just created. Replace `my-chat` if you chose an existing alias.

```sh
curl -sS "$ARIS_ORIGIN/api/openai/v1/chat/completions" \
  -H "Authorization: Bearer $ARIS_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"model":"my-chat","messages":[{"role":"user","content":"Reply with OK."}]}'
```

Read the reply in `choices[0].message.content`. Open the call audit to check the model, token count and latency. If the model is missing, call `GET /api/openai/v1/models` with the same key to check the available aliases.

### Install the Aris CLI

Download the macOS or Linux archive for your architecture (amd64 or arm64) from [Releases](https://github.com/hcd233/aris-maas/releases). Verify the matching `.sha256` file, extract `aris` and put it on your `PATH`. If you build from source with `make build-client` at the repository root, use `./aris` in the examples or add the binary to your `PATH`.

```sh
aris init --interactive
aris status
aris model export --interactive
```

Enter your service URL and Aris key, check the connection and choose the tool to configure. If you used the `/install.sh` installer, it already launched the setup wizard. To install only the [official skills](#install-aris-skills), skip all three commands.

## Model gateway

### Protocols and translation

Read each row from the **client request to the upstream protocol**. All three routes support JSON and SSE streaming. Authenticate with `Authorization: Bearer <Aris API Key>`.

| Client endpoint | Chat Completions | Responses | Messages |
| --- | :---: | :---: | :---: |
| Chat Completions · `/api/openai/v1/chat/completions` | Native | Translated | Translated |
| Responses · `/api/openai/v1/responses` | Translated | Native | Translated |
| Messages · `/api/anthropic/v1/messages` | Translated | Translated | Native |

Two more APIs use dedicated native routes. OpenAI Decisions uses `/api/openai/v1/decisions` with bearer authentication. [Google Interactions](docs/google/gateway.md) uses `/api/google/v1beta/interactions` with the Aris key in the `x-goog-api-key` header. Both require an upstream that supports the requested API.

### Endpoints and credentials

- **Provider API key** — The endpoint stores the provider URL and credentials. Clients need only an Aris key. Users manage their own endpoints, and administrators can make endpoints public.
- **Claude Code or Codex subscription** — Connect a subscription via OAuth. Aris refreshes credentials and displays usage by subscription window. The operator must first configure [`OAUTH_CREDENTIAL_KEY`](env/api.env.template). GitHub or Google sign-in to the console is separate from subscription authorization.

### Model aliases and failover

For example, bind `my-chat` to a primary and a backup endpoint. Aris looks for your own alias first, then checks public models. It groups candidates by priority and accounts for weight, remaining subscription quota and cache affinity.

Concurrency limits and circuit breakers isolate busy or failing upstreams. For retryable failures, Aris backs off and retries on the same endpoint before trying another candidate. A streaming request holds its slot while Aris reads the response.

### Export client settings

Run `aris model export --interactive` to choose models and a target tool in the terminal. Aris supports OpenCode, Claude Code, Codex, Pi, DSH, Qoder and MiniMax Code.

For scripts, replace `demo` with an enabled model alias and preview the changes with `aris model export --target pi --model demo --dry-run`. Repeat `--model` to select multiple aliases on supported tools. Use `--protocol` to override the current protocol and `--provider PATH=ID` to select a connection when a file has multiple candidates. See `aris model export --help` for accepted values.

Remove `--dry-run` to write the files. Switching protocols or removing unselected DSH models also requires `--yes`. The CLI creates a `.bak` backup of existing settings before replacing each file atomically. Credential files use mode `0600`.

## Data and observability

### Call audit and costs

Start with success rates, throughput and usage trends on the dashboard. For one request, use its trace ID to inspect the upstream status, time to first token, streaming duration and token breakdown. When model pricing is configured, Aris estimates cost at the rates in effect for that call. Request and token limits do not enforce a spending cap.

### From conversations to training data

1. **Review** — Aris groups messages and tool calls into sessions. Read a conversation, rate it or create a share link.
2. **Select** — Filter sessions by model, date and rating on the dataset page.
3. **Export** — Download a ShareGPT JSONL file with one session per line, including tool calls and inline images. Check the count against the `X-Total-Sessions` response header.

### Content and privacy

Regular proxy calls may store conversation content. Playground skips gateway session storage. Administrators can also set trigger words. When multiple rules match, the first action in this table takes precedence.

| Action | Calls upstream | Conversation content |
| --- | --- | --- |
| `deny` | No | Blocks the request |
| `capture` | No | Saves context preceding the trigger |
| `omit` | Yes | Skips session storage. The call can still be audited. |

### Runtime monitoring

The console aggregates QPS, CPU, memory, goroutines and network traffic across pods. Use `X-Trace-Id` to correlate request logs and `/metrics` to scrape Prometheus metrics for an individual instance.

## Agent workflows

Install a **skill** to let a tool look up information. Publish a **Memory** entry to carry progress to another computer. Use **Agent Connector** to work with files and sessions on the original machine. Each feature works independently.

### Aris CLI

After [installing the CLI](#install-the-aris-cli), run `aris status` to check settings and authentication, `aris version` to see the installed version and `aris update` to upgrade. You can manage memory without running the local agent.

- Commands and help default to Markdown and never prompt for missing arguments. Use `--interactive` for wizards, prompts and background update notices. `aris update` shows download progress in a terminal by default. Use `--interactive=false` to hide it.
- Agents can read the default Markdown without `--json`. Scripts can request indented JSON, for example to read the `version` field from `aris version --json`. You cannot combine `--json` with `--interactive`.
- Set `ARIS_LANG` to `en`, `zh` or `ja` to override automatic language detection.

For unattended setup, inject `ARIS_API_KEY` through your secret manager and run `aris init --host https://aris.example.com`. Replace the example URL with your trusted HTTPS service. HTTP is allowed only on loopback. Older scripts can keep `--non-interactive`. To use a dedicated memory key, also inject `ARIS_MEMORY_API_KEY` and add `--memory-key`. The CLI verifies that both keys belong to the same account before saving them.

### Install Aris skills

Aris supports 12 tools, including Codex, Claude Code and Pi. Run `aris skill list` for the full list, then `aris skill install --interactive` to select tools and destinations. Confirm the paths and reload the target tools. By default, installation uses the offline bundle included with the CLI and requires no API key.

| Official skill | Use it to | Scope |
| --- | --- | --- |
| [aris-memory](internal/client/skills/catalog/aris-memory/SKILL.md) | Check constraints, resume work or record fixes | List summaries by project and fetch entries by ID and version. Manage projects, entries and account preferences when authorized |
| [aris-cli](internal/client/skills/catalog/aris-cli/SKILL.md) | Diagnose CLI settings, authentication or an offline Agent | `aris version`, `aris status`, `aris agent status`. No config exports or process changes |

<details>
<summary>Installation scope, previews and versions</summary>

```sh
aris skill install --all --agent codex,pi --project . --dry-run
aris skills add -s aris-memory -a codex,claude-code -g --dry-run
aris skill install --all --dir ./custom-skills --version latest --dry-run
```

- `aris skills add` aliases `aris skill install`. Select the whole bundle with `--all` or name individual skills with positional arguments or `-s`. Repeat `--agent` or use comma-separated IDs. Some tools share `.agents/skills`.
- Installation defaults to the current project. Here `--project` means a **local project root**. Use `-g` for your user account, or `--dir` to write `<directory>/<name>/SKILL.md` without selecting a tool. These three scopes are mutually exclusive. Use `--dry-run` to preview paths. Once you provide the skills and destinations, omitting `--dry-run` installs directly. Replacing different content requires `--force`.
- The CLI uses its embedded `bundled` package by default. `--version latest` resolves a release tag first. Use `--version vX.Y.Z` to pin one. The installer retrieves `aris-skills.tar.gz` and `.sha256` from the same tag and verifies the checksum. Preview upgrades and rollbacks before installing the same tag.

</details>

### Hand off a project with Memory

Open `/web/memory/` in the console. Create a project and publish knowledge, tasks or engineering experience. Sign in with the same account on another device to browse the entries. Personal preferences apply across projects. Only explicitly published entries become memories. Aris never turns conversations into memories automatically or injects entries into model requests.

<details>
<summary>Hand off a task between two devices with the CLI</summary>

This example uses a project named `demo` and assumes `aris init` points to the same account on both machines. `--project` names a server-side project and is never inferred from the working directory. With all required arguments, the CLI creates projects, publishes entries, applies updates and sets preferences immediately, even without a terminal.

```sh
# On device A, skip create for an existing project.
aris project create demo --description 'Gateway demo'
aris memory publish --project demo --kind task --title 'Cache regression' --description 'Test cache invalidation' --text 'Expiry covered. Test manual eviction next.'

# Device B: select an active task and use the ID and version from the same list entry.
aris memory list --project demo --kind task --status active
aris memory get --project demo m3 --if-version 2
```

Replace `m3` and `2` with the actual ID and version. Use `aris memory update --project demo m3 --status done --if-version 2` to mark the task complete immediately. On a version conflict, list again and review the entry. For past fixes use `--kind experience`. For project knowledge use `--kind knowledge`. Omit `--status` for both.

Command arguments may appear in shell history or process listings. Use `--stdin` in place of `--text` to read up to 64 KiB from a pipe or file. To enter, preview and confirm text in a terminal, use `--interactive` in place of text arguments.

`project delete`, `memory delete` and `preference clear` require `--if-version` and an explicit choice. Preview the target with `--dry-run`, for example `aris memory delete m3 --project demo --if-version 2 --dry-run`. After checking the target, replace `--dry-run` with `--yes` to proceed. For a terminal confirmation, use `--interactive` instead.

| Command | Description |
| --- | --- |
| `aris project list --limit 10` · `aris project get demo` | List projects in your account and look up one by name |
| `aris memory quota --project demo` | Check entry counts and character usage for knowledge, tasks and experience |
| `aris preference get` · `aris preference set --text 'Reply in English' --if-version 0` | Setting preferences replaces the full text. Pass the version returned by `get`. Use 0 only when it returns 0 |

You can complete or reopen a task. Completed tasks still count toward the quota.

</details>

### Connect to local Codex and Pi sessions

Set up Codex or Pi on the target computer and use `aris init --interactive` to connect to a trusted service. **Your account can act with the local tool's file permissions. The working directory provides no sandbox isolation.** Run these commands from your workspace.

```sh
aris agent start
aris agent status
```

Once the device is online and the tool catalog has synced, open `/web/agent/connections/` in the console. Select the device, tool and workspace, then start or resume a session. Available models, reasoning levels, renaming and archiving depend on the local tool.

Closing the tab leaves tasks running. Reopen it while the device is online to catch up. `aris agent stop` interrupts tasks and disables autostart. Reconnecting never resends a prompt automatically. If the outcome is unclear, check the local session and files first.

<details>
<summary>Troubleshoot an offline device, upgrade or renew authorization</summary>

Run `aris agent logs --level warn -n 20` to see recent warnings and errors. `aris agent logs --json` returns an array. `aris agent logs --follow --json` streams one JSON object per line (JSONL).

After `aris update`, a running Agent switches to the new binary once active tasks finish. `aris agent restart` reloads the installed version without downloading it, or starts a stopped Agent. While waiting to restart, the Agent interrupts any task that produces no new events for five consecutive minutes. This limit applies only during a pending restart. Check progress with `aris agent status`. `aris agent stop` cancels a pending restart.

**Upgrading from an empty `~/.aris/agent/autostart` file requires fresh authorization.** Pause new tasks and let active tasks finish. Run `aris agent stop`, `aris update`, then `aris agent start`. If the updated Agent has already stopped, run `aris agent start` once. Changing the server address, API key, or active configuration file also requires a fresh start.

</details>

### Permissions and safety

- **API keys** — Any valid key for your account can read, change or delete all your project memory and preferences. Keep secrets out of memory.
- **Device access** — Installing a skill grants no remote access. `aris agent start` tries to install a per-user service (macOS LaunchAgent or Linux systemd user service). Archiving moves the native session locally. Gateway sessions and memory stay separate. See [local authorization](docs/superpowers/specs/2026-12-23-agent-connections-cli-design.md) and [recovery instructions](test/e2e/agent_connection/README.md).

## Comparison with similar projects

This comparison covers source code and documentation reviewed on 2026-12-28. It does not measure performance. ✅ indicates coverage, ◐ partial coverage and — no matching entry point in the material reviewed.

| Dimension | Aris | New API | LiteLLM | OmniRoute | Sub2API |
| --- | --- | --- | --- | --- | --- |
| **Cross-protocol translation** [2] | ✅ | ✅ | ✅ | ✅ | ◐ |
| **Circuit breaking / isolation / degradation** [6] | ✅ | ◐ | ◐ | ✅ | ◐ |
| **Usage metering & quota enforcement** [10] | ◐ | ✅ | ✅ | ✅ | ✅ |
| **Conversation dataset export (ShareGPT/SFT)** [13] | ✅ | — | ◐ | — | — |
| **Official skill installation and versioned distribution** [20] | ✅ Bundle / Release | ◐ Official repo | ✅ Skills Hub | ◐ Catalog | ◐ Admin skill |
| **Cross-device project memory and personal preferences** [21] | ✅ Project / account | — | ◐ User / team | ◐ API key | — |
| **Native sessions on connected devices** [22] | ✅ Device and session | — | ◐ SDK sessions | ◐ Host CLI | — |

### Choosing a gateway

- **Curating training data** — Aris lets you rate and export whole sessions in ShareGPT format. LiteLLM Lens builds evaluation cases from traces. OmniRoute can export individual call logs with payloads. These exports have different units of analysis.
- **Controlling spend** — New API and Sub2API manage quotas and subscriptions. LiteLLM supports layered budgets and OmniRoute can cap spend per key. Aris estimates cost without enforcing a spending cap.
- **Continuing work on another device** — retrieving project notes depends on memory ownership and lookup. Resuming a conversation on the original computer requires access to an online device and its existing sessions. Installing a skill alone grants no remote access.

<details>
<summary>15 more dimensions, reviewed versions and notes for all 22 rows</summary>

**Reviewed 2026-12-28** against [New API v1.0.0-rc.53](https://github.com/QuantumNous/new-api/tree/v1.0.0-rc.53) (Go / React, AGPLv3 with Section 7 terms), [LiteLLM v1.115.1](https://github.com/BerriAI/litellm/tree/v1.115.1) (Python / React, MIT and enterprise licensing), [OmniRoute v3.8.56](https://github.com/cheaper-inference/OmniRoute/tree/v3.8.56) (TypeScript / SQLite, MIT) and [Sub2API v0.2.33](https://github.com/Wei-Shaw/sub2api/tree/v0.2.33) (Go / Vue, LGPLv3). The tagged repositories are the baseline, supplemented by current official documentation and separately maintained skill repositories.

| Dimension | Aris | New API | LiteLLM | OmniRoute | Sub2API |
| --- | --- | --- | --- | --- | --- |
| **Ingress protocols** [1] | ◐ | ✅ | ✅ | ✅ | ✅ |
| **Upstream channel types (API key / subscription OAuth)** [3] | ✅ | ◐ | ✅ | ✅ | ✅ |
| **Model alias & multi-endpoint binding** [4] | ✅ | ✅ | ✅ | ✅ | ◐ |
| **Routing & scheduling** [5] | ✅ | ✅ | ✅ | ✅ | ✅ |
| **Multi-tenancy & permissions** [7] | ✅ | ✅ | ✅ | ◐ | ✅ |
| **Authentication & login** [8] | ✅ | ✅ | ✅ | ✅ | ✅ |
| **Rate limiting & concurrency** [9] | ✅ | ✅ | ✅ | ✅ | ✅ |
| **Call audit & usage stats** [11] | ✅ | ✅ | ✅ | ✅ | ✅ |
| **Conversation body persisted** [12] | ✅ | — | ◐ | ◐ | — |
| **Content safety & masking** [14] | ✅ | ✅ | ✅ | ✅ | ◐ |
| **Observability & runtime monitoring** [15] | ✅ | ◐ | ✅ | ◐ | ◐ |
| **Token compression** [16] | ✅ | — | ◐ | ✅ | — |
| **MCP / A2A** [17] | — | — | ✅ | ✅ | ◐ |
| **Deployment & horizontal scaling** [18] | ✅ | ✅ | ✅ | ✅ | ✅ |
| **Extensibility** [19] | ◐ | ✅ | ✅ | ✅ | ✅ |

#### Notes

**1 · Ingress protocols** — Aris serves Chat, Responses, Messages, Decisions and Google Interactions. This row also considers separate media generation APIs. New API, LiteLLM and OmniRoute offer several media endpoints. [Sub2API routes](https://github.com/Wei-Shaw/sub2api/blob/v0.2.33/backend/internal/server/routes/gateway.go) include image generation, edits and async jobs.

**2 · Cross-protocol translation** — Aris has three native and six translated paths across Chat, Responses and Messages, including SSE. Google is native only. New API uses RelayKit. LiteLLM and OmniRoute translate for the target provider. Sub2API conversions depend on the selected platform and endpoint.

**3 · Upstream channel types** — Aris represents Claude Code and Codex subscriptions as endpoint types. New API’s [Codex adapter](https://github.com/QuantumNous/new-api/blob/v1.0.0-rc.53/relay/channel/codex/adaptor.go) accepts subscription credentials but does not directly accept Chat Completions or Messages. [LiteLLM](https://docs.litellm.ai/docs/subscriptions), OmniRoute and Sub2API also support subscription accounts. Console OAuth is separate.

**4 · Model alias & multi-endpoint binding** — An Aris alias can bind multiple prioritized, weighted endpoints. New API uses channel mappings, LiteLLM model groups and OmniRoute combos. Sub2API [Composite Groups](https://github.com/Wei-Shaw/sub2api/blob/v0.2.33/docs/COMPOSITE_GROUPS.md) resolve the platform before selecting an account.

**5 · Routing & scheduling** — Aris filters by tenant and priority, then combines weighted ordering, subscription quota and cache affinity. New API uses weights and channel affinity, [LiteLLM Router](https://docs.litellm.ai/docs/routing) balances deployments, OmniRoute supports routing combos and Sub2API offers sticky sessions.

**6 · Circuit breaking / isolation / degradation** — Aris `Guard` combines a three-state breaker, concurrency isolation and endpoint fallback. Streaming calls hold their slots while the body is read. New API has [channel checks and automatic disabling](https://github.com/QuantumNous/new-api/blob/v1.0.0-rc.53/controller/channel-test.go), LiteLLM has cooldowns and fallback, and Sub2API has [account cooldowns and bounded failover](https://github.com/Wei-Shaw/sub2api/blob/v0.2.33/deploy/config.example.yaml). OmniRoute combines provider breakers, connection cooldown and model lockout.

**7 · Multi-tenancy & permissions** — Aris scopes private endpoints, memory and devices to the account. New API and Sub2API use users and groups. LiteLLM distinguishes organizations, teams, users and virtual keys. OmniRoute [Teams](https://github.com/cheaper-inference/OmniRoute/blob/v3.8.56/docs/guides/TEAM_COST_CENTERS.md) attribute costs while key groups control model access. This alone does not establish separate user workspaces.

**8 · Authentication & login** — Aris uses GitHub / Google OAuth2 and JWT. New API supports OIDC, passkeys and two-factor authentication. LiteLLM supports SSO. OmniRoute separates [dashboard sessions, management tokens and inference keys](https://github.com/cheaper-inference/OmniRoute/blob/v3.8.56/docs/guides/MANAGEMENT-AUTH.md). Sub2API supports [two-factor and passkey login](https://github.com/Wei-Shaw/sub2api/blob/v0.2.33/backend/internal/server/routes/auth.go).

**9 · Rate limiting & concurrency** — Aris limits requests by IP / key and protects upstream concurrency. Its [default token threshold](internal/common/constant/ratelimit.go) of 100 million TPM rarely binds. New API supports model request limits, LiteLLM and OmniRoute support request and token limits, and Sub2API also caps concurrency per user and account.

**10 · Usage metering & quota enforcement** — Aris estimates cost from pricing at call time without blocking on balances. New API and Sub2API settle against quotas or subscriptions. [LiteLLM budgets](https://docs.litellm.ai/docs/proxy/proxy_budget) can cover the proxy, a team or a key. [OmniRoute](https://github.com/cheaper-inference/OmniRoute/blob/v3.8.56/docs/guides/USAGE_QUOTA_GUIDE.md) separates warning thresholds from hard limits returning 429. Budget checks do not guarantee zero overshoot under concurrency.

**11 · Call audit & usage stats** — Aris records tokens, time to first token, streaming duration, upstream status, trace ID and estimated cost per call. For the other projects, see [New API usage logs](https://docs.newapi.ai/en/docs/guide/console/usage-log), [LiteLLM cost tracking](https://docs.litellm.ai/docs/proxy/cost_tracking), [OmniRoute usage records](https://github.com/cheaper-inference/OmniRoute/blob/v3.8.56/docs/guides/USAGE_QUOTA_GUIDE.md) and [Sub2API UsageLog](https://github.com/Wei-Shaw/sub2api/blob/v0.2.33/backend/ent/schema/usage_log.go).

**12 · Conversation body persisted** — Full credit requires reading back a complete conversation. Aris aggregates messages and tool calls by session, excluding `omit` and Playground requests. LiteLLM can [retain requests and responses](https://docs.litellm.ai/docs/proxy/ui_logs), and OmniRoute [call logs](https://github.com/cheaper-inference/OmniRoute/blob/v3.8.56/docs/frameworks/LOG-EXPORT.md) can include payloads. New API usage logs and Sub2API prompt audit events alone do not establish full conversation retention.

**13 · Conversation dataset export** — Aris filters by rating, model and time, then streams one ShareGPT conversation per SSE message with tool calls and inline images. [LiteLLM Lens](https://docs.litellm.ai/docs/proxy/lens/datasets) creates evaluation datasets from traces. General log forwarding is not a training dataset export.

**14 · Content safety & masking** — Aris supports `deny`, `omit` and `capture` plus restricted Demo views. New API supports [redaction and moderation](https://docs.newapi.ai/en/docs/guide/feature-guide/admin/request-processing). [LiteLLM](https://docs.litellm.ai/docs/proxy/guardrails/quick_start) and [OmniRoute](https://github.com/cheaper-inference/OmniRoute/blob/v3.8.56/docs/security/GUARDRAILS.md) offer PII and prompt injection controls. Sub2API exposes [content moderation and prompt audits](https://github.com/Wei-Shaw/sub2api/blob/v0.2.33/backend/internal/server/routes/admin.go). These do not establish general payload masking.

**15 · Observability & runtime monitoring** — Aris provides cross-pod metrics and Prometheus. LiteLLM exposes [Prometheus metrics](https://docs.litellm.ai/docs/proxy/prometheus). For the other projects we found New API performance statistics, [OmniRoute monitoring and audit views](https://github.com/cheaper-inference/OmniRoute/blob/v3.8.56/docs/architecture/MONITORING_SECTIONS.md) and Sub2API operations dashboards. A dashboard alone does not establish equivalent metrics coverage.

**16 · Token compression** — Aris compresses tool output before forwarding. OmniRoute offers [multiple compression engines and combinations](https://github.com/cheaper-inference/OmniRoute/blob/v3.8.56/docs/compression/COMPRESSION_ENGINES.md). LiteLLM exposes the [SDK prompt compression function](https://docs.litellm.ai/docs/completion/prompt_compression). Image resizing, HTTP compression and prompt caching do not count.

**17 · MCP / A2A** — LiteLLM offers MCP and [A2A gateways](https://docs.litellm.ai/docs/a2a). [OmniRoute](https://github.com/cheaper-inference/OmniRoute/blob/v3.8.56/docs/frameworks/AGENT_PROTOCOLS_GUIDE.md) serves both protocols. Sub2API offers an opt-in [management MCP server with OAuth](https://github.com/Wei-Shaw/sub2api/blob/v0.2.33/docs/mcp.md). General plugins and Aris device polling are neither MCP nor A2A.

**18 · Deployment & horizontal scaling** — Aris shares state via PostgreSQL and Redis. New API nodes share a database and auth secrets. [LiteLLM](https://docs.litellm.ai/docs/proxy/deploy) documents Helm and autoscaling. [OmniRoute](https://github.com/cheaper-inference/OmniRoute/blob/v3.8.56/docs/architecture/cluster-decisions.md) supports multiple replicas. Shared vector state requires additional setup. [Sub2API configuration](https://github.com/Wei-Shaw/sub2api/blob/v0.2.33/deploy/config.example.yaml) calls for affinity for temporary media held in one instance’s memory.

**19 · Extensibility** — Aris uses models.dev imports and Fx wiring. Skills run on the client. New API supports JavaScript plugins, LiteLLM supports [custom callbacks](https://docs.litellm.ai/docs/observability/custom_callback), OmniRoute has a plugin marketplace and Sub2API supports [versioned plugin manifests](https://github.com/Wei-Shaw/sub2api/blob/v0.2.33/docs/PLUGIN_DEVELOPMENT.md).

**20 · Official skill installation and versioned distribution** — This row checks installation of official `SKILL.md` files into external tools and user-facing version distribution. Source files or a catalog alone count as partial support. Aris offers offline or checksum-verified release bundles. LiteLLM [Skills Hub](https://docs.litellm.ai/docs/skills_gateway) supports installation and [version management](https://docs.litellm.ai/docs/skills_gateway/api). New API distributes [official skills](https://github.com/QuantumNous/skills) via `npx skills add`. OmniRoute’s [Agent Skills catalog](https://github.com/cheaper-inference/OmniRoute/blob/v3.8.56/docs/frameworks/AGENT-SKILLS.md) is distinct from its [in-gateway Skills runtime](https://github.com/cheaper-inference/OmniRoute/blob/v3.8.56/docs/frameworks/SKILLS.md). Sub2API ships [sub2api-admin](https://github.com/Wei-Shaw/sub2api/blob/v0.2.33/skills/sub2api-admin/SKILL.md) in its source tree.

**21 · Cross-device project memory and personal preferences** — Aris Web and CLI share explicitly published knowledge, tasks and experience per project, plus account-wide preferences. General memory without evidence of both project partitions and shared preferences counts as partial support. LiteLLM supports [user or team memory](https://docs.litellm.ai/docs/memory_management) and [personal preferences](https://docs.litellm.ai/docs/proxy/memory). OmniRoute [persistent memory](https://github.com/cheaper-inference/OmniRoute/blob/v3.8.56/docs/frameworks/MEMORY.md) is scoped by API key and can extract and inject context. The account routes reviewed for [New API](https://github.com/QuantumNous/new-api/blob/v1.0.0-rc.53/router/api-router.go) and [Sub2API](https://github.com/Wei-Shaw/sub2api/blob/v0.2.33/backend/internal/server/routes/user.go) did not expose an equivalent project memory interface.

**22 · Native sessions on connected devices** — Full coverage means selecting an online device in a browser, discovering existing native sessions, continuing one and catching up on events. Aris connects Codex / Pi via a local daemon. [LiteLLM Harness](https://docs.litellm.ai/docs/harness/sessions) resumes SDK-managed [sandbox sessions](https://docs.litellm.ai/docs/harness/sandboxes). [OmniRoute ACP](https://github.com/cheaper-inference/OmniRoute/blob/v3.8.56/docs/frameworks/ACP.md) can launch CLIs on the server host. [Remote Mode](https://github.com/cheaper-inference/OmniRoute/blob/v3.8.56/docs/guides/REMOTE-MODE.md) lets a local CLI manage a remote gateway. Both cover part of the workflow. [New API’s Codex configuration](https://docs.newapi.ai/en/docs/apps/codex-cli) and Sub2API sticky routing do not confer control over device sessions.

</details>

## System architecture

### System overview

Fiber and Huma route requests to application use cases. The domain defines ports, infrastructure implements storage and upstream access, and Fx manages wiring and lifecycle. Skills live on the client. Only commands that contact Aris use its API. [Archify source](docs/diagrams/archify/01-system-overview.architecture.json)

```mermaid
flowchart TB
    Skills["aris-memory / aris-cli"] -->|Manage memory or diagnose the client| CLI["aris CLI"]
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

### Tech stack

| Layer | Technology |
| --- | --- |
| Backend | Go 1.26.12 · Fiber v3 · Huma v2 · Cobra · Viper · Uber Fx |
| Data | PostgreSQL + GORM (sessions, project memory and preferences) · Redis (cache, limits, Cron locks, device catalogs and task replay) · SQLite (tests) · Pond worker pools |
| Client | `aris` CLI · embedded `SKILL.md` files · local daemon · Codex app-server / Pi RPC · task event uploads |
| Observability | Zap + Lumberjack · Tencent Cloud CLS · Prometheus · fgprof · `X-Trace-Id` request tracing |
| Frontend | Next.js 16 (App Router) · React 19 · TypeScript · Tailwind CSS 4 · Base UI/shadcn · Recharts · Mermaid |
| Delivery | Frontend static assets gzip pre-compressed + `embed.FS` embedding · Docker multi-stage build (Distroless nonroot) · Docker Compose · Kubernetes · GitHub Actions |

### Request path

API-key auth → request/token rate limits → trigger words → candidate resolution → protocol conversion → Guard / retry / fallback → upstream. Chat, Responses and Messages have nine forwarding paths (three native, six translated), with separate native paths for Decisions and Google Interactions. JSON / SSE responses return synchronously. Session and audit work is only handed off at completion. [Interactive HTML](docs/diagrams/archify/aris-arch-03.html)

![LLM proxy path](docs/diagrams/archify/aris-arch-03.gif)

### Architecture diagrams

The overview and request path above are diagrams 01 and 03. The numbers below match the [Archify sources](docs/diagrams/archify/).

<details>
<summary>02, 04–05 · Authentication, routing and subscription OAuth</summary>

**02 · Access partitions & authentication**

Public and authenticated web routes are separate. The browser uses its login session for memory and devices. The CLI sends a bearer API key. The daemon also presents a device credential. Proxy authentication depends on the protocol. Ops serves probes, metrics and the installer. [Archify source](docs/diagrams/archify/02-access-authentication.architecture.json)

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

**04 · Upstream scheduling & resilience**

Aliases resolve through the private tenant → public pool → optional legacy shared pool, then use priority tiers, A-Res weighting, quota-aware ordering of subscription accounts, and cache-aware affinity. Guard uses stable, redacted keys such as `BaseURL|first8(sha256(APIKey))` for API-key endpoints and `BaseURL|oauth:{endpointID}` for subscriptions. Same-endpoint backoff precedes cross-endpoint fallback. The SSE lease covers the full body, retaining its slot and reporting mid-stream failures. [Interactive HTML](docs/diagrams/archify/aris-arch-04.html)

![Upstream scheduling and resilience](docs/diagrams/archify/aris-arch-04.gif)

**05 · Subscription OAuth lifecycle**

Claude Code / Codex accounts bind through PKCE and one-time state. The verifier stays server-side, while the endpoint and AES-256-GCM credential are created in one transaction. Request-path refresh uses a 3-minute skew, and the maintenance Cron refreshes proactively and probes quota with 30-minute throttling. Authorization, refresh, probing, and model calls can share `OAUTH_SUBSCRIPTION_PROXY`. Token rotation does not reset breaker identity. Quota snapshots can reorder subscription endpoints within a priority tier. [Interactive HTML](docs/diagrams/archify/aris-arch-05.html)

![Subscription OAuth credential lifecycle](docs/diagrams/archify/aris-arch-05.gif)

</details>

<details>
<summary>06–08 · Session ownership, storage and dataset export</summary>

**06 · Session & content model**

Gateway sessions belong to an `api_key_id`. Messages and tools deduplicate by checksum and images by SHA-256. Merging continuations preserves IDs, ratings and shares. Memory stores only explicit publications. Local tools own native sessions. The three stores do not share IDs or access rights. [Archify source](docs/diagrams/archify/06-session-data-model.architecture.json)

```mermaid
flowchart TB
    Proxy["Model traffic"] --> Session["Gateway session"] --> Export["Rate, share, export to ShareGPT"]
    Publish["Confirm in Web / CLI"] --> Account["Account Memory"]
    Account --> Project["Per project: knowledge, tasks, experience"]
    Account --> Pref["Personal preferences across projects"]
    Tool["Local Codex / Pi"] --> Native["Native history and archive"]
    Tool -->|Daemon events| Replay["Redis tasks and limited replay"]
```

**07 · Asynchronous persistence**

`MessageStoreTask`, `ModelCallAuditTask`, and `DemoAccessAuditTask` share the bounded `Pond storePool` but keep distinct persistence paths. The session transaction neutralizes forged references, externalizes images, locks references, and deduplicates by checksum before post-commit prefix merging. Audits record the final outcome with four token dimensions, two latency phases, upstream status, and estimated cost. [Interactive HTML](docs/diagrams/archify/aris-arch-07.html)

![Asynchronous tasks and persistence data flow](docs/diagrams/archify/aris-arch-07.gif)

**08 · Images & dataset export**

Client-supplied `aris-blob:` references are downgraded to text. Valid base64 images receive server-generated ImageRefs and move through pending / uploaded states across PostgreSQL and S3-compatible storage. Session details and export share ImageReader. Export filters by API-key ownership, sends one ShareGPT object per SSE message, restores images as base64, and uses `X-Total-Sessions` for completeness checks. [Interactive HTML](docs/diagrams/archify/aris-arch-08.html)

![Image externalization and dataset export data flow](docs/diagrams/archify/aris-arch-08.gif)

</details>

<details>
<summary>09–12 · Permissions, trigger words, monitoring and jobs</summary>

**09 · Permissions, ownership & Demo**

`pending < demo < user < admin`. Demo access is audited and limited by module allowlists and session restrictions or masking. Only users and admins can use Memory and Agent Connector, and only for their own account. Memory checks identity, versions and quotas in a transaction. Agent authorization is rechecked on delivery and event upload. [Archify source](docs/diagrams/archify/09-access-governance.architecture.json)

```mermaid
flowchart LR
    Who{"Account role"} -->|pending| Wait["Await approval"]
    Who -->|demo| Demo["Allowlists and masking"]
    Who -->|user / admin| Own["Verify account ownership"]
    Own -->|Own data| Memory["Project memory and preferences"]
    Own -->|Online device and valid catalog| Agent["Native sessions and replay"]
    Demo --> Block["No memory or device access"]
```

**10 · Trigger-word hot reload**

Database changes drive full Aho-Corasick rebuilds through `Publish(trigger:changed)`, `INCR(trigger:version)`, 2-second polling, and a 5-minute fallback. `deny` returns a protocol-native refusal, `omit` skips session storage only, and `capture` saves prior context without calling upstream. Mixed hits resolve as deny > capture > omit. [Interactive HTML](docs/diagrams/archify/aris-arch-10.html)

![Trigger-word hot reload](docs/diagrams/archify/aris-arch-10.gif)

**11 · Logs, audits & runtime metrics**

Structured logs flow to CLS with `X-Trace-Id`, model calls reach PostgreSQL audits through Pond, and each Prometheus Registry snapshots to Redis every 5 seconds. Monitor currently shows QPS / CPU / memory / goroutines / network, while `/metrics` reads the local Registry through `promhttp.Handler`. [Interactive HTML](docs/diagrams/archify/aris-arch-11.html)

![Logs, audits, and runtime metrics](docs/diagrams/archify/aris-arch-11.gif)

**12 · Background jobs**

`CronManager` supports hot reload and manual runs. Redis locks coordinate execution across pods. The registry covers terminal cleanup, soft-delete purge, Think extraction, trigger-hit sync, blob retries, OAuth maintenance and model health probes. Prefix merging runs after session commits. Local Agents poll for tasks independently of Cron. [Archify source](docs/diagrams/archify/12-cron-execution.workflow.json)

```mermaid
flowchart LR
    Admin["Console"] -->|Configure or run| Cron["CronManager"]
    Cron -->|cron:reload| Peers["Other pods"]
    Cron --> Lock["Redis lock"] --> Job["Run enabled job"] --> Audit["CronCallAudit"]
```

</details>

<details>
<summary>13–16 · Web interactions, builds, releases and shutdown</summary>

**13 · Web frontend runtime**

Next.js statically exports the console. `src/lib` handles backend access. Memory loads entries by ID and version. Connections reads SSE events, resuming after the last applied sequence on a short disconnect or replaying from zero on a fresh page. Reads stop when the device goes offline. Resuming never resubmits a prompt. Playground, runtime activity and dataset export also use SSE. The browser saves datasets as JSONL. [Archify source](docs/diagrams/archify/13-web-frontend.architecture.json)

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
    A-->>W: SSE event stream
    W->>A: Resume online after last applied sequence
    A-->>W: Return only subsequent events
```

**14 · Frontend build & embedded delivery**

`next build` emits `/web` assets, `make web-build` copies and pre-compresses each file with `gzip -9`, and `embed.FS` ships them in the server binary. `/web/*` negotiates gzip explicitly, returns 404 for missing assets, and falls back to `index.html` for pages. The export includes one Maple Mono Latin subset. Chinese and Japanese use system fonts. [Interactive HTML](docs/diagrams/archify/aris-arch-14.html)

![Frontend build and embedded delivery](docs/diagrams/archify/aris-arch-14.gif)

**15 · Deployment & release**

The server build embeds the web assets and publishes a linux/amd64 image to GHCR. Rolling deployments use the image digest and check `/health` and `/web/`. A version tag also starts a separate client release. All four CLI builds and the official skill bundle come from that tag. [Archify source](docs/diagrams/archify/15-deploy-topology.architecture.json)

```mermaid
flowchart TB
    Server["Server build"] --> GHCR["GHCR image"] -->|Digest| K8s["Kubernetes rollout"]
    Catalog["Official SKILL.md catalog"] --> CLI["Four aris CLI builds"]
    Catalog --> Pack["aris-skills.tar.gz + SHA-256"]
    CLI -->|Offline by default| Install["aris skill install"]
    Pack -->|Select and verify release| Install
    Install --> Target["Project, user or custom directory"]
```

**16 · Graceful shutdown**

The 480-second pod grace period includes a 10-second `preStop`. On SIGTERM the server rejects new work, stops Cron and drains requests before closing HTTP and its worker pools. Fx limits shutdown to 450 seconds. For the local daemon, `aris agent restart` waits for active tasks, whereas `aris agent stop` interrupts them. [Archify source](docs/diagrams/archify/16-graceful-shutdown.workflow.json)

```mermaid
flowchart TB
    Sig["Server SIGTERM"] --> Drain["Reject new work and stop Cron"] --> Wait["Drain 300s + 30s for cancellation"]
    Wait --> HTTP["Close HTTP"] --> Pool["Stop pools and metrics"] --> DB["Flush logs, stop trigger sync, close DB and Redis"]
    Local["Local aris Agent"] -->|restart| Finish["Wait for tasks, then restart"]
    Local -->|stop| Stop["Interrupt tasks and disable autostart"]
```

</details>

## Deployment and operations

### Configuration and dependencies

The server reads [`env/api.env`](env/api.env.template). Configure PostgreSQL, Redis, JWT secrets and console OAuth. For subscription endpoints, generate and back up `OAUTH_CREDENTIAL_KEY` as described in the template. Losing the key requires reauthorizing subscriptions. Optionally configure S3-compatible storage for session images.

### Docker Compose

| Use case | Configuration | Requirements |
| --- | --- | --- |
| Local dependencies | [docker-compose-full.yml](docker/docker-compose-full.yml) | Runs PostgreSQL and Redis only. See [local setup](#self-host-locally) for external volumes and running Aris from source. |
| Single-host server | [docker-compose-single.yml](docker/docker-compose-single.yml) | Requires `IMAGE_TAG`, `env/api.env`, the external `1panel-network` network and database and cache access from the containers. The API starts after migration on host port `7070`, mapped to `8080`. |
| Development instance | [docker-compose-dev-single.yml](docker/docker-compose-dev-single.yml) | Reads `env/api-dev.env` and publishes host port `7060`. |

Adapt both server templates to the image. The [current image](docker/dockerfile) already sets `/app/aris-maas` as its entrypoint. Pass only the subcommand and arguments in `command`. The runtime image lacks `curl`. Replace the template's health check or probe `/health` and `/ready` from outside the container.

### Kubernetes and releases

Replicas share PostgreSQL for durable memory and Redis for device catalogs, tasks and replay events. The [Kubernetes manifests](k8s/) configure rolling updates and a shutdown grace period. Check readiness at `/ready` and streaming at `/ssehealth`.

The [server workflow](.github/workflows/build-and-publish.yml) publishes images to GHCR and rolls them out by digest. Tags matching `v*.*.*` also trigger the [client release](.github/workflows/release-client.yml) with four CLI builds, `aris-skills.tar.gz`, the legacy `aris-memory-skill.tar.gz` bundle and SHA-256 checksums.

## Development

### Local development

Follow the [local setup](#self-host-locally) to start the service. Run the frontend separately at `http://localhost:3000`. To embed changes, run `make web-build` from the repository root and rebuild or rerun the server.

```sh
cd web
npm ci
npm run dev
```

### Project structure

<details>
<summary>View the project tree</summary>

```text
cmd/server        Server entry (start / database migrate / object migrate)
cmd/lint          Convention and static-analysis entry
cmd/client        aris CLI (model settings, skills, projects, memory, preferences and Agent connections)
internal/
  router/         Route registration (Huma Operation + middleware binding)
  handler/        HTTP adaptation layer
  application/    Use cases (identity / session / llmproxy / memory / agentconnection / ...)
  client/         aris client implementation
    i18n/locales/ English, Simplified Chinese and Japanese CLI messages
    skills/       Resolve, verify and install bundles. Catalog/ contains official SKILL.md files
    memory/       Read and write projects, memory and preferences. Handle interactive confirmation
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

</details>

### Build, test and lint

Run these commands at the repository root.

| Command | Description |
| --- | --- |
| `make build` | Production build of server + four-platform `aris` client |
| `make build-server` / `make build-client` / `make build-client-all` | Build the server, the local CLI or all four CLI targets |
| `make web-build` | Build the frontend in `internal/web/dist` and pre-compress assets with gzip |
| `make test` / `make test-cover` | Full test suite / coverage report |
| `make lint` | Custom convention lint (`lint conv`) + static checks (vet/staticcheck/golangci-lint) |
| `make web-lint` / `make web-format` | Full frontend checks / Prettier formatting |
| `make fgprof` | Pull a remote fgprof profile and open the flame graph |

[`cmd/server`](cmd/server/) provides `server start`, `database migrate` and `object migrate`. [`cmd/lint`](cmd/lint/) runs convention checks and static analysis.

### API overview

Development environments expose [`/docs`](http://localhost:8080/docs) and [`/openapi.json`](http://localhost:8080/openapi.json). Production disables both. The console uses a JWT. Model clients and the CLI use Aris API keys. See the [model gateway](#model-gateway) for protocol routes and translation.

<details>
<summary>API routes and authentication</summary>

| Prefix | Auth | Description |
| --- | --- | --- |
| `/api/openai/v1` · `/api/anthropic/v1` | Bearer API key | Chat Completions, Responses, Decisions, Messages, token counting and model lists |
| `/api/google/v1beta` | `x-goog-api-key` | [Native Google Interactions](docs/google/gateway.md) |
| `/api/cli/v1/model/list` · `/api/cli/v1/aris/client/check` | Bearer API key | List available models and check the client key |
| `/api/cli/v1/project` · `/api/cli/v1/preference` | Bearer API key | List and manage projects. Read, set or clear account-wide preferences |
| `/api/cli/v1/memory` | Bearer API key | List entries, read by version, publish, update, delete, check quota or retrieve creation receipts. Only the CLI has `/identity` |
| `/api/web/v1/memory` | JWT, owner only | [Memory management](docs/superpowers/specs/2026-12-28-web-memory-design.md) shares data with the CLI. Web nests `/project` and `/preference` under this prefix |
| `/api/cli/v1/agent` | Bearer API key + `X-Aris-Device` | [Daemon](internal/router/agent.go) operations include `register`, `report`, `poll`, `event`, `offline` |
| `/api/web/v1/agent` | JWT, owner only | Devices, catalog, task submission and lookup. `GET /task/stream` resumes SSE events with `after` |
| `/api/web/v1/oauth2` · `/token` | Public (rate-limited) | OAuth2 login/callback, token refresh |
| `/api/web/v1/user` | JWT | Profile. Admins can list, approve/demote, and delete users |
| `/api/web/v1/apikey` · `/session` · `/dataset` | JWT + owner isolation | API keys, sessions/sharing, dataset export |
| `/api/web/v1/endpoint` · `/model` · `/upstream` | JWT (user-level multi-tenancy) | Endpoints, models (per user, with admin filtering and creation on behalf of users), aggregated upstream view |
| `/api/web/v1/trigger` · `/cron` · `/audit/cron` · `/metrics` | JWT + admin | Trigger words, Cron management/triggering, Cron audit, runtime metrics |
| `/api/web/v1/audit` | JWT | Model-call audit & statistics (admins see global) |
| `/health` `/ready` `/ssehealth` `/metrics` `/install.sh` | Public | Probes, Prometheus metrics, `aris` client install script |

</details>

## Documentation

- **Model protocols** — [OpenAI](docs/openai/) · [Anthropic](docs/anthropic/) · [Google Interactions](docs/google/gateway.md)
- **Architecture** — [Diagrams](#architecture-diagrams) · [Archify sources](docs/diagrams/archify/) · [Domain glossary](CONTEXT.md)
- **Official skills** — [installation targets and paths](docs/superpowers/specs/2026-12-27-aris-skill-install-design.md) · [release catalog](internal/client/skills/catalog/)
- **Memory** — [web management and permissions](docs/superpowers/specs/2026-12-28-web-memory-design.md) · [CLI examples](internal/client/skills/catalog/aris-memory/SKILL.md) · [shared routes](internal/router/memory.go)
- **Agent Connector** — [native models and messages](docs/superpowers/specs/2026-12-25-agent-connections-models-messages-design.md) · [autostart](docs/superpowers/specs/2026-12-25-agent-autostart-design.md) · [integration and recovery](test/e2e/agent_connection/README.md)
- **Design & troubleshooting docs** — [docs/](docs/)
- **Development standards (for contributors and AI agents)** — [AGENTS.md](AGENTS.md) and [docs/agents/](docs/agents/)

## License

[Apache License 2.0](LICENSE)
