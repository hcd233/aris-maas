package constant

const (
	CLIMsgModeConflict      = "cli.modeConflict"
	CLIMsgInitConflict      = "cli.initConflict"
	CLIMsgMemoryKeyConflict = "cli.memoryKeyConflict"
	CLIMsgExportTarget      = "cli.exportTarget"
	CLIMsgExportModels      = "cli.exportModels"
	CLIMsgExportProtocol    = "cli.exportProtocol"
	CLIMsgExportProvider    = "cli.exportProvider"
	CLIMsgExportDryRun      = "cli.exportDryRun"
	CLIMsgExportYes         = "cli.exportYes"
)

const CLIMsgNonInteractiveUsage = "cli.nonInteractiveUsage"

const (
	CLIMsgAgentShort     = "cli.agentShort"
	CLIMsgAgentStart     = "cli.agentStart"
	CLIMsgAgentRestart   = "cli.agentRestart"
	CLIMsgAgentStatus    = "cli.agentStatus"
	CLIMsgAgentStop      = "cli.agentStop"
	CLIMsgAgentDirectory = "cli.agentDirectory"
	CLIMsgAgentLogs      = "cli.agentLogs"
	CLIMsgTailUsage      = "cli.tailUsage"
	CLIMsgLevelUsage     = "cli.levelUsage"
	CLIMsgFollowUsage    = "cli.followUsage"
	CLIMsgLogJSONUsage   = "cli.logJSONUsage"
)

const (
	CLIMsgLogOptions = "cli.logOptions"
	CLIMsgLogAccess  = "cli.logAccess"
	CLIMsgLogInvalid = "cli.logInvalid"
	CLIMsgLogOutput  = "cli.logOutput"
	CLIMsgLogEmpty   = "cli.logEmpty"
)

const UIMsgStatusFailure = "ui.commandFailed"

const (
	CLIMsgRootShort    = "cli.rootShort"
	CLIMsgInitShort    = "cli.initShort"
	CLIMsgHostUsage    = "cli.hostUsage"
	CLIMsgStatusShort  = "cli.statusShort"
	CLIMsgJSONUsage    = "cli.jsonUsage"
	CLIMsgModelShort   = "cli.modelShort"
	CLIMsgExportShort  = "cli.exportShort"
	CLIMsgUpdateShort  = "cli.updateShort"
	CLIMsgVersionShort = "cli.versionShort"
)

const (
	CLIMsgHelpUsage       = "cli.helpUsage"
	CLIMsgVersionUsage    = "cli.versionUsage"
	CLIMsgHelpShort       = "cli.helpShort"
	CLIMsgCompletionShort = "cli.completionShort"
	CLIMsgShellCompletion = "cli.shellCompletion"
	CLIMsgNoDescriptions  = "cli.noDescriptions"
	CLIMsgUnknownCommand  = "cli.unknownCommand"
	CLIMsgInvalidArgs     = "cli.invalidArgs"
	CLIMsgInvalidFlag     = "cli.invalidFlag"
)

const (
	CLIMsgCompletionGuide = "cli.completionGuide"
	CLIMsgBashGuide       = "cli.bashGuide"
	CLIMsgZshGuide        = "cli.zshGuide"
	CLIMsgFishGuide       = "cli.fishGuide"
	CLIMsgPowerShellGuide = "cli.powerShellGuide"
)

const (
	CLIMsgSkillShort   = "cli.skillShort"
	CLIMsgSkillList    = "cli.skillList"
	CLIMsgSkillInstall = "cli.skillInstall"
	CLIMsgSkillHelp    = "cli.skillHelp"
	CLIMsgSkillVersion = "cli.skillVersion"
	CLIMsgSkillName    = "cli.skillName"
	CLIMsgSkillAgent   = "cli.skillAgent"
	CLIMsgSkillAll     = "cli.skillAll"
	CLIMsgSkillGlobal  = "cli.skillGlobal"
	CLIMsgSkillProject = "cli.skillProject"
	CLIMsgSkillDir     = "cli.skillDir"
	CLIMsgSkillYes     = "cli.skillYes"
	CLIMsgSkillForce   = "cli.skillForce"
	CLIMsgSkillPreview = "cli.skillPreview"
)

