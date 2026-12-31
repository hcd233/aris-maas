package skills

const (
	empty               = ""
	homeAlias           = "~"
	darwin              = "darwin"
	privatePrefix       = "/private"
	termEnv             = "TERM"
	dumbTerminal        = "dumb"
	msgChanged          = "skills.changed"
	none                = 0
	separator           = "/"
	gap                 = "  "
	commaSpace          = ", "
	currentDir          = "."
	skillFile           = "SKILL.md"
	bundledVersion      = "bundled"
	bundlePrefix        = "catalog/"
	bundlePattern       = bundlePrefix + "aris-*/SKILL.md"
	namePattern         = "^aris-[a-z0-9]+(-[a-z0-9]+)*$"
	headerStart         = "---\n"
	headerEnd           = "\n---\n"
	maxName             = 64
	maxDescription      = 4096
	maxDocument         = 256 << 10
	maxExpanded         = 8 << 20
	probeByte           = 1
	folderMode          = 0o755
	fileMode            = 0o644
	tempPrefix          = ".aris-skill-"
	packageLabel        = "Aris Skills · "
	heading             = "# "
	section             = "## "
	itemPrefix          = "- "
	lineBreak           = "\n"
	msgTTYRequired      = "skills.ttyRequired"
	cliSkill            = "aris-cli"
	memorySkill         = "aris-memory"
	msgCLI              = "skills.cli"
	msgMemory           = "skills.memory"
	actionCreate        = "create"
	actionReplace       = "replace"
	actionSame          = "unchanged"
	msgAgents           = "skills.agents"
	msgBadPackage       = "skills.badPackage"
	msgInvalidSelection = "skills.invalidSelection"
	msgInvalidScope     = "skills.invalidScope"
	msgInvalidTarget    = "skills.invalidTarget"
	msgConflict         = "skills.conflict"
	msgNew              = "skills.new"
	msgSame             = "skills.same"
	msgReplace          = "skills.replace"
	msgDone             = "skills.done"
	msgPreview          = "skills.preview"
	msgSkillsPrompt     = "skills.skillsPrompt"
	msgAgentsPrompt     = "skills.agentsPrompt"
	msgFound            = "skills.found"
	msgScope            = "skills.scope"
	msgHere             = "skills.here"
	msgGlobal           = "skills.global"
	msgProject          = "skills.project"
	msgDirect           = "skills.direct"
	msgConfirm          = "skills.confirm"
	msgYes              = "skills.yes"
	msgNo               = "skills.no"
	msgCanceled         = "skills.canceled"
	msgNeedChoice       = "skills.needChoice"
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
