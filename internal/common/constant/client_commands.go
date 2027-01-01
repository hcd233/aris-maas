package constant

const (
	CLICommandIndex       = 0
	CLIFirstArgument      = 1
	CLIFailureExitCode    = 1
	CLIVersionShortFlag   = "v"
	CLIVersionFormat      = "# aris %s\n"
	CLIExportTargetFlag   = "target"
	CLIExportProtocolFlag = "protocol"
	CLIExportProviderFlag = "provider"
	CLIExportExample      = "aris model export --target pi --model demo --dry-run\n  aris model export --interactive"
	CLIInitCommand        = "init"
	CLIStatusCommand      = "status"
	CLIModelCommand       = "model"
	CLIExportCommand      = "export"
	CLIHelpCommand        = "help"
	CLICompletionCommand  = "completion"
	CLIHostFlag           = "host"
	CLIJSONFlag           = "json"
	CLINoDescriptionsFlag = "no-descriptions"
	CLIDefaultHost        = ""
	CLICommandSeparator   = " "
	CLINoArguments        = 0
	CLICompletionDebugEnv = "BASH_COMP_DEBUG_FILE"
)

const (
	CLIAgentCommand   = "agent"
	CLIStartCommand   = "start"
	CLIRestartCommand = "restart"
	CLIStopCommand    = "stop"
	CLILogsCommand    = "logs"
	CLITailFlag       = "tail"
	CLITailShort      = "n"
	CLILevelFlag      = "level"
	CLIFollowFlag     = "follow"
	CLIFollowShort    = "f"
	CLIUnsetLogOption = ""
	CLIDefaultLogTail = 50
	CLILogResultSize  = 1
	CLILogItem        = "- "
)

const (
	CLINonInteractiveFlag = "non-interactive"
	CLIAgentStopped       = "stopped"
	CLIAgentRegistering   = "registering"
	CLIAgentRunning       = "running"
	CLIPendingPID         = 0
)

const CLIStdoutWriteOp = "write"

const (
	CLIBashShell  = "bash"
	CLIZshShell   = "zsh"
	CLIFishShell  = "fish"
	CLIPowerShell = "powershell"
)

const (
	CLISkillGroup       = "skill"
	CLISkillsAlias      = "skills"
	CLISkillInstall     = "install"
	CLISkillAdd         = "add"
	CLISkillAgentFlag   = "agent"
	CLISkillAgentShort  = "a"
	CLISkillNameShort   = "s"
	CLISkillGlobalFlag  = "global"
	CLISkillGlobalShort = "g"
	CLISkillAllFlag     = "all"
	CLISkillDirFlag     = "dir"
	CLISkillForceFlag   = "force"
	CLISkillYesFlag     = "yes"
	CLISkillYesShort    = "y"
	CLIDryRunFlag       = "dry-run"
	CLISkillBundled     = "bundled"
)

const (
	CLIMemoryGroup        = "memory"
	CLIProjectGroup       = "project"
	CLIPreferenceGroup    = "preference"
	CLIPublishAction      = "publish"
	CLIUpdateAction       = "update"
	CLIDeleteAction       = "delete"
	CLIListAction         = "list"
	CLIGetAction          = "get"
	CLIQuotaAction        = "quota"
	CLIOneArgument        = 1
	CLINameArgument       = " <name>"
	CLIIdArgument         = " <id>"
	CLIVersionFlag        = "if-version"
	CLIEmptyOption        = ""
	CLIKindFlag           = "kind"
	CLIKindChoices        = "knowledge, task, experience"
	CLIStatusFlag         = "status"
	CLITaskChoices        = "active, done"
	CLILimitFlag          = "limit"
	CLICursorFlag         = "cursor"
	CLIYesFlag            = "yes"
	CLICreateAction       = "create"
	CLINameFlag           = "name"
	CLITitleFlag          = "title"
	CLIDescriptionFlag    = "description"
	CLITextFlag           = "text"
	CLIClearAction        = "clear"
	CLIInteractiveFlag    = "interactive"
	CLISetAction          = "set"
	CLIMemoryKeyFlag      = "memory-key"
	CLIClearMemoryKeyFlag = "clear-memory-key"
)

const (
	CLIFlagPrefix      = "--"
	CLIShortFlagPrefix = "-"
	CLIFlagEquals      = "="
	CLIStdinFlag       = "stdin"
)

const (
	CLIExampleSeparator = "\n  "
	CLIHelpWhitespace   = " \n\t"
	CLIHelpTitle        = "# %s\n\n%s\n"
	CLIHelpSection      = "\n## %s\n\n```\n%s\n```\n"
	CLIHelpHeading      = "\n## %s\n\n"
	CLIHelpItem         = "- `%s` — %s\n"
)

// 错误提示也使用这些静态示例，不拼接用户输入或凭据。
const (
	CLIRootExample         = "aris status\n  aris status --json\n  aris memory --help"
	CLIHelpExample         = "aris help memory get"
	CLIInitExample         = "aris init --host https://aris.example.com\n  aris init --interactive"
	CLIStatusExample       = "aris status --json"
	CLIModelExample        = "aris model export --help"
	CLIAgentExample        = "aris agent status --json"
	CLILogsExample         = "aris agent logs --tail 20 --level warn --json"
	CLISkillListExample    = "aris skill list --json"
	CLISkillInstallExample = "aris skill install aris-memory aris-cli -a codex,claude-code -g --dry-run\n" +
		"  aris skill install --all --dir ./custom-skills --dry-run\n  aris skill install --interactive"
	CLIProjectListExample   = "aris project list --limit 10 --json"
	CLIProjectGetExample    = "aris project get demo --json"
	CLIProjectCreateExample = "aris project create demo --description 'CLI tests' --json"
	CLIProjectUpdateExample = "aris project update demo --if-version 1 --description 'Smoke tests' --json"
	CLIProjectDeleteExample = "aris project delete demo --if-version 1 --dry-run --json"
	CLIMemoryListExample    = "aris memory list --project demo --kind task --status active --json"
	CLIMemoryGetExample     = "aris memory get m1 --project demo --if-version 1 --json"
	CLIMemoryQuotaExample   = "aris memory quota --project demo --json"
	CLIMemoryPublishExample = "aris memory publish --project demo --kind task --title 'CLI' " +
		"--description 'Test help' --text 'Check examples' --json"
	CLIMemoryUpdateExample    = "aris memory update m1 --project demo --if-version 1 --stdin --json < notes.md"
	CLIMemoryDeleteExample    = "aris memory delete m1 --project demo --if-version 1 --dry-run --json"
	CLIPreferenceGetExample   = "aris preference get --json"
	CLIPreferenceSetExample   = "aris preference set --if-version 1 --stdin --json < preferences.md"
	CLIPreferenceClearExample = "aris preference clear --if-version 1 --dry-run --json"
	CLICompletionExample      = "aris completion bash"
)