const (
	CLIMsgMemoryShort         = "cli.memoryShort"
	CLIMsgMemoryList          = "cli.memoryList"
	CLIMsgMemoryGet           = "cli.memoryGet"
	CLIMsgMemoryQuota         = "cli.memoryQuota"
	CLIMsgMemoryPublish       = "cli.memoryPublish"
	CLIMsgMemoryUpdate        = "cli.memoryUpdate"
	CLIMsgMemoryDelete        = "cli.memoryDelete"
	CLIMsgProjectList         = "cli.projectList"
	CLIMsgProjectGet          = "cli.projectGet"
	CLIMsgProjectCreate       = "cli.projectCreate"
	CLIMsgProjectUpdate       = "cli.projectUpdate"
	CLIMsgProjectDelete       = "cli.projectDelete"
	CLIMsgPreferenceGet       = "cli.preferenceGet"
	CLIMsgPreferenceSet       = "cli.preferenceSet"
	CLIMsgPreferenceClear     = "cli.preferenceClear"
	CLIMsgProjectUsage        = "cli.projectUsage"
	CLIMsgLimitUsage          = "cli.limitUsage"
	CLIMsgCursorUsage         = "cli.cursorUsage"
	CLIMsgDirectAction        = "cli.directAction"
	CLIMsgYesUsage            = "cli.yesUsage"
	CLIMsgConfirmAction       = "cli.confirmAction"
	CLIMsgNameUsage           = "cli.nameUsage"
	CLIMsgInteractiveUsage    = "cli.interactiveUsage"
	CLIMsgDescriptionUsage    = "cli.descriptionUsage"
	CLIMsgTitleUsage          = "cli.titleUsage"
	CLIMsgTextUsage           = "cli.textUsage"
	CLIMsgPreferenceShort     = "cli.preferenceShort"
	CLIMsgProjectShort        = "cli.projectShort"
	CLIMsgMemoryKeyUsage      = "cli.memoryKeyUsage"
	CLIMsgClearMemoryKeyUsage = "cli.clearMemoryKeyUsage"
)

const (
	CLIMsgExpectedVersionUsage = "cli.expectedVersionUsage"
	CLIMsgStdinUsage           = "cli.stdinUsage"
	CLIMsgDryRunUsage          = "cli.dryRunUsage"
)

const (
	CLIMsgUsageLabel    = "cli.usageLabel"
	CLIMsgExamplesLabel = "cli.examplesLabel"
	CLIMsgCommandsLabel = "cli.commandsLabel"
	CLIMsgFlagsLabel    = "cli.flagsLabel"
	CLIMsgFlagsSuffix   = "cli.flagsSuffix"
	CLIMsgCommandSuffix = "cli.commandSuffix"
)

const (
	AgentMsgRestarted           = "agent.restarted"
	AgentMsgRestartPending      = "agent.restartPending"
	AgentMsgServicePending      = "agent.servicePending"
	AgentMsgManualStart         = "agent.manualStart"
	AgentMsgRestartFailed       = "agent.restartFailed"
	AgentMsgStartError          = "agent.startError"
	AgentMsgInitRequired        = "agent.initRequired"
	AgentMsgInvalidOrigin       = "agent.invalidOrigin"
	AgentMsgStartTimeout        = "agent.startTimeout"
	AgentMsgAuthError           = "agent.authError"
	AgentMsgProtocolError       = "agent.protocolError"
	AgentMsgRegisterError       = "agent.registerError"
	AgentMsgConfigChanged       = "agent.configChanged"
	AgentMsgStopping            = "agent.stopping"
	AgentMsgActiveConfigChanged = "agent.activeConfigChanged"
)

const (
	AgentMsgFilePermission = "agent.filePermission"
	AgentMsgBootUnknown    = "agent.bootUnknown"
	AgentMsgStatusRead     = "agent.statusRead"
	AgentMsgStopFailed     = "agent.stopFailed"
	AgentMsgStopTimeout    = "agent.stopTimeout"
)

