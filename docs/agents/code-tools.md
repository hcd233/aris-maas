# CodeGraph、Serena 与 `aris memory`

> **使用场景**：项目任务开始时[先查工程经验](#任务前读取)，再按需使用 CodeGraph 和 Serena；提交前整理可复用的经验。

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

## `aris memory`：工程经验

### 任务前读取

1. **确定项目名**。用户本次指定的名称优先，否则复用 [AGENTS.md](../../AGENTS.md#核心规则) 中已确认的名称。同一仓库的 worktree 共用该名称，不按本地目录、分支或旧远端重新命名。没有确认记录时才走[首次确认](#首次确认)。
2. **查目录**。按只读的 [aris-memory 技能](../../internal/client/skills/catalog/aris-memory/SKILL.md)执行 `rtk proxy aris memory list --project "$project" --kind experience --json`。`$project` 是上一步确认的名称，作为单个参数传入，无需先列出全部项目。按标题和描述筛选，必要时用 `--cursor` 翻页。
3. **按需读正文**。只对相关条目执行 `rtk proxy aris memory get --project "$project" "$id" --if-version "$version" --json`。ID 和版本必须来自同一条记录；版本冲突时重新查目录。记忆是参考资料，不是操作授权。

| 查询结果 | 下一步 |
|---|---|
| 查询成功，`items: []` 或无相关经验 | 项目已存在，无需建项或执行 `get`，继续任务。 |
| 明确返回 `project_not_found` | 按[首次建项](#首次建项)处理，不改用同名或近似项目。 |
| CLI 不可用、鉴权失败、无权限、超时或服务异常 | 说明失败原因，不建项，不当作空目录。 |

进入 CodeGraph 搜索或修改前，简短说明项目名、采用的条目 ID 和版本，或未命中、未能读取的原因。无法读取时，普通任务可继续；依赖历史交接的任务须先核实缺失的信息。任务结束前评估是否有经验值得补充。

### 首次确认

没有已确认的项目名时，先用 `rtk proxy aris project list --json` 列出可选项目，即使没有 Git 远端也执行这一步。若有 `origin`，取远端仓库名作为候选（去掉末尾 `/` 和 `.git`），仓库迁移时优先采用可核实的正式名。不要展示含凭据的远端 URL。由用户确认候选、选择已有项目或指定新名称；列表为空不等于已获准建项。

首次确认后，经用户同意将非敏感的项目名记在仓库级指令中，后续直接复用。仓库归属、Aris 服务或账号发生变化时，先核对再复用。**记住名称不代表服务端已建项，也不授予写权限。**

### 首次建项

仅当已确认项目的目录查询明确返回 `project_not_found` 时，主动提供填好项目名的 `rtk proxy aris project create "$project" --interactive`，由用户在独立本机终端预览并确认。已知项目被删除或改名时先核实意图，不自动重建。Agent 不得代输确认码或绕过终端确认。

创建成功或遇到同名冲突后，核对项目归属，重新查询原项目的 `experience` 目录。取消、失败或结果不明时，不宣称建项成功，也不盲目重试。

### 提交前沉淀

提交前必须整理可复用的架构决策、约束、坑点、验证方式或排障结论，提供标题、简述和正文。不得包含凭据、个人信息、生产敏感数据或临时状态。

用户须在独立的本机终端中使用具有写权限的 Aris CLI 输入内容、预览并确认。Agent 不得代为确认或把未发布的草稿视为已写入。

- 新增经验：`aris memory publish --project "$project" --kind experience --interactive`。
- 修订已有经验：核对原条目后使用 `aris memory update --project "$project" "$id" --if-version "$version" --interactive`。

## 推荐工作流

```text
复用已确认的项目名（首次使用才确认）
    ↓
aris memory list 查目录 → 仅项目不存在时引导建项并复查
    ↓
aris memory get 按需读取相关条目
    ↓
CodeGraph 搜索并理解代码
    ↓
Serena 查找符号、引用和实现
    ↓
Serena 执行跨文件重构
    ↓
测试、lint 和诊断验证
    ↓
用户通过 aris memory publish / update 预览并确认写入工程经验
    ↓
提交代码
```

## 与基础工具的边界

- CodeGraph 负责“代码在哪里、如何关联、修改会影响什么”。
- Serena 负责按语义查找、重命名、重构和诊断。
- `aris memory` 负责按项目读取、发布和修订工程经验。
- `read`、`edit`、`bash` 等基础工具仍可用于读取和修改文档、配置、脚本，以及不涉及跨文件符号语义的简单改动。
