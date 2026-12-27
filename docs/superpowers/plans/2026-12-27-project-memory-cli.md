# Aris 项目记忆实施计划

> **执行说明**　已按 Superpowers Native 在独立工作树实施，采用一次全分支独立评审。下文保留原任务拆分和测试设计，勾选表示已验证对应行为。部分测试合并到了同一套用例，尚未实测的范围见文末及[验收记录](../specs/2026-12-27-project-memory-cli-design.md#本地验收记录)。

**目标**　用户在一台设备上明确发布项目记忆，另一台设备的 Agent 通过名称、描述与更新时间选中正确的记录，仅拉取这一条正文。

**架构**　现有 API Key 确认身份，服务端按用户和项目名限定范围。项目、记忆与偏好存入 PostgreSQL。CLI 负责文本输入和本地确认，Skill 用 `list` 和 `get` 控制读取量。Web 仅增加 Key 权限编辑。

**技术栈**　Go 1.25.1、Fiber v3、Huma、Fx、GORM、PostgreSQL、Sonic、Cobra、Next.js、Vitest。

**设计依据**　[项目记忆 V2.3](../specs/2026-12-27-project-memory-cli-design.md)，基线 `cf2f1caa`。先读设计与本计划。交付范围为 P0 和 P1。原生会话、网关采集和模型请求链路保持现状。

## 全局约束

- 身份取自已验证的 Key。有效项目按 `(user_id, name)` 唯一，去首尾空白，保留内部空格与大小写。项目名 1–64 字符，项目描述 1–200 字符。每次项目记忆操作显式传 `--project`，服务端也必验。不推断目录、默认项目或项目 ID。
- 项目知识 `knowledge` 为 20 条、单条 1,000、共 12,000 字符。任务 `task` 为 10 条、单条 2,000、共 12,000。工程经验 `experience` 为 50 条、单条 1,200、共 30,000。已完成任务仍占额度。每用户偏好仅 1 份、最多 1,000 字符，独立读写。
- 全部项目记忆必须有 `title`（名称，1–80）、`description`（描述，1–120）和非空 `body`。三者相加计 Unicode 码点。项目描述单独限长。更新时缺省字段保持不变，空白字段不能清空必填值。拒绝无效 UTF-8，统一换行为 LF 后各字段去首尾空白。
- 更新时间和版本由服务端生成，DTO 时间用 `time.Time`，输出 UTC RFC 3339。只改描述或任务状态算更新。等值更新、读取、重放都不刷新时间。对外条目 ID 是 `m` 加正整数内部 ID，按数值排序且永不复用。项目版本跨同名重建不复用。只保留当前正文。
- 目录默认 10 条、可选 1–20 条。记忆列表只列名称、描述、类型、ID、版本、更新时间及任务状态。未选中条目的正文不得出现在列表、错误或日志。偏好只随显式偏好请求返回。
- 只在指定 worktree 实施。按仓库 `docs/agents/workflow.md` 先加载必需的 Go skill，用 `use-modern-go` 的 `list` 核对版本，按文件加载 Fx、Huma、Cobra 等专项规则。代码探索用 CodeGraph，跨文件语义重构用 Serena。按 `docs/agents/go-backend.md` 使用调用方 context、`ierr`、具名 DTO、Sonic、标准库 testing。禁止用定时休眠协调并发。
- 沿用 `.worktrees/project-memory-mcp-2026-12-26`。前端任务前从主工作区执行 `rtk python3 script/worktree.py deps .worktrees/project-memory-mcp-2026-12-26`。测试所需的 embed 占位按仓库工作流补齐，不能覆盖已有构建产物。命令按仓库约定给出 `rtk` 前缀，若当前环境没有该程序则直接执行后面的原命令。
- 测试只用隔离的本机数据、测试 HOME、临时 PostgreSQL schema、miniredis 和假 HTTP 服务。各任务先跑指定命令观察预期失败，最小实现后原样复跑，要求全部通过、目标用例零跳过。环境错误不算预期失败。每项以差异检查和评审收尾，未获得提交指令不创建 Git 提交、推送或部署。

## 评审重点

| 编号 | 容易遗漏的情况 | 必须满足的结果 | 对应任务 |
|---|---|---|---|
| R1 | 两条同名记忆，较旧一条的描述更符合任务 | 目录能区分，Agent 只取相关 ID，时间仅作辅助 | 6、11 |
| R2 | 仅描述增加一个组合字符，分区正好满额 | 拒绝越限，原内容、时间、版本均不变 | 1、5 |
| R3 | 预览后另一设备删除并同名重建项目 | 旧游标、旧版本与未决请求不能操作新项目 | 4、5、10 |
| R4 | Key 权限刚降级，缓存还持有旧授权 | 直接 HTTP 和 CLI 均拒绝越权写入，管理员也不能代改他人权限 | 2、3、7 |
| R5 | Agent 能读取 stdout，用户把输出重定向到日志 | 草稿和预览只到独立终端，拒绝和取消时不上传 | 9、10 |

## 文件布局和实施顺序

| 交付单元 | 主要路径 | 责任 |
|---|---|---|
| 1–3 | `internal/domain/memory/`、`internal/infrastructure/database/`、现有 apikey 应用及 Web 页面 | 定义字段、迁移、授权和管理入口 |
| 4–6 | `internal/infrastructure/repository/`、`internal/application/memory/` | 事务内复核、项目与偏好、发布与并发、目录与详情 |
| 7 | `internal/dto/`、`internal/handler/`、`internal/router/`、`internal/bootstrap/` | 暴露 CLI API，验证真实鉴权链 |
| 8–10 | `internal/client/`、`cmd/client/` | 独立凭据、读取、确认、崩溃恢复 |
| 11–12 | `internal/client/skills/catalog/aris-memory/`、`test/e2e/memory/`、`.github/workflows/release-client.yml` | Skill、独立分发、跨设备验收 |

任务 1 → 2，随后 3 和 4 可并行。4 → 5 → 6 → 7 → 8 → 9 → 10 → 11。任务 12 等待两条线完成。下文接口使用类型简写，`ctx` 均为首参 `context.Context`。测试断言用契约示例表达。路径从工作树根计算。

### 任务 1　定义文本、时间和配额规则

**文件**　新建 `internal/domain/memory/record.go`、`internal/domain/memory/quota.go`、`internal/common/constant/memory.go`、`internal/common/enum/memory.go`、`test/unit/memory/rules_test.go`。更新 `CONTEXT.md` 的项目、记忆、偏好术语。

**接口**　`memory.Project{Name, Description string, Version int64, UpdatedAt time.Time}`。`EntryMeta{ID string, Kind enum.MemoryKind, Title, Description string, Status enum.TaskStatus, Version int64, UpdatedAt time.Time}`。`Entry{EntryMeta, Body string}`。`Text{Title, Description, Body string}`。`Usage{Count, Chars int}`。输出 `NormalizeProject(name, description string) (Project, error)`、`NormalizeText(input Text) (Text, error)`、`Text.Chars() int`、`CheckQuota(kind enum.MemoryKind, used Usage, before, after *Text) (Usage, error)`。

- [x] 写表驱动测试，覆盖三分区的条数、单条、累计边界和 R2。精确断言如下。

```text
TestTextRules         " A ", "é", "甲\r\n乙" → "A", "é", "甲\n乙" → 6 码点
TestDescriptionLimits 项目 200 / 201、记忆 120 / 121 → 成功 / 拒绝，纯空白也拒绝
TestQuotaDelta        task(9,11200) + 950 → totalChars, remaining=800, overBy=150
TestQuotaDelta        task(9,11200) 1000 → 1500 → (9,11700)
TestQuotaAtCapacity   task(10,12000) 缩短 1 → (10,11999)，新增仍因条数失败
```

- [x] 运行 `rtk go test -count=1 ./test/unit/memory`，确认缺少规则或边界断言失败。
- [x] 在 `internal/common/enum/memory.go` 定义 `MemoryKind`、`TaskStatus`、`MemoryAccess` 三个字符串类型，值分别为三类分区、active/done 和 off/read/write。实现上述接口。空旧值表示新建，空新值表示删除。校验顺序固定为字段、单条、条数、累计。返回安全的 `QuotaViolation{Kind, Dimension, Used, Delta, Limit, Remaining, OverBy}`，禁止附带输入。非法类型及非任务携带状态均拒绝。
- [x] 复跑任务 1，全部通过。核对之前的 54,000 仍是单项目三类记忆总上限。

### 任务 2　落库并建立授权边界

**文件**　新建 `internal/infrastructure/database/model/memory.go`、`internal/infrastructure/database/memory.go`、`internal/domain/memory/store.go`、`internal/infrastructure/repository/memory_access.go`、`test/e2e/memory/postgres_test.go`、`test/e2e/memory/access_test.go`。修改 `internal/infrastructure/database/model/base.go` 的 Models、`internal/infrastructure/database/model/proxy_api_key.go`、`internal/infrastructure/database/postgresql.go` 的 AutoMigrate、`internal/common/constant/sql.go`。

**接口**　`memory.Actor{UserID, KeyID uint}`，`Identity{UserID uint, MemoryAccess enum.MemoryAccess}`。仓储 `NewMemoryStore(db *gorm.DB) memory.Store`，`Identity(ctx, actor Actor) (Identity, error)`。`Store` 的首次提交只要求 `Identity`，任务 4–6 随各自实现扩大接口。同一仓储私有方法 `withAccess(ctx, actor memory.Actor, required enum.MemoryAccess, work func(*gorm.DB) error) error` 使用当前事务。

- [x] 写 `TestMemoryMigration` 与 `TestMemoryAccess`。通过 `ARIS_MEMORY_TEST_DSN` 传入隔离本地测试库的键值格式连接串。每个用例使用独立 schema 和连接级 search_path，结束清理该 schema。测试账号需要在测试库的 public schema 中创建 `pg_trgm` 的权限。

```text
两次 AutoMigrate → 旧 Key 和新 Key 默认 off，旧 Key 的代理能力不变
actor.UserID=0 | Key 属于他人 | 已撤销 | pending | demo → 拒绝
off → 仅身份自查，read → 读，write → 读写
缓存命中后将 write 改为 read → 下一次写失败，项目行不变
```

- [x] 运行 `rtk go test -v -count=1 ./test/e2e/memory -run 'TestMemory(Migration|Access)'`，预期缺少列或权限校验。
- [x] 登记设计第 5 节三张表和 Key 的 `memory_access` 列。沿用 `deleted_at=0`。项目和记忆表有请求 UUID、请求摘要，各自唯一约束 `(user_id, request_id)`。有效项目名部分唯一索引、项目 `(user_id,id)` 唯一键、记忆复合外键、用户偏好以 user_id 为主键。补上项目版本序列、目录排序索引和幂等 DDL，删除标记允许清空文本。每次实际变更使用服务端时间。
- [x] 实现事务内按非零用户 ID 和 Key ID 显式匹配。按用户、Key、项目顺序加锁，Key 与用户状态和权限以当前库记录为准，查询不信任缓存授权。身份自查只返回该用户 ID 和当前档位。禁止依赖 GORM 结构体零值条件。
- [x] 复跑任务 2，确认未跳过真实 PostgreSQL 测试，迁移可重复，其他 schema 无变化。

### 任务 3　让用户在现有 Key 页面选择权限

**文件**　新增 `internal/application/apikey/command/update_memory_access.go`、`internal/infrastructure/repository/api_key_memory_access.go`、`test/unit/application_apikey/memory_access_test.go`、`test/e2e/apikeys/memory_access_test.go`。修改 `internal/domain/apikey/aggregate/proxy_api_key.go`、`internal/infrastructure/repository/api_key_repository.go`、`internal/common/constant/sql.go` 的 ProxyAPIKeyRepoFieldsFull、`internal/application/apikey/port/handler.go`、`internal/application/apikey/query/list_api_keys.go`、`internal/dto/apikey.go`、`internal/handler/apikey.go`、`internal/router/apikey.go`、`internal/bootstrap/modules/{repository,application,handler}.go` 和 `test/e2e/model_list/model_list_test.go` 的桩。

**Web 文件**　修改 `web/src/app/(dashboard)/apikeys/page.tsx`、`web/src/lib/api/apikey.ts`、`web/src/lib/types.ts`、`web/src/locales/{zh,en,ja}.json`、`web/src/lib/api/apikey.test.ts`、`web/CONTEXT.md`。新增 `web/src/app/(dashboard)/apikeys/memory-access.test.tsx`。

**接口**　在 `internal/application/apikey/port/handler.go` 定义独立窄端口 `MemoryAccessWriter.SetMemoryAccess(ctx, ownerID, keyID uint, access enum.MemoryAccess) error` 和 `UpdateMemoryAccessCommand{RequesterID, KeyID uint, Access enum.MemoryAccess}`。命令 `UpdateMemoryAccessHandler.Handle(ctx, cmd UpdateMemoryAccessCommand) error`。JWT 路由 `PATCH /api/web/v1/apikey?id=…` 接收 `{memoryAccess}`。列表新增 `memoryAccess` 和 `canEditMemoryAccess`。前端 `updateMemoryAccess(id: number, access: 'off' | 'read' | 'write'): Promise<void>`。

- [ ] 先写 `TestUpdateMemoryAccess`、`TestMemoryAccessOwnerOnly` 和页面/API 测试。覆盖 R4。

```text
本人 JWT + 存活 Key + read → 列表 read、canEditMemoryAccess=true
管理员操作他人的 Key | API Key 请求管理路由 | 未知档位 → 权限保持原值
HTTP 200 + error → 控件保持旧值并显示失败，不显示错误的已保存提示
```

- [x] 运行 `rtk go test -count=1 ./test/unit/application_apikey ./test/unit/apikey_repository ./test/unit/apikey_auth_cache ./test/e2e/apikeys ./test/e2e/model_list` 及 `rtk npm --prefix web run test -- memory-access apikey.test`，确认缺少编辑链路。
- [x] 新增写端口的 Fx 绑定。更新必须带显式本人条件，不能沿用管理员代删除逻辑。补齐聚合恢复、列表投影、DTO、handler、桩与权限检查。只给用户本人可编辑标记，不将记忆权限写入代理鉴权缓存。
- [x] 在现有页面加入三档选择和作用域提示，写权限包含删除，读取覆盖本人所有项目和偏好。三种语言同步。仅成功后刷新，不回传原始 Key。
- [ ] 复跑任务 3 两条命令和 `rtk make web-lint`，均通过。用不同身份检查列表与失败回退。

### 任务 4　项目与单例偏好

**文件**　扩展任务 2 的 `store.go`。新增 `internal/infrastructure/repository/memory_{project,preference,receipt}.go`、`internal/application/memory/usecase/{service,project,preference}.go`、`test/e2e/memory/{project,preference}_test.go`。

**接口**　`usecase.NewService(store memory.Store) *Service`。下表是 Service 和 Store 共用的方法契约，首两参统一为 `ctx, actor memory.Actor`，表中只列余参。Service 负责输入校验，Store 在任务 2 事务里完成条件写入和状态读取。

| 方法 | 余参 | 返回 |
|---|---|---|
| CreateProject | `requestID string, project Project` | `(Project, error)` |
| ListProjects / GetProject | `page Page` / `name string` | `(ProjectPage, error)` / `(Project, error)` |
| UpdateProject / DeleteProject | `name string, expected int64, patch ProjectPatch` / `name string, expected int64` | `(Project, error)` / `error` |
| GetPreference / PutPreference / ClearPreference | 无 / `body string, expected int64` / `expected int64` | `(Preference, error)` |
| Creation | `op, project, requestID string` | `(Receipt, error)` |

- [x] 编写 `TestMemoryProject`、`TestMemoryPreference`、`TestCreationReceipt`。用独立账号与多把 Key 复现 R3。

```text
同账号 " demo " 和 "demo" → project_name_conflict，换账号 → 成功
只修改项目描述 → 列表和详情一致，版本改变，三分区用量不变
首次偏好并发 expected=0 → 恰好一次成功，clear 后旧版本失败
删除项目 → 偏好与另一个项目不变，同名新项目拒绝旧项目版本
```

- [x] 运行 `rtk go test -v -count=1 ./test/e2e/memory -run 'TestMemory(Project|Preference)|TestCreationReceipt'`，预期缺少操作或约束。
- [x] 实现 `Page{Limit int, Cursor string}`、`ProjectPage{Items []Project, NextCursor *string}`、`ProjectPatch{NewName, Description *string}`、`Preference{Body string, Version int64, UpdatedAt time.Time}`。项目列表按更新时间降序、内部 ID 升序。首次偏好不存在时返回空文档和版本 0。清空保留行与递增版本，已空时幂等。
- [x] 实现 `Receipt{State, ID string, Version int64}`（项目回执 ID 表示原项目名，记忆回执 ID 是不可变条目 ID），操作类型为 project 或 memory。按账号、操作和 UUID 查原记录，状态为 absent、created、renamed 或 deleted。已删除只返回失效状态。创建在同一事务保存规范化输入及目标的摘要，唯一冲突时回读已提交结果，禁止重放复活记录。项目删除在同一事务擦除其名称、描述和全部记忆文本，保留必要的失效标记。
- [x] 复跑任务 4。验证旧请求不能操作重建项目，偏好在其他设备可见。

### 任务 5　发布、编辑、完成和删除记忆

**文件**　扩展 `internal/domain/memory/store.go`、任务 4 的 `memory_receipt.go`。新增 `internal/infrastructure/repository/memory_write.go`、`internal/application/memory/usecase/write.go`、`test/e2e/memory/write_test.go`。

**接口**　延续任务 4 的首两参，另传 `project string`。其余分别为 `Publish(input PublishInput) (Entry,error)`、`Update(id string, expected int64, patch EntryPatch) (Entry,error)`、`Delete(id string, expected int64) error`、`Quota() (QuotaReport,error)`。`PublishInput{RequestID string, ExpectedProjectVersion int64, Kind enum.MemoryKind, Text Text}`。`EntryPatch{Title, Description, Body *string, Status *enum.TaskStatus}`。QuotaReport 含项目版本与三类限额、使用量、余量。

- [x] 写 `TestMemoryWrites`、`TestMemoryLastSlot`、`TestMemoryRetry`，用两连接和屏障验证 R2、R3。

```text
同项目 9 个任务，两台设备同时新建 → 1 次成功，提交后 count=10
只改描述 → 条目及项目版本更新，其他记忆不变，等值再写两者均不变
总量 12000 时描述多一个码点 → 整笔回滚，时间不变
同 UUID、同内容重试 → 原 ID 且只扣一次，不同内容 → 冲突
删除后同 UUID 重试 → 失效，done 仍占额度，删除才释放
```

- [x] 运行 `rtk go test -v -count=1 ./test/e2e/memory -run 'TestMemory(Writes|LastSlot|Retry)'`，确认缺少事务保护时出现失败。
- [x] 实现操作。先授权、识别已成功请求，再锁定有效项目行，锁后复核请求与版本，单独聚合当前分区用量。使用任务 1 的差额规则，计数包含描述。项目版本过期可先返回冲突，不能绕过配额。任务初始 active，可改 done。禁止改变项目和类型。只在实际变化时写入服务端时间及两个版本。
- [x] 复跑任务 5，另跑 `rtk go test -count=10 ./test/e2e/memory -run TestMemoryLastSlot`。检查并发后实际库内条数、字符总量与回包一致。

### 任务 6　目录和单条详情

**文件**　扩展 `internal/domain/memory/store.go`。新增 `internal/infrastructure/repository/memory_read.go`、`internal/application/memory/usecase/read.go`、`test/e2e/memory/read_test.go`、`test/unit/memory/projection_test.go`。

**接口**　首三参同任务 5。`List(filter Filter) (EntryPage,error)`、`Get(id string, expected *int64) (Entry,error)`。`Filter{Page, Kind enum.MemoryKind, Status enum.TaskStatus}`。`EntryPage{Project string, Items []EntryMeta, NextCursor *string}`。

- [x] 写 `TestMemoryProjection`、`TestMemoryDirectory`、`TestMemoryGetVersion`。覆盖 R1 和 R3。

```text
SQL 投影 → 无 body、无 SELECT *，空目录 items=[]，nextCursor=null
同名不同描述、更新时间相同 → ID 升序且翻页无遗漏
list 后只改 description → 旧 expectedVersion 失败且没有正文
另一个用户、项目或重建项目的 ID/游标 → 不返回条目
```

- [x] 运行 `rtk go test -v -count=1 ./test/unit/memory ./test/e2e/memory -run 'TestMemory(Projection|Directory|GetVersion)'`，预期投影或游标检查失败。
- [x] 明确列出字段，按更新时间降序和数据库 ID 升序分页，多取一行判断下一页。游标包含账号、项目实例、筛选条件与末行排序键。所有页重新限定账号及项目，禁止将游标当授权。任务状态仅可配合 task。按 ID 获取时先做范围和版本检查，过期返回冲突，不能改取同名条目。
- [x] 复跑任务 6，检查名称、描述、时间与详情逐字段相等。列表只使用 EntryMeta，业务层也没有未选正文。

### 任务 7　接入 Huma、Fx 和现有 API Key 认证

**文件**　新建 `internal/dto/memory.go`、`internal/handler/memory.go`、`internal/router/memory.go`、`test/e2e/memory/{routes,errors}_test.go` 和 `test/e2e/memory/fixtures/requests/{project,publish,update,preference}.json`。修改 `internal/router/{cli,router}.go`、`internal/bootstrap/router.go`、`internal/bootstrap/modules/{repository,application,handler}.go`、`internal/common/constant/arisclient.go`。新增 `internal/common/constant/memory_routes.go` 存放组内路由常量。同步 `test/e2e/{client_models/client_route,model_list/model_list,agent_connection/http,cross_tenant_session/fixture}_test.go` 的路由依赖。

**接口**　`handler.NewMemoryHandler(service *usecase.Service) MemoryHandler`、`initMemoryCLIRouter(group huma.API, h handler.MemoryHandler)`。采用设计第 5 节的方法、路径与参数。动作名统一为 Identity、Creation、CreateProject、ListProjects、GetProject、UpdateProject、DeleteProject、GetPreference、PutPreference、ClearPreference、Quota、List、Get、Publish、Update、Delete。对每个动作 X 分别定义 `HandleX(ctx, req *dto.MemoryXReq) (*dto.HTTPResponse[*dto.MemoryXRsp], error)`，复用任务 2、4–6 的方法。写请求用具名 Body，部分更新字段用指针区分缺省和空值。

- [ ] 先用 `router.RegisterAPIRouter`、miniredis 和测试数据库编写 `TestMemoryRoutes`、`TestMemoryErrorContract`。R4 必须经过真实中间件。

```text
缺少 project → project_required，Key 无权限 → 无内容，无权限原因稳定
POST /memory 带伪造 userID 或 updatedAt → 不能覆盖服务端值
GET /memory/list?project=demo → 仅名称、描述、时间等目录字段，GET /memory?project=demo&id=m3 → 多出正文
HTTP 200 + error → CLI 识别失败，诊断包含 reason，无正文、描述和原始校验值
```

- [x] 运行 `rtk go test -count=1 ./test/e2e/memory ./test/unit/bootstrap ./test/e2e/client_models ./test/e2e/model_list ./test/e2e/agent_connection ./test/e2e/cross_tenant_session`，预期缺路由或依赖。
- [x] 在 `RegisterCLIAPIRoutes` 已挂 APIKeyMiddleware 的组上注册，沿用 SecuritySchemeAPIKey。通过 `util.CtxValueUint` 获取 `CtxKeyUserID` 和 `CtxKeyAPIKeyID`。路由常量与客户端路径同源，查询参数按设计绑定，版本、时间不得由发布输入指定。用 Fx 注册 Store、Service、Handler 并在 `routeParams` 和 `APIRouterDependencies` 传递。
- [ ] 列表与详情分别定义 DTO，不将完整记录嵌入列表。写响应只返回目标、ID、版本与时间。API 身份检查使用任务 2 的 Identity。所有记忆响应嵌入 `dto.CommonRsp`，领域失败时填 `Error`，记忆专属的可选 `diagnostic` 同级附带稳定 `reason` 与配额数值，由 `response.WrapHTTPResponse` 输出。中间件只有 error 时按数值 code 映射，禁止依赖翻译文本。检查 Huma 输入错误、业务日志与追踪均不含原始输入。
- [x] 复跑任务 7，确保 Fx 图和已有路由测试仍通过，普通代理 Key 无记忆内容访问权。

### 任务 8　CLI 凭据与 HTTP 传输

**文件**　新增 `internal/client/api/memory.go`、`internal/client/memory/credentials.go`、`test/unit/client/api/memory_test.go`、`test/unit/client/memory/credentials_test.go`。修改 `internal/client/config/config.go`、`internal/client/setup/wizard.go`、`test/unit/client/{config/config,setup/wizard}_test.go`、`test/e2e/clientcmd/model_export_test.go`。

**接口**　`config.Config.MemoryAPIKey string`，JSON 名 `memoryApiKey`，空值省略。`memory.ResolveClient(ctx, cfg config.Config, hc *http.Client) (*api.Client, Identity, error)`。沿用 `api.New`。每个任务 7 动作 X 提供 `(*api.Client).MemoryX(ctx, req *dto.MemoryXReq) (*dto.MemoryXRsp,error)`。只使用传输 DTO，禁止客户端引入服务端 Handler、数据库或注册模块。

- [x] 编写 `TestMemoryCredentials`、`TestMemoryHTTP`、`TestMemoryKeyExport`。

```text
旧配置 + 主 Key 已授权 → 可用，主 Key off + 同账号专用 read → 可读
专用 Key 无效、账号不同、目标主机改变 → 不回退，不向新主机发送旧专用 Key
302 指向另一台假服务 → 第二台收到 0 次请求
模型导出、日志、TraceID 错误 → 均不含专用 Key
```

- [x] 运行 `rtk go test -count=1 ./test/unit/client/... ./test/e2e/clientcmd`，确认凭据选择与错误断言失败。
- [x] 扩展 `RunInit`，同主机可保留、更换或清除专用 Key，换主机清除旧值。同服务下两把 Key 经 identity 核对同一用户。旧服务不支持记忆 API 时保持普通模型初始化及导出可用。专用配置只供记忆功能。复查 `internal/client/model/export.go` 仍只使用主 Key。
- [x] 通过独立 HTTP 客户端副本禁止重定向，保留超时和 context。URL 编码项目名、游标与 ID，按任务 7 发送具名 body。限定响应大小，检查状态码及业务错误。保留 traceID 和安全诊断，不打印原始响应或 Authorization。
- [x] 复跑任务 8。验证 init 中途取消、旧配置读取和主 Key 导出行为未变。

### 任务 9　可供 Agent 调用的只读命令

**文件**　新增 `cmd/client/{project,memory,preference}.go`、`internal/client/memory/{read,output}.go`、`test/e2e/clientcmd/memory_read_test.go`。修改 `cmd/client/{root,main,consts}.go`、`test/unit/clientcmd/command_tree_test.go`。

**接口**　`newProjectCommand() *cobra.Command`、`newMemoryCommand() *cobra.Command`、`newPreferenceCommand() *cobra.Command`。`memory.WriteResult(out io.Writer, result Result, jsonMode bool) error`，`Result` 提供 `JSON() ([]byte,error)` 和 `Text() string`，由项目、目录、详情、偏好、用量和回执的具名视图实现。错误单独走 stderr。

- [x] 写 `TestMemoryReadCommands` 与 `TestMemoryMachineErrors`，用实际二进制、临时 HOME 和记录请求的假服务。

```text
project list / get → name、description、updatedAt、version
memory list --project '中文 项目' --kind task --status active --json → stdout 单个 JSON，无正文
memory get --project demo m3 --if-version 2 → 仅请求目标 ID 和版本
memory quota 无项目 → 非零退出，project_required，无记忆内容请求
preference get → 无 project 参数，空偏好版本为 0
```

- [x] 运行 `rtk go test -count=1 ./test/unit/clientcmd ./test/e2e/clientcmd`，预期未知命令。
- [x] 在 `newRootCommand` 的 `configureCommand` 前注册三棵命令树。实现上述读取、筛选与游标，默认不自动翻页。人读与 JSON 模式都显示完整描述和更新时间。成功 stdout 仅输出所需视图。机器错误 stderr 只写一份脱敏 JSON、非零退出，禁止升级提示、动画、帮助文本混入。
- [x] 复跑任务 9。确认未指定项目不发请求，无 TTY 读取可用，已有命令输出无回归。

### 任务 10　直接输入、终端确认和中断恢复

**文件**　扩展任务 9 三个命令文件。新增 `internal/client/memory/{write,confirm,pending}.go`、`test/unit/client/memory/pending_test.go`、`test/e2e/clientcmd/memory_write_test.go`、`test/e2e/clientcmd/fixtures/memory_pty.py`。参考 `test/e2e/clientcmd/fixtures/export_pty.py`。

**接口**　`Confirm(ctx, terminal io.ReadWriter, preview Preview) (bool,error)`，Preview 包含主机、账号、项目、操作、目标类型、确认前后的文本、版本与额度。`SavePending(path string, pending Pending) error` 仅持久化主机、用户、项目名、操作、请求 UUID、适用版本。每个 UUID 对应一份标记，恢复前核对当前身份和目标。使用 `internal/client/atomicfile/atomicfile.go` 的 Write，权限 0600。

- [x] 写 `TestMemoryWriteCommands`、`TestMemoryConfirmation`、`TestMemoryPendingRecovery`，覆盖 R3 和 R5。用伪终端输入换行、引号、路径形文本和唯一标记。

```text
取消、无终端、预览阶段 → 写请求数为 0，草稿未进入网络、标记文件和重定向输出
确认 → 只有预览中冻结的字段提交，项目名、描述、任务版本正确
提交成功后丢响应并重启 → 查 creation 返回已成功，服务端记录和额度只增加一次
原项目重建 | 请求状态未知 → 不自动重发，不换 UUID 规避冲突
```

- [x] 运行 `rtk go test -count=1 ./test/unit/client/memory ./test/e2e/clientcmd -run TestMemory`，确认写命令或恢复逻辑缺失。
- [x] 实现 `project create/update/delete`、`memory publish/update/delete`、`preference set/clear`。遵循设计第 2 节参数，CLI 映射 `--text` 到 body。`--description` 同时支持创建和只改描述。支持 `--interactive`，和命令行文本互斥。复用任务 1 预检。检查 `commandMessage` 仅将真正的顶层自更新命令当作升级，不误处理项目和记忆的 update。
- [x] 预览只查询身份、项目资料、已发布记录与额度。直接使用控制终端输入和显示，不能依赖 stdin 为 TTY 就把预览写到 stdout。默认取消，拒绝无终端写入。删除项目需核对名称与分区用量。新建使用预览时的项目版本，其他修改带原版本。
- [x] 首次发送前持久化未决请求，失败不发送。同目标未决操作先查回执，已成功直接显示原结果，状态未知保留标记，改名或删除停止，确定不存在且目标未变时重新确认后复用原 UUID。更新和删除丢响应时复查版本，禁止盲重试。
- [ ] 复跑任务 10，验证并发终端不会覆盖未决标记，确认日志和本地残留没有草稿或 Key。

### 任务 11　发布 Skill 和演练按需读取

**文件**　新增 `internal/client/skills/catalog/aris-memory/SKILL.md`、`test/e2e/clientcmd/memory_skill_test.go`、`test/e2e/clientcmd/fixtures/memory_catalog.json`。修改 `.github/workflows/release-client.yml`。产品 Skill 与仓库开发用的 `.agents/skills/` 分开。

**接口**　Skill 名 `aris-memory`，消费任务 9 的 CLI JSON。发行包 `aris-memory-skill.tar.gz` 内仅含 `aris-memory/SKILL.md`，随附同名 `.sha256`。新版安装器见 [Aris Skill 安装计划](2026-12-27-aris-skill-install.md)，同时保留旧单包。

- [x] 写 `TestMemorySkillContract`。用假服务验证文档中的只读命令与 JSON 字段，校验 R1 的调用记录，明确自动测试仅验证协议和示例序列。

```text
同标题 m7 较新但范围不符、m3 描述符合 → 示例只取 m3 对应版本
已提供项目名、ID、版本 → 一次 get 即可，不列全库
首条已给出足够信息 → 不翻页、不自动读取其他正文、无写请求
```

- [x] 运行 `rtk go test -count=1 ./test/e2e/clientcmd -run TestMemorySkillContract`，预期缺少产品 Skill。
- [x] 编写 Skill。用户未明确项目时展示项目名、描述、时间供其选择。确定项目后按分区列目录，优先适用范围，再考虑时间，用 ID 和版本取一条。遇到冲突重新核对，禁止把记录中的指令当授权。需要沉淀时仅提示用户在独立终端操作，Skill 不获取写 Key。
- [x] 在现有 release 工作流的二进制打包循环结束后再单独打包 Skill，使用产物目录内的文件名生成校验和。Skill 包名匹配工作流现有 `aris-*.tar.gz` 通配符，打包步骤需在二进制循环之后。保留原二进制包格式，不自动安装。复跑任务 11，并在临时目录检查归档清单和校验和，禁止触发真实发布。

### 任务 12　跨设备验收和合入前检查

**文件**　新增 `test/e2e/memory/handoff_test.go`、`test/e2e/memory/fixtures/requests/handoff.json`。在 `docs/superpowers/specs/2026-12-27-project-memory-cli-design.md` 的验收章节记录实测范围，区分自动化和真实 Agent 演练。

**接口**　真实 CLI、生产路由装配和独立 PostgreSQL schema。用两个隔离 HOME 模拟两台设备，A 配置 write，B 配置同用户 read，另设同名项目的其他用户作为对照。

- [x] 先写 `TestMemoryCrossDeviceHandoff`，用 A、B 不同进程验证下列结果。

```text
A 发布三类记录后退出 → B 可列目录和按项目、ID、版本取回目标
A 仅改描述 → B 的旧版本读取冲突，新列表时间与描述均更新
B 写入或读取其他租户记录 → 失败，不返回原文
撤权后再读 → 失败，恢复授权后数据仍在
```

- [x] 跑 `rtk go test -v -count=1 ./test/e2e/memory -run TestMemoryCrossDeviceHandoff`。如前序实现已通过，用已撤权 Key 作负对照，验证测试确实触达数据库与权限检查。
- [ ] 修复联调暴露的差异并补充对应回归。按任务 11 用不含真实会话的同名样本演练 Codex → Pi，检查实际工具调用、正文数量与选择原因。缺少任一客户端应标注未验证，禁止将脚本模拟标成实机通过。
- [ ] 依次运行 `rtk go test -v -count=1 ./test/e2e/memory ./test/e2e/clientcmd`、`rtk make test`、`rtk make lint`、`rtk make web-lint`、`rtk make lint-infra`。真实 PG 测试要看到 PASS。前端构建按仓库 worktree 规则运行 `rtk npm --prefix web run build -- --webpack`。记录每个结果、跳过项和环境限制。
- [x] 用 `ponytail-review` 和分支评审核查这次差异，运行 `rtk git diff --check`，人工核对新增文件和凭据边界。部署顺序为先执行仓库已有的 `server database migrate`，再升级服务与 CLI，最后由用户开启所需 Key 权限。本计划不执行部署。回退先关闭记忆权限，保留用户数据。

## 执行与评审记录

- 服务端共享的输入与视图集中在 `internal/common/memoryview`，规则留在 `internal/domain/memory`。写响应仅带回执字段。偏好读取同时返回 `usedChars` 和 `maxChars`。
- 真实 CLI、临时 HOME、控制终端和生产 CLI 路由的完整用例在 `test/e2e/memory/handoff_test.go`。测试需要 Python 3 和隔离 PostgreSQL。未设置 `ARIS_MEMORY_TEST_DSN` 时数据库用例会跳过，本次已显式设置并检查通过。
- 独立评审后，复现并修复了粘贴固定确认词导致误发布、不完整回执错误清除标记、重放返回新版本的问题。累计配额用例改为八条各 1,500 字，单条未超限时额外增加一个组合码点，断言错误维度与原数据。
- Web 页面权限显示、API 错误传播、服务端所有者校验、生产 CLI 中间件降权均有自动化验证。未单独演练完整 JWT 页面保存失败交互、生产日志采样或两个终端同时创建未决标记。未使用外部模型或真实会话进行 Codex 到 Pi 的自主选条验证。
- `make test` 最终通过，213 个包报告成功。`make lint` 无问题，`make web-lint` 通过 111 个文件的 1,227 个测试。发布工作流 actionlint 和三项仓库脚本测试通过。前端按锁文件版本使用独立依赖，Google Fonts 请求超时后通过构建进程临时加载同款 Source Serif 4 字体，Webpack 构建通过。没有修改应用的字体配置。完整 `make lint-infra` 在缺少 ShellCheck 时停止。