const (
	AgentMsgStarting          = "agent.starting"
	AgentMsgConfigStage       = "agent.configStage"
	AgentMsgConnectStage      = "agent.connectStage"
	AgentMsgStartFailed       = "agent.startFailed"
	AgentMsgNoticeTarget      = "agent.noticeTarget"
	AgentMsgMode              = "agent.mode"
	AgentMsgBackground        = "agent.background"
	AgentMsgAccess            = "agent.access"
	AgentMsgAccount           = "agent.account"
	AgentMsgNoticeAccess      = "agent.noticeAccess"
	AgentMsgOperations        = "agent.operations"
	AgentMsgNoticeActions     = "agent.noticeActions"
	AgentMsgOnline            = "agent.online"
	AgentMsgNoticeContent     = "agent.noticeContent"
	AgentMsgRetention         = "agent.retention"
	AgentMsgNoticeReplay      = "agent.noticeReplay"
	AgentMsgPermissions       = "agent.permissions"
	AgentMsgNoticePermissions = "agent.noticePermissions"
	AgentMsgDevice            = "agent.device"
	AgentMsgStopAction        = "agent.stopAction"
	AgentMsgStartAction       = "agent.startAction"
	AgentMsgStatusAction      = "agent.statusAction"
	AgentMsgExisting          = "agent.existing"
	AgentMsgConnected         = "agent.connected"
	AgentMsgNoTools           = "agent.noTools"
	AgentMsgSyncingTools      = "agent.syncingTools"
	AgentMsgListSeparator     = "agent.listSeparator"
	AgentMsgNotRunning        = "agent.notRunning"
	AgentMsgStopped           = "agent.stopped"
	AgentMsgRegistering       = "agent.registering"
	AgentMsgRunning           = "agent.running"
	AgentMsgReconnecting      = "agent.reconnecting"
)

const (
	AgentMsgConnection    = "agent.connection"
	AgentMsgHeartbeat     = "agent.heartbeat"
	AgentMsgSync          = "agent.sync"
	AgentMsgActive        = "agent.active"
	AgentMsgDirectory     = "agent.directory"
	AgentMsgNotReported   = "agent.notReported"
	AgentMsgTools         = "agent.tools"
	AgentMsgName          = "agent.name"
	AgentMsgState         = "agent.state"
	AgentMsgWorkspaces    = "agent.workspaces"
	AgentMsgSessions      = "agent.sessions"
	AgentMsgSkipped       = "agent.skipped"
	AgentMsgReady         = "agent.ready"
	AgentMsgMissing       = "agent.missing"
	AgentMsgDegraded      = "agent.degraded"
	AgentMsgSyncing       = "agent.syncing"
	AgentMsgSkippedNotice = "agent.skippedNotice"
	AgentMsgSyncNotice    = "agent.syncNotice"
	AgentMsgLogNotice     = "agent.logNotice"
	AgentMsgTaskNotice    = "agent.taskNotice"
	AgentMsgViewLogs      = "agent.viewLogs"
)

const (
	AgentMsgReasonAuth        = "agent.reasonAuth"
	AgentMsgReasonNetwork     = "agent.reasonNetwork"
	AgentMsgReasonRejected    = "agent.reasonRejected"
	AgentMsgReasonLocal       = "agent.reasonLocal"
	AgentMsgReasonQueue       = "agent.reasonQueue"
	AgentMsgReasonInterrupted = "agent.reasonInterrupted"
	AgentMsgReasonTarget      = "agent.reasonTarget"
	AgentMsgReasonBusy        = "agent.reasonBusy"
	AgentMsgReasonUnsupported = "agent.reasonUnsupported"
	AgentMsgReasonApproval    = "agent.reasonApproval"
	AgentMsgReasonNative      = "agent.reasonNative"
	AgentMsgReasonLimit       = "agent.reasonLimit"
	AgentMsgReasonHistory     = "agent.reasonHistory"
	AgentMsgUnknownReason     = "agent.unknownReason"
)

