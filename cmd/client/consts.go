package main

const (
	commandIndex         = 0
	firstArgument        = 1
	failureExitCode      = 1
	versionShortFlag     = "v"
	versionFormat        = "# aris %s\n"
	msgModeConflict      = "cli.modeConflict"
	msgInitConflict      = "cli.initConflict"
	msgMemoryKeyConflict = "cli.memoryKeyConflict"
	exportTargetFlag     = "target"
	exportProtocolFlag   = "protocol"
	exportProviderFlag   = "provider"
	msgExportTarget      = "cli.exportTarget"
	msgExportModels      = "cli.exportModels"
	msgExportProtocol    = "cli.exportProtocol"
	msgExportProvider    = "cli.exportProvider"
	msgExportDryRun      = "cli.exportDryRun"
	msgExportYes         = "cli.exportYes"
	exportExample        = "aris model export --target pi --model demo --dry-run\n  aris model export --interactive"
	initCommand          = "init"
	statusCommand        = "status"
	modelCommand         = "model"
	exportCommand        = "export"
	helpCommand          = "help"
	completionCommand    = "completion"
	hostFlag             = "host"
	jsonFlag             = "json"
	noDescriptionsFlag   = "no-descriptions"
	defaultHost          = ""
	commandSeparator     = " "
	noArguments          = 0
	completionDebugEnv   = "BASH_COMP_DEBUG_FILE"
	existingFileMode     = 0
)

const (
	agentCommand   = "agent"
	startCommand   = "start"
	restartCommand = "restart"
	stopCommand    = "stop"
	logsCommand    = "logs"
	tailFlag       = "tail"
	tailShort      = "n"
	levelFlag      = "level"
	followFlag     = "follow"
	followShort    = "f"
	unsetLogOption = ""
	defaultLogTail = 50
	logResultSize  = 1
	logItem        = "- "
)

const (
	nonInteractiveFlag     = "non-interactive"
	msgNonInteractiveUsage = "cli.nonInteractiveUsage"
	agentStopped           = "stopped"
	agentRegistering       = "registering"
	agentRunning           = "running"
	pendingPID             = 0
)

const (
	msgAgentShort     = "cli.agentShort"
	msgAgentStart     = "cli.agentStart"
	msgAgentRestart   = "cli.agentRestart"
	msgAgentStatus    = "cli.agentStatus"
	msgAgentStop      = "cli.agentStop"
	msgAgentDirectory = "cli.agentDirectory"
	msgAgentLogs      = "cli.agentLogs"
	msgTailUsage      = "cli.tailUsage"
	msgLevelUsage     = "cli.levelUsage"
	msgFollowUsage    = "cli.followUsage"
	msgLogJSONUsage   = "cli.logJSONUsage"
)

const (
	msgLogOptions = "cli.logOptions"
	msgLogAccess  = "cli.logAccess"
	msgLogInvalid = "cli.logInvalid"
	msgLogOutput  = "cli.logOutput"
	msgLogEmpty   = "cli.logEmpty"
)

const (
	stdoutWriteOp    = "write"
	msgStatusFailure = "ui.commandFailed"
)

const (
	msgRootShort    = "cli.rootShort"
	msgInitShort    = "cli.initShort"
	msgHostUsage    = "cli.hostUsage"
	msgStatusShort  = "cli.statusShort"
	msgJSONUsage    = "cli.jsonUsage"
	msgModelShort   = "cli.modelShort"
	msgExportShort  = "cli.exportShort"
	msgUpdateShort  = "cli.updateShort"
	msgVersionShort = "cli.versionShort"
)

const (
	msgHelpUsage       = "cli.helpUsage"
	msgVersionUsage    = "cli.versionUsage"
	msgHelpShort       = "cli.helpShort"
	msgCompletionShort = "cli.completionShort"
	msgShellCompletion = "cli.shellCompletion"
	msgNoDescriptions  = "cli.noDescriptions"
	msgUnknownCommand  = "cli.unknownCommand"
	msgInvalidArgs     = "cli.invalidArgs"
	msgInvalidFlag     = "cli.invalidFlag"
)

