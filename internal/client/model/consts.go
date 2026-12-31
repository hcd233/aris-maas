package model

import "github.com/hcd233/aris-maas/internal/common/constant"

const (
	msgExportCapacity        = "model.exportCapacity"
	msgExportRequired        = "model.exportRequired"
	msgExportConflict        = "model.exportConflict"
	msgExportUnknownAlias    = "model.exportUnknownAlias"
	msgExportChooseProvider  = "model.exportChooseProvider"
	msgExportUnknownProvider = "model.exportUnknownProvider"
	msgExportReview          = "model.exportReview"
	msgExportPreview         = "model.exportPreview"
	msgExportSuccess         = "model.exportSuccess"
	msgExportAffected        = "model.exportAffected"
	msgExportRemoved         = "model.exportRemoved"
	providerSeparator        = "="
	protocolArrow            = " → "
	exportHeading            = "# "
	exportItem               = "- "
)

const (
	writeProbePattern = ".aris-write-*"
	tokenThousands    = 1000
	fullHelpWidth     = 58
	privateDirMode    = 0o700
	privateFileMode   = 0o600
	openCodeSettings  = "settings"
	headerAPIKey      = "x-api-key"
	keyTools          = "tools"
	keyTemperature    = "temperature"
	keyOutput         = "output"
	keyReasoning      = "reasoning"
	keySupported      = "supported"
	keyEffort         = "effort"
	keyLimit          = "limit"
	keyCapabilities   = "capabilities"
	keyCost           = "cost"
	keyCache          = "cache"
	keyRead           = "read"
	keyWrite          = "write"
	labelChat         = "OpenAI Chat Completions"
	labelResponses    = "OpenAI Responses"
	labelMessages     = "Anthropic Messages"
	unknownSize       = "—"
	millionSuffix     = "M"
	thousandSuffix    = "K"
	exactMultiple     = 0
)

const (
	emptyText        = ""
	emptyLength      = 0
	firstIndex       = 0
	indexStep        = 1
	singleChoice     = 1
	unsetProtocol    = ""
	missingLimit     = 0
	backupSuffix     = ".bak"
	hiddenFilePrefix = "."
	urlPathSeparator = "/"
)

// 向导按键与屏幕布局。按键值不随提示语言变化。
const (
	keyFilter         = "/"
	keySpace          = " "
	keyYes            = "y"
	keyYesUpper       = "Y"
	keyNo             = "n"
	keyNoUpper        = "N"
	moveUp            = -1
	moveDown          = 1
	dropRune          = -1
	minDimension      = 1
	maxListRows       = 10
	frameRows         = 7
	compactFooterRows = 2
	compactHeaderRows = 2
	compactPromptRows = 1
	noPadding         = 0
	minGap            = 1
	backspaceRunes    = 1
	centerDivisor     = 2
	minModelWidth     = 24
	columnWidth       = 10
	contextColumn     = 1
	outputColumn      = 2
	filterReserve     = 5
	stepSeparator     = "  ──  "
	brandTitle        = "◆ aris"
	scrollFormat      = " · ↑↓ %d/%d"
	ruleGlyph         = "─"
	ellipsis          = "…"
	caret             = "▏"
	filterPrefix      = "/ "
	space             = " "
	cursorPrefix      = "❯ "
	rowIndent         = "  "
	columnIndent      = "      "
	checkedBox        = "[✓] "
	uncheckedBox      = "[ ] "
	detailPrefix      = "↳ "
	detailSeparator   = " · "
	successPrefix     = "✓ "
	warningPrefix     = "! "
	homePrefix        = "~/"
	postPrefix        = "POST "
	previousPrefix    = "− "
	nextPrefix        = "+ "
	affectedPrefix    = "  · "
	removedPrefix     = "  − "
)

const (
	modelsStepIndex = iota
	harnessStepIndex
	protocolStepIndex
)