const (
	AgentMsgServiceUnitConflict    = "agent.serviceUnitConflict"
	AgentMsgServiceInstallWarning  = "agent.serviceInstallWarning"
	AgentMsgServiceActivateWarning = "agent.serviceActivateWarning"
)

const (
	APIMsgInvalidAgentOrigin = "api.invalidAgentOrigin"
	APIMsgInvalidAgentKey    = "api.invalidAgentKey"
	APIMsgAgentFailure       = "api.agentFailure"
	APIMsgAgentRejected      = "api.agentRejected"

	APIMsgHealthCheck   = "api.healthCheck"
	APIMsgListModels    = "api.listModels"
	APIMsgCheckKey      = "api.checkKey"
	APIMsgCreateRequest = "api.createRequest"
	APIMsgSendRequest   = "api.sendRequest"
	APIMsgRejected      = "api.rejected"
	APIMsgListRejected  = "api.listRejected"
	APIMsgReadModels    = "api.readModels"
	APIMsgDecodeModels  = "api.decodeModels"
)

const (
	AtomicFileMsgCreateTemp    = "atomicfile.createTemp"
	AtomicFileMsgSecureTemp    = "atomicfile.secureTemp"
	AtomicFileMsgWriteTemp     = "atomicfile.writeTemp"
	AtomicFileMsgSyncTemp      = "atomicfile.syncTemp"
	AtomicFileMsgCloseTemp     = "atomicfile.closeTemp"
	AtomicFileMsgReplaceTarget = "atomicfile.replaceTarget"
)

const (
	ConfigMsgResolveHome        = "config.resolveHome"
	ConfigMsgReadConfig         = "config.readConfig"
	ConfigMsgReadLegacy         = "config.readLegacy"
	ConfigMsgDecodeClientConfig = "config.decodeClientConfig"
	ConfigMsgEncodeConfig       = "config.encodeConfig"
	ConfigMsgCreateDirectory    = "config.createDirectory"
	ConfigMsgSecureDirectory    = "config.secureDirectory"
)

const (
	ExecutableMsgResolvePath  = "executable.resolvePath"
	ExecutableMsgResolveLinks = "executable.resolveLinks"
)

const (
	MemoryMsgTitlePrompt = "memory.titlePrompt"

	MemoryMsgDescriptionPrompt = "memory.descriptionPrompt"

	MemoryMsgBodyPrompt    = "memory.bodyPrompt"
	MemoryMsgConfirmPrompt = "memory.confirmPrompt"
	MemoryMsgDeletePrompt  = "memory.deletePrompt"
)

const (
	MemoryMsgProject        = "memory.project"
	MemoryMsgProjects       = "memory.projects"
	MemoryMsgMemories       = "memory.memories"
	MemoryMsgMemory         = "memory.memory"
	MemoryMsgPreference     = "memory.preference"
	MemoryMsgDescription    = "memory.description"
	MemoryMsgKind           = "memory.kind"
	MemoryMsgTitle          = "memory.title"
	MemoryMsgStatus         = "memory.status"
	MemoryMsgVersion        = "memory.version"
	MemoryMsgUpdatedAt      = "memory.updatedAt"
	MemoryMsgCursor         = "memory.cursor"
	MemoryMsgQuota          = "memory.quota"
	MemoryMsgProjectVersion = "memory.projectVersion"
	MemoryMsgCharacters     = "memory.characters"
	MemoryMsgQuotaTable     = "memory.quotaTable"
	MemoryMsgEmpty          = "memory.empty"
	MemoryMsgCreated        = "memory.created"
	MemoryMsgUpdated        = "memory.updated"
	MemoryMsgDeleted        = "memory.deleted"
	MemoryMsgPublished      = "memory.published"
	MemoryMsgEdited         = "memory.edited"
	MemoryMsgRemoved        = "memory.removed"
	MemoryMsgSet            = "memory.set"
	MemoryMsgCleared        = "memory.cleared"
	MemoryMsgReceipt        = "memory.receipt"
	MemoryMsgDryRun         = "memory.dryRun"
	MemoryMsgPreview        = "memory.preview"
	MemoryMsgHost           = "memory.host"
	MemoryMsgUser           = "memory.user"
	MemoryMsgAction         = "memory.action"
	MemoryMsgBefore         = "memory.before"
	MemoryMsgAfter          = "memory.after"
	MemoryMsgFailure        = "memory.failure"
	MemoryMsgReason         = "memory.reason"
	MemoryMsgDimension      = "memory.dimension"
	MemoryMsgUsage          = "memory.usage"
	MemoryMsgRemaining      = "memory.remaining"
	MemoryMsgOverBy         = "memory.overBy"
	MemoryMsgDelta          = "memory.delta"
	MemoryMsgConfirmHint    = "memory.confirmHint"
	MemoryMsgTerminalHint   = "memory.terminalHint"
	MemoryMsgExample        = "memory.example"
	MemoryMsgBody           = "memory.body"
	MemoryMsgID             = "memory.id"
	MemoryMsgTrace          = "memory.trace"
)

