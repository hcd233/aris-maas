package skills

const (
	empty              = ""
	homeAlias          = "~"
	darwin             = "darwin"
	privatePrefix      = "/private"
	termEnv            = "TERM"
	dumbTerminal       = "dumb"
	changedEN          = "Installation targets changed during preview. Review the paths and try again."
	changedZH          = "预览期间安装目标发生变化，请重新核对路径后再试。"
	none               = 0
	separator          = "/"
	gap                = "  "
	commaSpace         = ", "
	currentDir         = "."
	skillFile          = "SKILL.md"
	bundledVersion     = "bundled"
	bundlePrefix       = "catalog/"
	bundlePattern      = bundlePrefix + "aris-*/SKILL.md"
	namePattern        = "^aris-[a-z0-9]+(-[a-z0-9]+)*$"
	headerStart        = "---\n"
	headerEnd          = "\n---\n"
	maxName            = 64
	maxDescription     = 4096
	maxDocument        = 256 << 10
	maxExpanded        = 8 << 20
	probeByte          = 1
	folderMode         = 0o755
	fileMode           = 0o644
	tempPrefix         = ".aris-skill-"
	packageLabel       = "Aris Skills · "
	agentsEN           = "Supported agents"
	agentsZH           = "支持的 Agent"
	badPackageEN       = "Invalid Aris skill package. Check the release files."
	badPackageZH       = "Aris Skill 包无效，请检查发布文件。"
	invalidSelectionEN = "Select valid skill names or --all, and use --agent or --dir. See aris skill list."
	invalidSelectionZH = "请选择有效的 Skill 名或 --all，并指定 --agent 或 --dir。可运行 aris skill list 查看。"
	invalidScopeEN     = "Choose only one of --global, --project or --dir. Use --dir without --agent."
	invalidScopeZH     = "--global、--project 和 --dir 只能选一个。使用 --dir 时请省略 --agent。"
	invalidTargetEN    = "Cannot install to %q. Check permissions, directories and symbolic links."
	invalidTargetZH    = "无法安装到 %q，请检查目录、权限和符号链接。"
	conflictEN         = "Existing SKILL.md differs. Review the changes and use --force to replace it."
	conflictZH         = "现有 SKILL.md 内容不同。请核对后用 --force 明确替换。"
	newEN              = "Create"
	newZH              = "新增"
	sameEN             = "Unchanged"
	sameZH             = "相同，跳过"
	replaceEN          = "Replace"
	replaceZH          = "替换"
	doneEN             = "Installed %d, unchanged %d. Reload your agent to discover the skills."
	doneZH             = "已安装 %d 项，未改动 %d 项。请重新加载 Agent 以发现 Skill。"
	skillsPromptEN     = "Select skills · Space to toggle, Enter to continue"
	skillsPromptZH     = "选择 Skill · 空格多选，回车继续"
	agentsPromptEN     = "Select agents · Space to toggle, Enter to continue"
	agentsPromptZH     = "选择 Agent · 空格多选，回车继续"
	foundEN            = " (detected)"
	foundZH            = "（已检测到）"
	scopeEN            = "Installation scope"
	scopeZH            = "安装范围"
	hereEN             = "Current project"
	hereZH             = "当前项目"
	globalEN           = "Global · current user"
	globalZH           = "全局 · 当前用户"
	projectEN          = "Another project"
	projectZH          = "指定项目根目录"
	directEN           = "Custom skills directory"
	directZH           = "自定义 Skill 目录"
	confirmEN          = "Proceed with installation?"
	confirmZH          = "确认安装以上 Skill？"
	yesEN              = "Install"
	yesZH              = "安装"
	noEN               = "Cancel"
	noZH               = "取消"
	canceledEN         = "Installation canceled."
	canceledZH         = "已取消安装。"
	needChoiceEN       = "Choose at least one item."
	needChoiceZH       = "请至少选择一项。"
)

const (
	codexID                 = "codex"
	codexLabel              = "Codex"
	sharedSkills            = ".agents/skills"
	claudeID                = "claude-code"
	claudeLabel             = "Claude Code"
	claudeCommand           = "claude"
	claudeSkills            = ".claude/skills"
	opencodeID              = "opencode"
	opencodeLabel           = "OpenCode"
	opencodeSkills          = ".opencode/skills"
	opencodeGlobalSkills    = ".config/opencode/skills"
	piID                    = "pi"
	piLabel                 = "Pi"
	piSkills                = ".pi/skills"
	piGlobalSkills          = ".pi/agent/skills"
	cursorID                = "cursor"
	cursorLabel             = "Cursor"
	cursorSkills            = ".cursor/skills"
	geminiID                = "gemini-cli"
	geminiLabel             = "Gemini CLI"
	geminiCommand           = "gemini"
	geminiSkills            = ".gemini/skills"
	githubID                = "github-copilot"
	githubLabel             = "GitHub Copilot"
	githubCommand           = "copilot"
	githubSkills            = ".github/skills"
	githubGlobalSkills      = ".copilot/skills"
	qwenID                  = "qwen-code"
	qwenLabel               = "Qwen Code"
	qwenCommand             = "qwen"
	qwenSkills              = ".qwen/skills"
	kimiID                  = "kimi-cli"
	kimiLabel               = "Kimi Code"
	kimiCommand             = "kimi"
	qoderID                 = "qoder"
	qoderLabel              = "Qoder"
	qoderCommand            = "qodercli"
	minimaxID               = "minimax-code"
	minimaxLabel            = "MiniMax Code"
	minimaxCommand          = "mcode"
	minimaxSkills           = ".minimax/skills"
	antigravityID           = "antigravity"
	antigravityLabel        = "Antigravity"
	antigravityCommand      = "agy"
	antigravityGlobalSkills = ".gemini/config/skills"
)

// 目录相对项目根和用户主目录，多个 Agent 共用相同目标时只写一份。
var agents = []agent{
	{codexID, codexLabel, codexID, sharedSkills, sharedSkills},
	{claudeID, claudeLabel, claudeCommand, claudeSkills, claudeSkills},
	{opencodeID, opencodeLabel, opencodeID, opencodeSkills, opencodeGlobalSkills},
	{piID, piLabel, piID, piSkills, piGlobalSkills},
	{cursorID, cursorLabel, cursorID, cursorSkills, cursorSkills},
	{geminiID, geminiLabel, geminiCommand, geminiSkills, geminiSkills},
	{githubID, githubLabel, githubCommand, githubSkills, githubGlobalSkills},
	{qwenID, qwenLabel, qwenCommand, qwenSkills, qwenSkills},
	{kimiID, kimiLabel, kimiCommand, sharedSkills, sharedSkills},
	{qoderID, qoderLabel, qoderCommand, sharedSkills, sharedSkills},
	{minimaxID, minimaxLabel, minimaxCommand, minimaxSkills, minimaxSkills},
	{antigravityID, antigravityLabel, antigravityCommand, sharedSkills, antigravityGlobalSkills},
}