const (
	bashShell          = "bash"
	zshShell           = "zsh"
	fishShell          = "fish"
	powerShell         = "powershell"
	msgCompletionGuide = "cli.completionGuide"
	msgBashGuide       = "cli.bashGuide"
	msgZshGuide        = "cli.zshGuide"
	msgFishGuide       = "cli.fishGuide"
	msgPowerShellGuide = "cli.powerShellGuide"
)

const (
	skillGroup       = "skill"
	skillsAlias      = "skills"
	skillInstall     = "install"
	skillAdd         = "add"
	skillAgentFlag   = "agent"
	skillAgentShort  = "a"
	skillNameShort   = "s"
	skillGlobalFlag  = "global"
	skillGlobalShort = "g"
	skillAllFlag     = "all"
	skillDirFlag     = "dir"
	skillForceFlag   = "force"
	skillYesFlag     = "yes"
	skillYesShort    = "y"
	dryRunFlag       = "dry-run"
	skillBundled     = "bundled"
	msgSkillShort    = "cli.skillShort"
	msgSkillList     = "cli.skillList"
	msgSkillInstall  = "cli.skillInstall"
	msgSkillHelp     = "cli.skillHelp"
	msgSkillVersion  = "cli.skillVersion"
	msgSkillName     = "cli.skillName"
	msgSkillAgent    = "cli.skillAgent"
	msgSkillAll      = "cli.skillAll"
	msgSkillGlobal   = "cli.skillGlobal"
	msgSkillProject  = "cli.skillProject"
	msgSkillDir      = "cli.skillDir"
	msgSkillYes      = "cli.skillYes"
	msgSkillForce    = "cli.skillForce"
	msgSkillPreview  = "cli.skillPreview"
)

const (
	memoryGroup            = "memory"
	projectGroup           = "project"
	preferenceGroup        = "preference"
	msgMemoryShort         = "cli.memoryShort"
	publishAction          = "publish"
	updateAction           = "update"
	deleteAction           = "delete"
	listAction             = "list"
	getAction              = "get"
	quotaAction            = "quota"
	msgMemoryList          = "cli.memoryList"
	msgMemoryGet           = "cli.memoryGet"
	msgMemoryQuota         = "cli.memoryQuota"
	msgMemoryPublish       = "cli.memoryPublish"
	msgMemoryUpdate        = "cli.memoryUpdate"
	msgMemoryDelete        = "cli.memoryDelete"
	msgProjectList         = "cli.projectList"
	msgProjectGet          = "cli.projectGet"
	msgProjectCreate       = "cli.projectCreate"
	msgProjectUpdate       = "cli.projectUpdate"
	msgProjectDelete       = "cli.projectDelete"
	msgPreferenceGet       = "cli.preferenceGet"
	msgPreferenceSet       = "cli.preferenceSet"
	msgPreferenceClear     = "cli.preferenceClear"
	oneArgument            = 1
	nameArgument           = " <name>"
	idArgument             = " <id>"
	versionFlag            = "if-version"
	emptyOption            = ""
	msgProjectUsage        = "cli.projectUsage"
	kindFlag               = "kind"
	kindChoices            = "knowledge, task, experience"
	statusFlag             = "status"
	taskChoices            = "active, done"
	unsetVersion           = 0
	limitFlag              = "limit"
	msgLimitUsage          = "cli.limitUsage"
	cursorFlag             = "cursor"
	msgCursorUsage         = "cli.cursorUsage"
	msgDirectAction        = "cli.directAction"
	yesFlag                = "yes"
	msgYesUsage            = "cli.yesUsage"
	msgConfirmAction       = "cli.confirmAction"
	createAction           = "create"
	nameFlag               = "name"
	msgNameUsage           = "cli.nameUsage"
	titleFlag              = "title"
	descriptionFlag        = "description"
	textFlag               = "text"
	conflictingInput       = "conflicting_input"
	clearAction            = "clear"
	interactiveFlag        = "interactive"
	msgInteractiveUsage    = "cli.interactiveUsage"
	msgDescriptionUsage    = "cli.descriptionUsage"
	msgTitleUsage          = "cli.titleUsage"
	msgTextUsage           = "cli.textUsage"
	msgPreferenceShort     = "cli.preferenceShort"
	setAction              = "set"
	msgProjectShort        = "cli.projectShort"
	memoryKeyFlag          = "memory-key"
	msgMemoryKeyUsage      = "cli.memoryKeyUsage"
	clearMemoryKeyFlag     = "clear-memory-key"
	msgClearMemoryKeyUsage = "cli.clearMemoryKeyUsage"
)
const (
	msgExpectedVersionUsage = "cli.expectedVersionUsage"
	flagPrefix              = "--"
	shortFlagPrefix         = "-"
	flagEquals              = "="
	stdinFlag               = "stdin"
	msgStdinUsage           = "cli.stdinUsage"
	msgDryRunUsage          = "cli.dryRunUsage"
)