const MemoryMsgPendingMismatch = "memory.pendingMismatch"

const (
	ModelMsgExportCapacity        = "model.exportCapacity"
	ModelMsgExportRequired        = "model.exportRequired"
	ModelMsgExportConflict        = "model.exportConflict"
	ModelMsgExportUnknownAlias    = "model.exportUnknownAlias"
	ModelMsgExportChooseProvider  = "model.exportChooseProvider"
	ModelMsgExportUnknownProvider = "model.exportUnknownProvider"
	ModelMsgExportReview          = "model.exportReview"
	ModelMsgExportPreview         = "model.exportPreview"
	ModelMsgExportSuccess         = "model.exportSuccess"
	ModelMsgExportAffected        = "model.exportAffected"
	ModelMsgExportRemoved         = "model.exportRemoved"
)

const (
	ModelMsgExportTitle       = "model.exportTitle"
	ModelMsgStepModels        = "model.stepModels"
	ModelMsgStepHarness       = "model.stepHarness"
	ModelMsgStepProtocol      = "model.stepProtocol"
	ModelMsgModelsDoneFormat  = "model.modelsDoneFormat"
	ModelMsgStepProvider      = "model.stepProvider"
	ModelMsgStepReview        = "model.stepReview"
	ModelMsgFilterPlaceholder = "model.filterPlaceholder"
	ModelMsgSelectedFormat    = "model.selectedFormat"
	ModelMsgModelsHelp        = "model.modelsHelp"
	ModelMsgCompactHelp       = "model.compactHelp"
	ModelMsgFilterHelp        = "model.filterHelp"
	ModelMsgEmptyMatches      = "model.emptyMatches"
	ModelMsgEmptyHelp         = "model.emptyHelp"
	ModelMsgColumnModel       = "model.columnModel"
	ModelMsgColumnContext     = "model.columnContext"
	ModelMsgColumnOutput      = "model.columnOutput"
	ModelMsgOutputHint        = "model.outputHint"
	ModelMsgModelsRequired    = "model.modelsRequired"
)

const (
	ModelMsgActionNext        = "model.actionNext"
	ModelMsgActionExport      = "model.actionExport"
	ModelMsgHarnessPrompt     = "model.harnessPrompt"
	ModelMsgFixedProtocol     = "model.fixedProtocol"
	ModelMsgSelectKeys        = "model.selectKeys"
	ModelMsgProviderPrompt    = "model.providerPrompt"
	ModelMsgChoiceHint        = "model.choiceHint"
	ModelMsgProviderKeys      = "model.providerKeys"
	ModelMsgCurrentMark       = "model.currentMark"
	ModelMsgDefaultMark       = "model.defaultMark"
	ModelMsgProtocolPrompt    = "model.protocolPrompt"
	ModelMsgLabelKeepEach     = "model.labelKeepEach"
	ModelMsgNewProviderLabel  = "model.newProviderLabel"
	ModelMsgActionReview      = "model.actionReview"
	ModelMsgAffectedFormat    = "model.affectedFormat"
	ModelMsgRemovedFormat     = "model.removedFormat"
	ModelMsgReviewPrompt      = "model.reviewPrompt"
	ModelMsgReviewKeys        = "model.reviewKeys"
	ModelMsgMissingConnection = "model.missingConnection"
)

