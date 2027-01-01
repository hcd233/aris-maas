package constant

const (
	SkillHomeAlias = "~"

	SkillPrivatePrefix = "/private"
	SkillTermEnv       = "TERM"
	SkillDumbTerminal  = "dumb"
	SkillNone          = 0
	SkillSeparator     = "/"

	SkillCurrentDir     = "."
	SkillFile           = "SKILL.md"
	SkillBundledVersion = "bundled"
	SkillBundlePrefix   = "catalog/"
	SkillBundlePattern  = SkillBundlePrefix + "aris-*/SKILL.md"
	SkillNamePattern    = "^aris-[a-z0-9]+(-[a-z0-9]+)*$"
	SkillHeaderStart    = "---\n"
	SkillHeaderEnd      = "\n---\n"
	SkillMaxName        = 64
	SkillMaxDescription = 4096
	SkillMaxDocument    = 256 << 10
	SkillMaxExpanded    = 8 << 20
	SkillProbeByte      = 1
	SkillFolderMode     = 0o755
	SkillFileMode       = 0o644
	SkillTempPrefix     = ".aris-skill-"
	SkillPackageLabel   = "Aris Skills · "
	SkillHeading        = "# "
	SkillSection        = "## "
	SkillItemPrefix     = "- "
	SkillCLISkill       = "aris-cli"
	SkillMemorySkill    = "aris-memory"
	SkillActionCreate   = "create"
	SkillActionReplace  = "replace"
	SkillActionSame     = "unchanged"
)

const (
	SkillCodexID                 = "codex"
	SkillCodexLabel              = "Codex"
	SkillSharedSkills            = ".agents/skills"
	SkillClaudeID                = "claude-code"
	SkillClaudeLabel             = "Claude Code"
	SkillClaudeCommand           = "claude"
	SkillClaudeSkills            = ".claude/skills"
	SkillOpencodeID              = "opencode"
	SkillOpencodeLabel           = "OpenCode"
	SkillOpencodeSkills          = ".opencode/skills"
	SkillOpencodeGlobalSkills    = ".config/opencode/skills"
	SkillPiID                    = "pi"
	SkillPiLabel                 = "Pi"
	SkillPiSkills                = ".pi/skills"
	SkillPiGlobalSkills          = ".pi/agent/skills"
	SkillCursorID                = "cursor"
	SkillCursorLabel             = "Cursor"
	SkillCursorSkills            = ".cursor/skills"
	SkillGeminiID                = "gemini-cli"
	SkillGeminiLabel             = "Gemini CLI"
	SkillGeminiCommand           = "gemini"
	SkillGeminiSkills            = ".gemini/skills"
	SkillGithubID                = "github-copilot"
	SkillGithubLabel             = "GitHub Copilot"
	SkillGithubCommand           = "copilot"
	SkillGithubSkills            = ".github/skills"
	SkillGithubGlobalSkills      = ".copilot/skills"
	SkillQwenID                  = "qwen-code"
	SkillQwenLabel               = "Qwen Code"
	SkillQwenCommand             = "qwen"
	SkillQwenSkills              = ".qwen/skills"
	SkillKimiID                  = "kimi-cli"
	SkillKimiLabel               = "Kimi Code"
	SkillKimiCommand             = "kimi"
	SkillQoderID                 = "qoder"
	SkillQoderLabel              = "Qoder"
	SkillQoderCommand            = "qodercli"
	SkillMinimaxID               = "minimax-code"
	SkillMinimaxLabel            = "MiniMax Code"
	SkillMinimaxCommand          = "mcode"
	SkillMinimaxSkills           = ".minimax/skills"
	SkillAntigravityID           = "antigravity"
	SkillAntigravityLabel        = "Antigravity"
	SkillAntigravityCommand      = "agy"
	SkillAntigravityGlobalSkills = ".gemini/config/skills"
)