const (
	lineBreak        = "\n"
	exampleSeparator = "\n  "
	helpWhitespace   = " \n\t"
	helpTitle        = "# %s\n\n%s\n"
	helpSection      = "\n## %s\n\n```\n%s\n```\n"
	helpHeading      = "\n## %s\n\n"
	helpItem         = "- `%s` — %s\n"
	msgUsageLabel    = "cli.usageLabel"
	msgExamplesLabel = "cli.examplesLabel"
	msgCommandsLabel = "cli.commandsLabel"
	msgFlagsLabel    = "cli.flagsLabel"
	msgFlagsSuffix   = "cli.flagsSuffix"
	msgCommandSuffix = "cli.commandSuffix"
)

// 错误提示也使用这些静态示例，不拼接用户输入或凭据。
const (
	rootExample         = "aris status\n  aris status --json\n  aris memory --help"
	helpExample         = "aris help memory get"
	initExample         = "aris init --host https://aris.example.com\n  aris init --interactive"
	statusExample       = "aris status --json"
	modelExample        = "aris model export --help"
	agentExample        = "aris agent status --json"
	logsExample         = "aris agent logs --tail 20 --level warn --json"
	skillListExample    = "aris skill list --json"
	skillInstallExample = "aris skill install aris-memory aris-cli -a codex,claude-code -g --dry-run\n" +
		"  aris skill install --all --dir ./custom-skills --dry-run\n  aris skill install --interactive"
	projectListExample   = "aris project list --limit 10 --json"
	projectGetExample    = "aris project get demo --json"
	projectCreateExample = "aris project create demo --description 'CLI tests' --json"
	projectUpdateExample = "aris project update demo --if-version 1 --description 'Smoke tests' --json"
	projectDeleteExample = "aris project delete demo --if-version 1 --dry-run --json"
	memoryListExample    = "aris memory list --project demo --kind task --status active --json"
	memoryGetExample     = "aris memory get m1 --project demo --if-version 1 --json"
	memoryQuotaExample   = "aris memory quota --project demo --json"
	memoryPublishExample = "aris memory publish --project demo --kind task --title 'CLI' " +
		"--description 'Test help' --text 'Check examples' --json"
	memoryUpdateExample    = "aris memory update m1 --project demo --if-version 1 --stdin --json < notes.md"
	memoryDeleteExample    = "aris memory delete m1 --project demo --if-version 1 --dry-run --json"
	preferenceGetExample   = "aris preference get --json"
	preferenceSetExample   = "aris preference set --if-version 1 --stdin --json < preferences.md"
	preferenceClearExample = "aris preference clear --if-version 1 --dry-run --json"
	completionExample      = "aris completion bash"
)