const (
	ModelMsgChooseProvider          = "model.chooseProvider"
	ModelMsgMissingExportConnection = "model.missingExportConnection"
	ModelMsgOneProviderPerFile      = "model.oneProviderPerFile"
	ModelMsgUnsupportedProtocol     = "model.unsupportedProtocol"
	ModelMsgUnknownTarget           = "model.unknownTarget"
)

const (
	ModelMsgReadExportFile             = "model.readExportFile"
	ModelMsgReadPreviousBackup         = "model.readPreviousBackup"
	ModelMsgInvalidDSHPatch            = "model.invalidDSHPatch"
	ModelMsgInvalidMiniMaxProvider     = "model.invalidMiniMaxProvider"
	ModelMsgInvalidJSON                = "model.invalidJSON"
	ModelMsgConflictingOpenCodeFormats = "model.conflictingOpenCodeFormats"
	ModelMsgInvalidProviders           = "model.invalidProviders"
	ModelMsgInvalidProvider            = "model.invalidProvider"
	ModelMsgInvalidLegacyProvider      = "model.invalidLegacyProvider"
	ModelMsgConflictingLegacyProtocols = "model.conflictingLegacyProtocols"
	ModelMsgMixedAdapters              = "model.mixedAdapters"
	ModelMsgUnknownProtocol            = "model.unknownProtocol"
	ModelMsgInvalidProviderModel       = "model.invalidProviderModel"
	ModelMsgModelOverride              = "model.modelOverride"
	ModelMsgInvalidOpenCodeModels      = "model.invalidOpenCodeModels"
	ModelMsgInvalidProviderModels      = "model.invalidProviderModels"
	ModelMsgMiniMaxIDTaken             = "model.miniMaxIDTaken"
	ModelMsgInvalidMiniMaxProtocol     = "model.invalidMiniMaxProtocol"
	ModelMsgUnknownQoderID             = "model.unknownQoderID"
	ModelMsgInvalidQoderProtocol       = "model.invalidQoderProtocol"
)

const (
	ModelMsgReadConfigFile   = "model.readConfigFile"
	ModelMsgDecodeConfigFile = "model.decodeConfigFile"
	ModelMsgEncodeConfigFile = "model.encodeConfigFile"
)

const (
	ModelMsgResolveConfigPath   = "model.resolveConfigPath"
	ModelMsgStatConfigDir       = "model.statConfigDir"
	ModelMsgCreateConfigDir     = "model.createConfigDir"
	ModelMsgCheckDestinationDir = "model.checkDestinationDir"
	ModelMsgCleanWriteProbe     = "model.cleanWriteProbe"
	ModelMsgCloseWriteProbe     = "model.closeWriteProbe"
	ModelMsgCheckBackup         = "model.checkBackup"
	ModelMsgPreserveBackup      = "model.preserveBackup"
)

const (
	ModelMsgPartialWrite      = "model.partialWrite"
	ModelMsgWriteFailed       = "model.writeFailed"
	ModelMsgConfigWritten     = "model.configWritten"
	ModelMsgPreviewChanged    = "model.previewChanged"
	ModelMsgNotRegularBackup  = "model.notRegularBackup"
	ModelMsgCheckBackupPath   = "model.checkBackupPath"
	ModelMsgRestoreFailed     = "model.restoreFailed"
	ModelMsgBackupRetained    = "model.backupRetained"
	ModelMsgSecureConfigDir   = "model.secureConfigDir"
	ModelMsgStatQoderSettings = "model.statQoderSettings"
)

const (
	ModelMsgReadDSHPatch       = "model.readDSHPatch"
	ModelMsgParseDSHEntry      = "model.parseDSHEntry"
	ModelMsgDecodeDSHConfig    = "model.decodeDSHConfig"
	ModelMsgEncodeDSHEntry     = "model.encodeDSHEntry"
	ModelMsgCloseDSHEncoder    = "model.closeDSHEncoder"
	ModelMsgReadDSHCredentials = "model.readDSHCredentials"
)