const (
	msgExportTitle       = "model.exportTitle"
	msgStepModels        = "model.stepModels"
	msgStepHarness       = "model.stepHarness"
	msgStepProtocol      = "model.stepProtocol"
	msgModelsDoneFormat  = "model.modelsDoneFormat"
	msgStepProvider      = "model.stepProvider"
	msgStepReview        = "model.stepReview"
	msgFilterPlaceholder = "model.filterPlaceholder"
	msgSelectedFormat    = "model.selectedFormat"
	msgModelsHelp        = "model.modelsHelp"
	msgCompactHelp       = "model.compactHelp"
	msgFilterHelp        = "model.filterHelp"
	msgEmptyMatches      = "model.emptyMatches"
	msgEmptyHelp         = "model.emptyHelp"
	msgColumnModel       = "model.columnModel"
	msgColumnContext     = "model.columnContext"
	msgColumnOutput      = "model.columnOutput"
	msgOutputHint        = "model.outputHint"
	msgModelsRequired    = "model.modelsRequired"
)

const (
	msgActionNext        = "model.actionNext"
	msgActionExport      = "model.actionExport"
	msgHarnessPrompt     = "model.harnessPrompt"
	msgFixedProtocol     = "model.fixedProtocol"
	msgSelectKeys        = "model.selectKeys"
	msgProviderPrompt    = "model.providerPrompt"
	msgChoiceHint        = "model.choiceHint"
	msgProviderKeys      = "model.providerKeys"
	msgCurrentMark       = "model.currentMark"
	msgDefaultMark       = "model.defaultMark"
	msgProtocolPrompt    = "model.protocolPrompt"
	msgLabelKeepEach     = "model.labelKeepEach"
	msgNewProviderLabel  = "model.newProviderLabel"
	msgActionReview      = "model.actionReview"
	msgAffectedFormat    = "model.affectedFormat"
	msgRemovedFormat     = "model.removedFormat"
	msgReviewPrompt      = "model.reviewPrompt"
	msgReviewKeys        = "model.reviewKeys"
	msgMissingConnection = "model.missingConnection"
)

const (
	msgChooseProvider          = "model.chooseProvider"
	msgMissingExportConnection = "model.missingExportConnection"
	msgOneProviderPerFile      = "model.oneProviderPerFile"
	msgUnsupportedProtocol     = "model.unsupportedProtocol"
	msgUnknownTarget           = "model.unknownTarget"
)

const (
	msgReadExportFile             = "model.readExportFile"
	msgReadPreviousBackup         = "model.readPreviousBackup"
	msgInvalidDSHPatch            = "model.invalidDSHPatch"
	msgInvalidMiniMaxProvider     = "model.invalidMiniMaxProvider"
	msgInvalidJSON                = "model.invalidJSON"
	msgConflictingOpenCodeFormats = "model.conflictingOpenCodeFormats"
	msgInvalidProviders           = "model.invalidProviders"
	msgInvalidProvider            = "model.invalidProvider"
	msgInvalidLegacyProvider      = "model.invalidLegacyProvider"
	msgConflictingLegacyProtocols = "model.conflictingLegacyProtocols"
	msgMixedAdapters              = "model.mixedAdapters"
	msgUnknownProtocol            = "model.unknownProtocol"
	msgInvalidProviderModel       = "model.invalidProviderModel"
	msgModelOverride              = "model.modelOverride"
	msgInvalidOpenCodeModels      = "model.invalidOpenCodeModels"
	msgInvalidProviderModels      = "model.invalidProviderModels"
	msgMiniMaxIDTaken             = "model.miniMaxIDTaken"
	msgInvalidMiniMaxProtocol     = "model.invalidMiniMaxProtocol"
	msgUnknownQoderID             = "model.unknownQoderID"
	msgInvalidQoderProtocol       = "model.invalidQoderProtocol"
)

const (
	msgReadConfigFile   = "model.readConfigFile"
	msgDecodeConfigFile = "model.decodeConfigFile"
	msgEncodeConfigFile = "model.encodeConfigFile"
)

const (
	msgResolveConfigPath   = "model.resolveConfigPath"
	msgStatConfigDir       = "model.statConfigDir"
	msgCreateConfigDir     = "model.createConfigDir"
	msgCheckDestinationDir = "model.checkDestinationDir"
	msgCleanWriteProbe     = "model.cleanWriteProbe"
	msgCloseWriteProbe     = "model.closeWriteProbe"
	msgCheckBackup         = "model.checkBackup"
	msgPreserveBackup      = "model.preserveBackup"
)

