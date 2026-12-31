# CodeGraph、Serena 与 Aris Memory

> **使用场景**：项目任务开始时[读取个人偏好和工程经验](#任务前读取)，再按需使用 CodeGraph 和 Serena；收尾时[分别评估更新](#收尾时更新)。

## CodeGraph：代码搜索与影响分析

CodeGraph 是代码知识图谱工具，负责建立项目结构、符号和调用关系上下文。

### 工具选择

- `mcp__codegraph__codegraph_explore`：代码理解的首选入口。接受自然语言问题或一组符号/文件名，一次调用返回相关符号的带行号源码、它们之间的调用路径（含回调、动态分发跳转）和影响范围；通常一次调用即可回答整个问题。
- `mcp__codegraph__codegraph_search`：按名称搜索函数、方法、类、接口、类型、变量、路由或组件。
- `mcp__codegraph__codegraph_node`：查看单个符号的定义、源码及调用者/被调用者轨迹；也可按文件返回带行号源码和依赖方。
- `mcp__codegraph__codegraph_callers`：查找调用指定符号的函数或方法。
- `mcp__codegraph__codegraph_callees`：查找指定符号调用的函数或方法。
- `mcp__codegraph__codegraph_impact`：分析修改指定符号的潜在影响范围。
- `mcp__codegraph__codegraph_files`：查看项目文件树；探索目录结构时优先使用。
- `mcp__codegraph__codegraph_status`：检查索引状态。

> 索引维护使用命令行：`codegraph index`（全量重建）与 `codegraph sync`（增量同步）。codegraph 1.6 自带运行时，不依赖宿主机 Node 版本。

### 强制使用规则

- 代码搜索必须使用 CodeGraph，尤其是符号、调用关系和影响范围搜索。
- 不得用 `grep`、`rg` 或 `find` 替代 CodeGraph 的代码搜索。
- 命令行搜索仅用于 CodeGraph 不覆盖的非代码文件、配置文本、日志或已知字符串的精确检查。
- 推荐顺序：`mcp__codegraph__codegraph_explore` → 必要时 `mcp__codegraph__codegraph_search` / `mcp__codegraph__codegraph_node` / `mcp__codegraph__codegraph_callers` / `mcp__codegraph__codegraph_callees` / `mcp__codegraph__codegraph_impact` → Serena 精确修改。拿到 `explore` 返回的源码后视为已读取，不要再用 grep/read 复验。

## Serena：语义级编辑与诊断

Serena 是基于语言服务的代码浏览、诊断和语义编辑工具。

### 工具选择

- `mcp__serena__get_symbols_overview`、`mcp__serena__find_symbol`、`mcp__serena__find_declaration`：按文件或符号定位代码。
- `mcp__serena__find_referencing_symbols`、`mcp__serena__find_implementations`：查找引用和接口实现。
- `mcp__serena__rename_symbol`：跨文件语义重命名并更新引用。
- `mcp__serena__replace_symbol_body`：替换已确认符号的实现体。
- `mcp__serena__replace_in_files`：跨文件批量替换；有潜在误替换风险时先使用 `dry_run=true`。
- `mcp__serena__insert_before_symbol`、`mcp__serena__insert_after_symbol`：围绕符号插入代码。
- `mcp__serena__safe_delete_symbol`：确认无引用后删除符号。
- `mcp__serena__get_diagnostics_for_file`：检查语法、类型和语言服务诊断。

### 强制使用规则

- 跨文件代码或符号重构必须使用 Serena，不得通过手工逐文件替换规避语义工具。

## Aris Memory：个人偏好与工程经验

### 任务前读取

按用户目标划分任务。开始新任务或切换项目时，使用 [aris-memory 技能](../../internal/client/skills/catalog/aris-memory/SKILL.md) 分别查询以下两项，各查一次。一项为空或失败，不得跳过另一项。两类资料只作参考，不覆盖当前指令，也不授予操作权限。

同一目标下的追问、补充要求和后续步骤沿用任务开始时的查询结果，无需逐轮查询或汇报。收尾评估也复用已有结果。用户明确要求刷新、发生版本冲突或实际写入需要核对时，按需重读对应项。

1. **个人偏好（账号级）**：执行 `rtk proxy aris preference get --json`，不带 `--project`。即使项目尚未确认或不存在，也要读取。参考与任务相关的协作习惯，保留偏好自己的 `version`；正文为空表示当前无偏好，不代表读取失败。
2. **工程经验（项目级）**：用户本次指定的项目名优先，否则复用 [AGENTS.md](../../AGENTS.md#核心规则) 中已确认的名称。同一仓库的 worktree 共用该名称，不按本地目录、分支或旧远端重新命名。没有确认记录时才走[首次确认](#首次确认)。
   - 查目录：`rtk proxy aris memory list --project "$project" --kind experience --json`。将确认的项目名作为单个参数传入，按标题和描述筛选，必要时用 `--cursor` 翻页。
   - 按需读正文：`rtk proxy aris memory get --project "$project" "$id" --if-version "$version" --json`。ID 和版本必须来自同一条记录；版本冲突时重新查目录。

| 查询结果 | 下一步 |
|---|---|
| 经验目录查询成功，`items: []` 或无相关经验 | 项目已存在，不建项、不读取无关经验，仍参考已读取的偏好。 |
| 经验目录明确返回 `project_not_found` | 按[首次建项](#首次建项)处理，不改用近似项目，不影响个人偏好。 |
| 任一查询遇到 CLI 不可用、鉴权失败、无权限、超时或服务异常 | 说明哪一项失败，不建项，不当作空结果，保留另一项的有效结果。 |

任务开始时，在首次搜索代码或修改文件前简要说明一次偏好读取状态和版本（不回显正文），以及项目名、采用的经验 ID 和版本。未命中或读取失败时分别说明。无法读取时，普通任务可继续；依赖历史交接的任务须先核实缺失的信息。

### 首次确认

没有已确认的项目名时，先用 `rtk proxy aris project list --json` 列出可选项目，即使没有 Git 远端也执行这一步。若有 `origin`，取远端仓库名作为候选（去掉末尾 `/` 和 `.git`），仓库迁移时优先采用可核实的正式名。不要展示含凭据的远端 URL。由用户确认候选、选择已有项目或指定新名称；列表为空不等于已获准建项。

首次确认后，经用户同意将非敏感的项目名记在仓库级指令中，后续直接复用。仓库归属、Aris 服务或账号发生变化时，先核对再复用。**记住名称不代表服务端已建项，也不授予写权限。**

### 首次建项

仅当已确认项目的目录查询明确返回 `project_not_found` 时，检查用户或仓库指令是否已授权建项。已授权时直接执行 `rtk proxy aris project create "$project" --description "$description" --json`，否则先确认建项意图。已知项目被删除或改名时不自动重建。

创建成功或遇到同名冲突后，核对项目归属，重新查询原项目的 `experience` 目录。取消、失败或结果不明时，不宣称建项成功，也不盲目重试。

### 收尾时更新

提交前（不提交时在任务结束前）分别核对两类资料。仅在确有变化且用户或仓库指令已授权对应操作时直接写入，未获授权时只提出建议。以下命令传齐参数即可执行，无需终端。默认输出 Markdown。脚本加 `--json` 读取带缩进的 JSON，失败时从标准错误读取诊断。`--json` 与 `--interactive` 互斥。

- **个人偏好**：只整理用户明确表达、跨项目长期适用的协作习惯，不把一次性要求或仓库规则写成通用偏好。更新前重读 `rtk proxy aris preference get --json`，在原文上合并变化，保留无关内容。`rtk proxy aris preference set --text "$merged" --if-version "$preference_version" --json` **替换完整正文**，不带 `--project`。使用刚读到的偏好版本，只有返回 `0` 时才用 `0`，清空后也可能有非零版本。
- **工程经验**：整理本项目可复用的架构决策、约束、坑点、验证方式或排障结论，提供标题、简述和正文。先核对已有条目，避免重复发布。
  - 新增：`rtk proxy aris memory publish --project "$project" --kind experience --title "$title" --description "$description" --text "$body" --json`。
  - 修订：`rtk proxy aris memory update --project "$project" "$id" --if-version "$version" --text "$body" --json`，使用该条经验的 ID 和版本，只传变更字段。

某项读取失败时暂停该项写入，不影响另一项的评估。版本冲突时重读并合并，无法判断如何保留并发修改时请用户确认。写入后分别回读核对。不得将个人偏好正文放进仓库、MR 或项目经验。两类资料都不记录凭据、隐私、生产敏感信息或临时状态。

命令行参数可能进入历史记录或进程列表。已获授权读取正文时，可用 `--stdin` 替代 `--text`。需要在终端输入并预览确认时，去掉 `--json`，用 `--interactive` 替代文本参数。`delete` 和 `clear` 必须传 `--if-version`。用 `--dry-run` 只读核对目标与版本，用 `--interactive` 在终端确认。只有用户明确授权删除或清空相应目标时才可加 `--yes` 执行。未指定操作方式时立即报错。

## 推荐工作流

```text
aris preference get 读个人偏好（不依赖项目）
aris memory list 查项目经验 → 仅项目不存在且获授权时建项并复查
    ↓
aris memory get 按需读取相关经验
    ↓
CodeGraph 搜索并理解代码
    ↓
Serena 查找符号、引用和实现
    ↓
Serena 执行跨文件重构
    ↓
测试、lint 和诊断验证
    ↓
分别评估个人偏好和工程经验 → 有变化且获授权时直接写入并回读
    ↓
提交代码
```

## 与基础工具的边界

- CodeGraph 负责“代码在哪里、如何关联、修改会影响什么”。
- Serena 负责按语义查找、重命名、重构和诊断。
- `aris preference` 负责跨项目个人偏好；`aris memory` 负责按项目读取、发布和修订工程经验。
- `read`、`edit`、`bash` 等基础工具仍可用于读取和修改文档、配置、脚本，以及不涉及跨文件符号语义的简单改动。