const (
	ModelMsgEncodeMiniMaxProvider = "model.encodeMiniMaxProvider"
	ModelMsgEncodeMiniMaxConfig   = "model.encodeMiniMaxConfig"
	ModelMsgCloseMiniMaxEncoder   = "model.closeMiniMaxEncoder"
	ModelMsgReadMiniMaxConfig     = "model.readMiniMaxConfig"
	ModelMsgSingleMiniMaxDocument = "model.singleMiniMaxDocument"
	ModelMsgMiniMaxMapping        = "model.miniMaxMapping"
	ModelMsgMiniMaxScalarKeys     = "model.miniMaxScalarKeys"
	ModelMsgMiniMaxInherited      = "model.miniMaxInherited"
	ModelMsgMiniMaxShared         = "model.miniMaxShared"
	ModelMsgMiniMaxAnchored       = "model.miniMaxAnchored"
)

const (
	ModelMsgNeedInit             = "model.needInit"
	ModelMsgNonInteractive       = "model.nonInteractive"
	ModelMsgFetching             = "model.fetching"
	ModelMsgEmptyModels          = "model.emptyModels"
	ModelMsgResolveHome          = "model.resolveHome"
	ModelMsgRunWizard            = "model.runWizard"
	ModelMsgExportCanceled       = "model.exportCanceled"
	ModelMsgWritingFormat        = "model.writingFormat"
	ModelMsgDoneFormat           = "model.doneFormat"
	ModelMsgProviderPrefix       = "model.providerPrefix"
	ModelMsgProtocolPrefix       = "model.protocolPrefix"
	ModelMsgBaseURLPrefix        = "model.baseURLPrefix"
	ModelMsgConfigPrefix         = "model.configPrefix"
	ModelMsgBackupPrefix         = "model.backupPrefix"
	ModelMsgDshProfileMissing    = "model.dshProfileMissing"
	ModelMsgQoderSettingsMissing = "model.qoderSettingsMissing"
)

const (
	SetupMsgTerminalRequired = "setup.terminalRequired"
	SetupMsgConnectTitle     = "setup.connectTitle"
	SetupMsgHostPrompt       = "setup.hostPrompt"
	SetupMsgHostRequired     = "setup.hostRequired"
	SetupMsgHostScheme       = "setup.hostScheme"
	SetupMsgConnecting       = "setup.connecting"
	SetupMsgRetryConnection  = "setup.retryConnection"
	SetupMsgCheckAddress     = "setup.checkAddress"
	SetupMsgKeyTitle         = "setup.keyTitle"
	SetupMsgKeyPrompt        = "setup.keyPrompt"
	SetupMsgKeyRequired      = "setup.keyRequired"
	SetupMsgKeepKey          = "setup.keepKey"
	SetupMsgValidatingKey    = "setup.validatingKey"
	SetupMsgKeyFailure       = "setup.keyFailure"
	SetupMsgRetryKey         = "setup.retryKey"
	SetupMsgCheckKey         = "setup.checkKey"
	SetupMsgContinue         = "setup.continue"
	SetupMsgCancel           = "setup.cancel"
	SetupMsgCanceled         = "setup.canceled"
	SetupMsgFormFailed       = "setup.formFailed"
	SetupMsgSaveTitle        = "setup.saveTitle"
	SetupMsgSaving           = "setup.saving"
	SetupMsgDone             = "setup.done"
	SetupMsgConfigFile       = "setup.configFile"
	SetupMsgNextStep         = "setup.nextStep"
)

const (
	SetupMsgInitRequired   = "setup.initRequired"
	SetupMsgInitHint       = "setup.initHint"
	SetupMsgInteractiveKey = "setup.interactiveKey"
	SetupMsgMemoryCheck    = "setup.memoryCheck"
)

const SetupMsgMemoryKeyTitle = "setup.memoryKeyTitle"