const (
	msgPartialWrite      = "model.partialWrite"
	msgWriteFailed       = "model.writeFailed"
	msgConfigWritten     = "model.configWritten"
	msgPreviewChanged    = "model.previewChanged"
	msgNotRegularBackup  = "model.notRegularBackup"
	msgCheckBackupPath   = "model.checkBackupPath"
	msgRestoreFailed     = "model.restoreFailed"
	msgBackupRetained    = "model.backupRetained"
	msgSecureConfigDir   = "model.secureConfigDir"
	msgStatQoderSettings = "model.statQoderSettings"
)

// yaml.Node 的映射内容按键、值交替排列。
const (
	yamlPairSize          = 2
	yamlValueOffset       = 1
	yamlCommentPrefix     = "#"
	yamlKeySuffix         = ":"
	yamlIndentPrefix      = " "
	yamlRefsHeader        = clientModelKeyRefs + yamlKeySuffix
	missingLine           = -1
	dshPlainScalarPattern = `^[A-Za-z0-9._~+/=:-]+$`
)

const (
	msgReadDSHPatch       = "model.readDSHPatch"
	msgParseDSHEntry      = "model.parseDSHEntry"
	msgDecodeDSHConfig    = "model.decodeDSHConfig"
	msgEncodeDSHEntry     = "model.encodeDSHEntry"
	msgCloseDSHEncoder    = "model.closeDSHEncoder"
	msgReadDSHCredentials = "model.readDSHCredentials"
)

const (
	msgEncodeMiniMaxProvider = "model.encodeMiniMaxProvider"
	msgEncodeMiniMaxConfig   = "model.encodeMiniMaxConfig"
	msgCloseMiniMaxEncoder   = "model.closeMiniMaxEncoder"
	msgReadMiniMaxConfig     = "model.readMiniMaxConfig"
	msgSingleMiniMaxDocument = "model.singleMiniMaxDocument"
	msgMiniMaxMapping        = "model.miniMaxMapping"
	msgMiniMaxScalarKeys     = "model.miniMaxScalarKeys"
	msgMiniMaxInherited      = "model.miniMaxInherited"
	msgMiniMaxShared         = "model.miniMaxShared"
	msgMiniMaxAnchored       = "model.miniMaxAnchored"
)

// Codex TOML：保留表头、转义和字段原文，不参与界面翻译。
const (
	tomlTablePattern         = `^\s*\[{1,2}\s*[A-Za-z0-9_."'-]+(?:\s*\.\s*[A-Za-z0-9_."'-]+)*\s*\]{1,2}\s*(?:#.*)?$`
	tomlProviderPatternStart = `^\s*\[\s*model_providers\s*\.\s*["']?`
	tomlProviderPatternEnd   = `["']?\s*\]\s*(?:#.*)?$`
	tomlLegacyProviderIDs    = `(?:` + constant.LegacyProjectName + `|` + clientModelLegacyProviderID + `)`
	tomlProfileIDPattern     = `^(\s*["']?model_provider["']?\s*=\s*["'])` + tomlLegacyProviderIDs + `(["']\s*(?:#.*)?)$`
	tomlProfileProviderValue = `${1}` + clientModelProviderID + `${2}`
	tomlProfilesPattern      = `^\s*\[\s*profiles\s*\.`
	tomlMemoriesPattern      = `^\s*\[\s*"?memories"?\s*\]\s*(?:#.*)?$`
	tomlRootKeysPattern      = `^\s*(model|model_provider|model_context_window)\s*=`
	tomlMemoryKeyPattern     = `^\s*(?:extract_model|consolidation_model)\s*=`
	tomlRootModelPattern     = `^\s*model\s*=`
	tomlMultilineBasic       = `"""`
	tomlMultilineLiteral     = `'''`
	tomlEscapedQuote         = `\"`
	tomlAssignment           = "="
	tomlModelPrefix          = "model = "
	tomlProviderPrefix       = "model_provider = "
	tomlContextPrefix        = "model_context_window = "
	tomlProviderStart        = `[model_providers.`
	tomlTableEnd             = `]`
	tomlNamePrefix           = `name = `
	tomlBaseURLPrefix        = `base_url = `
	tomlWireAPI              = `wire_api = "responses"`
	tomlTokenPrefix          = `experimental_bearer_token = `
	tomlExtractPrefix        = "extract_model = "
	tomlConsolidationPrefix  = "consolidation_model = "
	tomlMemoriesSection      = "[memories]"
)

const (
	modelsStage = iota + 1
	harnessStage
	connectionStage
	protocolStage
	reviewStage
	finishedStage
)

const (
	defaultWidth    = 80
	defaultHeight   = 24
	apiResponses    = "openai-responses"
	apiMessages     = "anthropic-messages"
	openCodePackage = "package"
	sdkMessages     = "@ai-sdk/anthropic"
	sdkResponses    = "@ai-sdk/openai"
	modernChat      = "@opencode/ai/providers/openai-compatible"
	modernResponses = "@opencode/ai/providers/openai-compatible/responses"
	modernMessages  = "@opencode/ai/providers/anthropic-compatible"
	// clientModelProviderID 本工具写入各 harness 的 provider 标识
	clientModelProviderID = constant.ProjectName
	// clientModelLegacyProviderID 品牌升级前的 provider 标识。
	// 导出时把旧键整体迁移到新键并删除旧键，避免用户配置里留下孤儿 provider。
	clientModelLegacyProviderID = "aris-proxy"
	// clientModelTargetOpenCode OpenCode 目标标识
	clientModelTargetOpenCode = "opencode"
	// clientModelTargetPi Pi 目标标识
	clientModelTargetPi = "pi"
	// clientModelTargetCodex Codex 目标标识
	clientModelTargetCodex = "codex"
	// clientModelTargetClaudeCode Claude Code 目标标识
	clientModelTargetClaudeCode = "claude-code"
	// clientModelTargetDSH DSH（DeepSeek Harness）目标标识
	clientModelTargetDSH = "dsh"
	// clientModelTargetQoder Qoder 目标标识
	clientModelTargetQoder       = "qoder"
	clientModelTargetMiniMaxCode = "minimax-code"
	// clientModelDefaultContext context 缺省值
	clientModelDefaultContext = 128000
	// clientModelOpenCodeDefaultOutput OpenCode output 缺省值
	clientModelOpenCodeDefaultOutput = 64000
	// clientModelPiDefaultMaxTokens Pi maxTokens 缺省值
	clientModelPiDefaultMaxTokens = 16384
	// clientModelOpenCodeNPM OpenCode provider npm 包名
	clientModelOpenCodeNPM = "@ai-sdk/openai-compatible"
	// clientModelOneMContext 1M 上下文阈值（达到则 Claude Code alias 加 [1m] 后缀）
	clientModelOneMContext = 1_000_000
	// clientModelClaudeOneMSuffix Claude Code 1M 上下文模型名后缀
	clientModelClaudeOneMSuffix = "[1m]"

	clientModelKeyModels = "models"
	clientModelKeyName   = "name"
	clientModelKeyAPIKey = "apiKey"
	clientModelKeyAPI    = "api"
	clientModelAPIOpenAI = "openai-completions"
	clientModelKeyID     = "id"
	// clientModelKeyProviders Pi models.json 顶层 provider 包裹键
	clientModelKeyProviders = "providers"
	// clientModelKeyBaseUrl Pi provider 的 baseUrl 字段（Pi 用小写 url，与 OpenCode 的 baseURL 不同）
	clientModelKeyBaseUrl = "baseUrl"
	// clientModelKeyProvider OpenCode opencode.json 顶层 provider 包裹键
	clientModelKeyProvider = "provider"
	// clientModelKeyNPM OpenCode provider 的 npm 包字段
	clientModelKeyNPM = "npm"
	// clientModelKeyOptions OpenCode provider 的 options 块
	clientModelKeyOptions = "options"
	// clientModelKeyBaseURL OpenCode provider 的 baseURL 字段（大小写与 Pi 的 baseUrl 不同）
	clientModelKeyBaseURL = "baseURL"
	// clientModelKeyHeaders OpenCode provider 的 headers 块
	clientModelKeyHeaders = "headers"
	// clientModelKeyContextWindow DSH 模型上下文窗口
	clientModelKeyContextWindow = "contextWindow"
	// clientModelKeyMaxTokens DSH 模型单次输出上限
	clientModelKeyMaxTokens = "maxTokens"
	// clientModelKeyInput DSH 模型输入模态
	clientModelKeyInput = "input"
	// clientModelKeyDisplayName DSH provider 展示名
	clientModelKeyDisplayName = "displayName"
	// clientModelKeyAPIKeyEnv DSH provider 的凭证引用名
	clientModelKeyAPIKeyEnv = "apiKeyEnv"
	// clientModelKeyRefs DSH 凭证文件的名字引用块
	clientModelKeyRefs = "refs"
	// clientModelKeyType Qoder provider 类型字段
	clientModelKeyType = "type"
	// clientModelKeyProtocol Qoder provider 协议字段
	clientModelKeyProtocol = "protocol"
	// clientModelKeyAuthType Qoder provider 鉴权方式字段
	clientModelKeyAuthType = "authType"
	// clientModelKeyModel Qoder 模型条目的模型名（也是 provider 的默认模型字段）
	clientModelKeyModel      = "model"
	clientModelKeySmallModel = "small_model"

	clientModelOpenCodePath      = ".config/opencode/opencode.json"
	clientModelPiPath            = ".pi/agent/models.json"
	clientModelMiniMaxDir        = ".minimax"
	clientModelMiniMaxConfig     = "config.yaml"
	clientModelMiniMaxDataEnv    = "MINIMAX_DATA_DIR"
	clientModelMavisDataEnv      = "MAVIS_DATA_DIR"
	clientModelMiniMaxCustomKind = "custom"
	clientModelMiniMaxManual     = "manual"
	qoderAnthropic               = "anthropic"
	qoderAPIKey                  = "api-key"
	// clientModelCodexPath codex config 路径
	clientModelCodexPath = ".codex/config.toml"
	// clientModelClaudeCodePath claude code settings 路径
	clientModelClaudeCodePath = ".claude/settings.json"
	// clientModelQoderPath Qoder 国际版 settings 路径（相对 home）
	clientModelQoderPath = ".qoder/settings.json"
	// clientModelQoderCNPath Qoder 国内版 settings 路径（相对 home）
	clientModelQoderCNPath = ".qoder-cn/settings.json"
	// clientModelQoderProviderPrefix Qoder 自定义 provider 键前缀（与 Qoder UI 生成的键一致）
	clientModelQoderProviderPrefix = "qoder-custom-"
	// clientModelQoderProviderType Qoder provider 类型
	clientModelQoderProviderType = "openai-compatible"
	// clientModelQoderProtocol Qoder provider 协议
	clientModelQoderProtocol = "openai"
	// clientModelQoderAuthType Qoder provider 鉴权方式
	clientModelQoderAuthType = "bearer"
	// clientModelQoderThinkingMode Qoder 思考模式（openai 协议固定 enabled）
	clientModelQoderThinkingMode = "enabled"
	// clientModelQoderDefaultOutput Qoder maxOutputTokens 缺省值
	clientModelQoderDefaultOutput = 8192
	// clientModelDSHProfilesPath DSH profile 根目录（相对 home）
	clientModelDSHProfilesPath = ".dsh/profiles"
	// clientModelDSHPatchFile DSH profile 的补丁层文件名
	clientModelDSHPatchFile = "cordis.patch.yml"
	// clientModelDSHCredentialsFile DSH 凭证文件名（相对 DSH home）
	clientModelDSHCredentialsFile = ".credentials.yaml"
	// clientModelDSHDefaultProfile 无显式 profile 时优先使用的 profile 名
	clientModelDSHDefaultProfile = "desktop"
	// clientModelDSHEntryID DSH llm provider 条目的 patch id
	clientModelDSHEntryID = "llm-pi-ai"
	// clientModelDSHEntryName 该条目对应的 DSH 插件包名
	clientModelDSHEntryName = "@deepseek-ai/dsh-llm-pi-ai"
	// clientModelDSHProviderID 本工具写入 DSH providers 的 provider 标识
	clientModelDSHProviderID = "aris"
	// clientModelDSHProviderDisplayName provider 缺省展示名
	clientModelDSHProviderDisplayName = "Aris"
	// clientModelDSHCredentialRef 凭证引用名：同时写进 apiKeyEnv 与 credentials.refs
	clientModelDSHCredentialRef = "ARIS_API_KEY"
	// clientModelDSHPatchEntryPrefix patch 条目的 id 行前缀
	clientModelDSHPatchEntryPrefix = "- id: "
	// clientModelYAMLListItemPrefix YAML 顶层列表项前缀
	clientModelYAMLListItemPrefix = "- "
	// clientModelYAMLIndent YAML 两空格缩进
	clientModelYAMLIndent = "  "
	// clientModelYAMLKeySep YAML 键值分隔符
	clientModelYAMLKeySep = ": "
	// clientModelDSHCredentialsHeader 凭证文件缺失时的最小骨架
	clientModelDSHCredentialsHeader = "version: 1\nrecords: {}\n"
	// clientModelDSHNameWordSep 模型展示名的分词分隔符（alias 按 `-` 分词后逐词首字母大写）
	clientModelDSHNameWordSep = "-"

	clientModelLabelOpenCode   = "OpenCode"
	clientModelLabelPi         = "Pi"
	clientModelLabelCodex      = "Codex"
	clientModelLabelClaudeCode = "Claude Code"
	// clientModelLabelDSH DSH 展示名
	clientModelLabelDSH = "DSH"
	// clientModelLabelQoder Qoder 展示名
	clientModelLabelQoder       = "Qoder"
	clientModelLabelMiniMaxCode = "MiniMax Code"

	clientModelAuthBearer   = "Bearer "
	clientModelParentRel    = ".."
	clientModelParentRelSep = "../"

	// clientModelLabelArisMaaS Codex provider 展示名
	clientModelLabelArisMaaS = "Aris MaaS"
	// clientModelDefaultMemoryModel memories 表模型缺省值
	clientModelDefaultMemoryModel = ""
	// clientModelKeyEnv Claude Code settings.json 的 env 键
	clientModelKeyEnv = "env"
	// clientModelKeyReasoningEfforts DSH 模型推理强度映射键（思考级别 → 上游 reasoning_effort 值）
	clientModelKeyReasoningEfforts = "reasoningEfforts"
	// clientModelThinkingLevelOff Pi / DSH 的「关闭思考」级别；对应上游 reasoning_effort=none
	clientModelThinkingLevelOff = "off"
	// clientModelYAMLNullTag YAML null 标签（DSH reasoningEfforts 的 off: null）
	clientModelYAMLNullTag = "!!null"
	// YAML 合并键不是普通字段；直接覆盖继承的映射可能丢失用户配置。
	clientModelYAMLMergeTag = "!!merge"

	claudeEnvBaseURL   = "ANTHROPIC_BASE_URL"
	claudeEnvAuthToken = "ANTHROPIC_AUTH_TOKEN"

	clientModelCRLF = "\r\n"
	clientModelLF   = "\n"
)

const (
	msgNeedInit             = "model.needInit"
	msgNonInteractive       = "model.nonInteractive"
	msgFetching             = "model.fetching"
	msgEmptyModels          = "model.emptyModels"
	msgResolveHome          = "model.resolveHome"
	msgRunWizard            = "model.runWizard"
	msgExportCanceled       = "model.exportCanceled"
	msgWritingFormat        = "model.writingFormat"
	msgDoneFormat           = "model.doneFormat"
	msgProviderPrefix       = "model.providerPrefix"
	msgProtocolPrefix       = "model.protocolPrefix"
	msgBaseURLPrefix        = "model.baseURLPrefix"
	msgConfigPrefix         = "model.configPrefix"
	msgBackupPrefix         = "model.backupPrefix"
	msgDshProfileMissing    = "model.dshProfileMissing"
	msgQoderSettingsMissing = "model.qoderSettingsMissing"
)