const (
	SkillsMsgChanged = "skills.changed"

	SkillsMsgTTYRequired      = "skills.ttyRequired"
	SkillsMsgCLI              = "skills.cli"
	SkillsMsgMemory           = "skills.memory"
	SkillsMsgAgents           = "skills.agents"
	SkillsMsgBadPackage       = "skills.badPackage"
	SkillsMsgInvalidSelection = "skills.invalidSelection"
	SkillsMsgInvalidScope     = "skills.invalidScope"
	SkillsMsgInvalidTarget    = "skills.invalidTarget"
	SkillsMsgConflict         = "skills.conflict"
	SkillsMsgNew              = "skills.new"
	SkillsMsgSame             = "skills.same"
	SkillsMsgReplace          = "skills.replace"
	SkillsMsgDone             = "skills.done"
	SkillsMsgPreview          = "skills.preview"
	SkillsMsgSkillsPrompt     = "skills.skillsPrompt"
	SkillsMsgAgentsPrompt     = "skills.agentsPrompt"
	SkillsMsgFound            = "skills.found"
	SkillsMsgScope            = "skills.scope"
	SkillsMsgHere             = "skills.here"
	SkillsMsgGlobal           = "skills.global"
	SkillsMsgProject          = "skills.project"
	SkillsMsgDirect           = "skills.direct"
	SkillsMsgConfirm          = "skills.confirm"
	SkillsMsgYes              = "skills.yes"
	SkillsMsgNo               = "skills.no"
	SkillsMsgCanceled         = "skills.canceled"
	SkillsMsgNeedChoice       = "skills.needChoice"
)

const (
	StatusMsgTitle          = "status.title"
	StatusMsgChecking       = "status.checking"
	StatusMsgServer         = "status.server"
	StatusMsgNotInitialized = "status.notInitialized"
	StatusMsgInitHint       = "status.initHint"
	StatusMsgAuth           = "status.auth"
	StatusMsgNotConfigured  = "status.notConfigured"
	StatusMsgKeyValid       = "status.keyValid"
	StatusMsgKeyInvalid     = "status.keyInvalid"
	StatusMsgProviders      = "status.providers"
	StatusMsgProviderLabel  = "status.providerLabel"
	StatusMsgMissing        = "status.missing"
	StatusMsgNoneFound      = "status.noneFound"
	StatusMsgListSeparator  = "status.listSeparator"
)

const (
	UIMsgCommandFailed = "ui.commandFailed"
	UIMsgRenderFailure = "ui.renderFailure"
	UIMsgAborted       = "ui.aborted"
	UIMsgActionFailure = "ui.actionFailure"
	UIMsgReachable     = "ui.reachable"
	UIMsgServer        = "ui.server"
)

const UpdateMsgInvalidSkillsVersion = "update.invalidSkillsVersion"

const (
	UpdateMsgAvailable           = "update.available"
	UpdateMsgUpToDate            = "update.upToDate"
	UpdateMsgUpdated             = "update.updated"
	UpdateMsgDownloading         = "update.downloading"
	UpdateMsgUnknownVersion      = "update.unknownVersion"
	UpdateMsgInvalidChecksum     = "update.invalidChecksum"
	UpdateMsgInvalidChecksumFile = "update.invalidChecksumFile"
	UpdateMsgMissingBinary       = "update.missingBinary"
	UpdateMsgUnsupportedPlatform = "update.unsupportedPlatform"
	UpdateMsgRedirectLimit       = "update.redirectLimit"
	UpdateMsgInsecureSource      = "update.insecureSource"
	UpdateMsgAssetRejected       = "update.assetRejected"
	UpdateMsgArchiveTooLarge     = "update.archiveTooLarge"
	UpdateMsgBinaryTooLarge      = "update.binaryTooLarge"
	UpdateMsgCreateProbe         = "update.createProbe"
	UpdateMsgProbeFailed         = "update.probeFailed"
	UpdateMsgCreateDownload      = "update.createDownload"
	UpdateMsgDownloadFailed      = "update.downloadFailed"
	UpdateMsgReadFailed          = "update.readFailed"
	UpdateMsgOpenArchive         = "update.openArchive"
	UpdateMsgReadArchive         = "update.readArchive"
	UpdateMsgExtractFailed       = "update.extractFailed"
	UpdateMsgReadOnly            = "update.readOnly"
	UpdateMsgParseSource         = "update.parseSource"
)
