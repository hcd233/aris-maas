package constant

const (
	ClientModelProviderSeparator = "="
	ClientModelProtocolArrow     = " → "
	ClientModelExportHeading     = "# "
	ClientModelExportItem        = "- "
)

const (
	ClientModelWriteProbePattern = ".aris-write-*"
	ClientModelTokenThousands    = 1000
	ClientModelFullHelpWidth     = 58

	ClientModelOpenCodeSettings = "settings"
	ClientModelHeaderAPIKey     = "x-api-key"
	ClientModelKeyTools         = "tools"
	ClientModelKeyTemperature   = "temperature"
	ClientModelKeyOutput        = "output"
	ClientModelKeyReasoning     = "reasoning"
	ClientModelKeySupported     = "supported"
	ClientModelKeyEffort        = "effort"
	ClientModelKeyLimit         = "limit"
	ClientModelKeyCapabilities  = "capabilities"
	ClientModelKeyCost          = "cost"
	ClientModelKeyCache         = "cache"
	ClientModelKeyRead          = "read"
	ClientModelKeyWrite         = "write"
	ClientModelLabelChat        = "OpenAI Chat Completions"
	ClientModelLabelResponses   = "OpenAI Responses"
	ClientModelLabelMessages    = "Anthropic Messages"
	ClientModelUnknownSize      = "—"
	ClientModelMillionSuffix    = "M"
	ClientModelThousandSuffix   = "K"
	ClientModelExactMultiple    = 0
)

const (
	ClientModelIndexStep        = 1
	ClientModelSingleChoice     = 1
	ClientModelUnsetProtocol    = ""
	ClientModelMissingLimit     = 0
	ClientModelBackupSuffix     = ".bak"
	ClientModelHiddenFilePrefix = "."
	ClientModelURLPathSeparator = "/"
)

// 向导按键与屏幕布局。按键值不随提示语言变化。
const (
	ClientModelKeyFilter   = "/"
	ClientModelKeySpace    = " "
	ClientModelKeyYes      = "y"
	ClientModelKeyYesUpper = "Y"
	ClientModelKeyNo       = "n"
	ClientModelKeyNoUpper  = "N"
	ClientModelMoveUp      = -1
	ClientModelMoveDown    = 1

	ClientModelMinDimension      = 1
	ClientModelMaxListRows       = 10
	ClientModelFrameRows         = 7
	ClientModelCompactFooterRows = 2
	ClientModelCompactHeaderRows = 2
	ClientModelCompactPromptRows = 1
	ClientModelNoPadding         = 0
	ClientModelMinGap            = 1
	ClientModelBackspaceRunes    = 1
	ClientModelCenterDivisor     = 2
	ClientModelMinModelWidth     = 24
	ClientModelColumnWidth       = 10
	ClientModelContextColumn     = 1
	ClientModelOutputColumn      = 2
	ClientModelFilterReserve     = 5
	ClientModelStepSeparator     = "  ──  "
	ClientModelBrandTitle        = "◆ aris"
	ClientModelScrollFormat      = " · ↑↓ %d/%d"
	ClientModelRuleGlyph         = "─"
	ClientModelEllipsis          = "…"
	ClientModelCaret             = "▏"
	ClientModelFilterPrefix      = "/ "

	ClientModelCursorPrefix    = "❯ "
	ClientModelColumnIndent    = "      "
	ClientModelCheckedBox      = "[✓] "
	ClientModelUncheckedBox    = "[ ] "
	ClientModelDetailPrefix    = "↳ "
	ClientModelDetailSeparator = " · "
	ClientModelSuccessPrefix   = "✓ "
	ClientModelWarningPrefix   = "! "
	ClientModelHomePrefix      = "~/"
	ClientModelPostPrefix      = "POST "
	ClientModelPreviousPrefix  = "− "
	ClientModelNextPrefix      = "+ "
	ClientModelAffectedPrefix  = "  · "
	ClientModelRemovedPrefix   = "  − "
)

// yaml.Node 的映射内容按键、值交替排列。
const (
	ClientModelYAMLPairSize          = 2
	ClientModelYAMLValueOffset       = 1
	ClientModelYAMLCommentPrefix     = "#"
	ClientModelYAMLKeySuffix         = ":"
	ClientModelYAMLIndentPrefix      = " "
	ClientModelYAMLRefsHeader        = ClientModelKeyRefs + ClientModelYAMLKeySuffix
	ClientModelMissingLine           = -1
	ClientModelDshPlainScalarPattern = `^[A-Za-z0-9._~+/=:-]+$`
)

// Codex TOML：保留表头、转义和字段原文，不参与界面翻译。
const (
	ClientModelTOMLProviders           = "model_providers"
	ClientModelTOMLProfiles            = "profiles"
	ClientModelTOMLMemories            = "memories"
	ClientModelTOMLModelProvider       = "model_provider"
	ClientModelTOMLContextWindow       = "model_context_window"
	ClientModelTOMLExtractModel        = "extract_model"
	ClientModelTOMLConsolidationModel  = "consolidation_model"
	ClientModelTOMLQuotes              = `"'`
	ClientModelTOMLModelPrefix         = "model = "
	ClientModelTOMLProviderPrefix      = "model_provider = "
	ClientModelTOMLContextPrefix       = "model_context_window = "
	ClientModelTOMLProviderStart       = `[model_providers.`
	ClientModelTOMLTableEnd            = `]`
	ClientModelTOMLNamePrefix          = `name = `
	ClientModelTOMLBaseURLPrefix       = `base_url = `
	ClientModelTOMLWireAPI             = `wire_api = "responses"`
	ClientModelTOMLTokenPrefix         = `experimental_bearer_token = `
	ClientModelTOMLExtractPrefix       = "extract_model = "
	ClientModelTOMLConsolidationPrefix = "consolidation_model = "
	ClientModelTOMLMemoriesSection     = "[memories]"
)

const (
	ClientModelDefaultWidth    = 80
	ClientModelDefaultHeight   = 24
	ClientModelApiResponses    = "openai-responses"
	ClientModelApiMessages     = "anthropic-messages"
	ClientModelOpenCodePackage = "package"
	ClientModelSdkMessages     = "@ai-sdk/anthropic"
	ClientModelSdkResponses    = "@ai-sdk/openai"
	ClientModelModernChat      = "@opencode/ai/providers/openai-compatible"
	ClientModelModernResponses = "@opencode/ai/providers/openai-compatible/responses"
	ClientModelModernMessages  = "@opencode/ai/providers/anthropic-compatible"

	// ClientModelLegacyProviderID 品牌升级前的 provider 标识。
	// 导出时把旧键整体迁移到新键并删除旧键，避免用户配置里留下孤儿 provider。
	ClientModelLegacyProviderID = "aris-proxy"
	// ClientModelTargetOpenCode OpenCode 目标标识
	ClientModelTargetOpenCode = "opencode"
	// ClientModelTargetPi Pi 目标标识
	ClientModelTargetPi = "pi"
	// ClientModelTargetCodex Codex 目标标识
	ClientModelTargetCodex = "codex"
	// ClientModelTargetClaudeCode Claude Code 目标标识
	ClientModelTargetClaudeCode = "claude-code"
	// ClientModelTargetDSH DSH（DeepSeek Harness）目标标识
	ClientModelTargetDSH = "dsh"
	// ClientModelTargetQoder Qoder 目标标识
	ClientModelTargetQoder       = "qoder"
	ClientModelTargetMiniMaxCode = "minimax-code"
	// ClientModelDefaultContext context 缺省值
	ClientModelDefaultContext = 128000
	// ClientModelOpenCodeDefaultOutput OpenCode output 缺省值
	ClientModelOpenCodeDefaultOutput = 64000
	// ClientModelPiDefaultMaxTokens Pi maxTokens 缺省值
	ClientModelPiDefaultMaxTokens = 16384
	// ClientModelOpenCodeNPM OpenCode provider npm 包名
	ClientModelOpenCodeNPM = "@ai-sdk/openai-compatible"
	// ClientModelOneMContext 1M 上下文阈值（达到则 Claude Code alias 加 [1m] 后缀）
	ClientModelOneMContext = 1_000_000
	// ClientModelClaudeOneMSuffix Claude Code 1M 上下文模型名后缀
	ClientModelClaudeOneMSuffix = "[1m]"

	ClientModelKeyModels = "models"
	ClientModelKeyName   = "name"
	ClientModelKeyAPIKey = "apiKey"
	ClientModelKeyAPI    = "api"
	ClientModelAPIOpenAI = "openai-completions"
	ClientModelKeyID     = "id"
	// ClientModelKeyProviders Pi models.json 顶层 provider 包裹键
	ClientModelKeyProviders = "providers"
	// ClientModelKeyBaseUrl Pi provider 的 baseUrl 字段（Pi 用小写 url，与 OpenCode 的 baseURL 不同）
	ClientModelKeyBaseUrl = "baseUrl"
	// ClientModelKeyProvider OpenCode opencode.json 顶层 provider 包裹键
	ClientModelKeyProvider = "provider"
	// ClientModelKeyNPM OpenCode provider 的 npm 包字段
	ClientModelKeyNPM = "npm"
	// ClientModelKeyOptions OpenCode provider 的 options 块
	ClientModelKeyOptions = "options"
	// ClientModelKeyBaseURL OpenCode provider 的 baseURL 字段（大小写与 Pi 的 baseUrl 不同）
	ClientModelKeyBaseURL = "baseURL"
	// ClientModelKeyHeaders OpenCode provider 的 headers 块
	ClientModelKeyHeaders = "headers"
	// ClientModelKeyContextWindow DSH 模型上下文窗口
	ClientModelKeyContextWindow = "contextWindow"
	// ClientModelKeyMaxTokens DSH 模型单次输出上限
	ClientModelKeyMaxTokens = "maxTokens"
	// ClientModelKeyInput DSH 模型输入模态
	ClientModelKeyInput = "input"
	// ClientModelKeyDisplayName DSH provider 展示名
	ClientModelKeyDisplayName = "displayName"
	// ClientModelKeyAPIKeyEnv DSH provider 的凭证引用名
	ClientModelKeyAPIKeyEnv = "apiKeyEnv"
	// ClientModelKeyRefs DSH 凭证文件的名字引用块
	ClientModelKeyRefs = "refs"
	// ClientModelKeyType Qoder provider 类型字段
	ClientModelKeyType = "type"
	// ClientModelKeyProtocol Qoder provider 协议字段
	ClientModelKeyProtocol = "protocol"
	// ClientModelKeyAuthType Qoder provider 鉴权方式字段
	ClientModelKeyAuthType = "authType"
	// ClientModelKeyModel Qoder 模型条目的模型名（也是 provider 的默认模型字段）
	ClientModelKeyModel                  = "model"
	ClientModelKeySmallModel             = "small_model"
	ClientModelOpenCodeAgent             = "agent"
	ClientModelOpenCodeAgents            = "agents"
	ClientModelOpenCodeMode              = "mode"
	ClientModelOpenCodeCommand           = "command"
	ClientModelOpenCodeCommands          = "commands"
	ClientModelOpenCodeEnabledProviders  = "enabled_providers"
	ClientModelOpenCodeDisabledProviders = "disabled_providers"

	ClientModelOpenCodePath      = ".config/opencode/opencode.json"
	ClientModelPiPath            = ".pi/agent/models.json"
	ClientModelMiniMaxDir        = ".minimax"
	ClientModelMiniMaxConfig     = "config.yaml"
	ClientModelMiniMaxDataEnv    = "MINIMAX_DATA_DIR"
	ClientModelMavisDataEnv      = "MAVIS_DATA_DIR"
	ClientModelMiniMaxCustomKind = "custom"
	ClientModelMiniMaxManual     = "manual"
	ClientModelQoderAnthropic    = "anthropic"
	ClientModelQoderAPIKey       = "api-key"
	// ClientModelCodexPath codex config 路径
	ClientModelCodexPath = ".codex/config.toml"
	// ClientModelClaudeCodePath claude code settings 路径
	ClientModelClaudeCodePath = ".claude/settings.json"
	// ClientModelQoderPath Qoder 国际版 settings 路径（相对 home）
	ClientModelQoderPath = ".qoder/settings.json"
	// ClientModelQoderCNPath Qoder 国内版 settings 路径（相对 home）
	ClientModelQoderCNPath = ".qoder-cn/settings.json"
	// ClientModelQoderProviderPrefix Qoder 自定义 provider 键前缀（与 Qoder UI 生成的键一致）
	ClientModelQoderProviderPrefix = "qoder-custom-"
	// ClientModelQoderProviderType Qoder provider 类型
	ClientModelQoderProviderType = "openai-compatible"
	// ClientModelQoderProtocol Qoder provider 协议
	ClientModelQoderProtocol = "openai"
	// ClientModelQoderAuthType Qoder provider 鉴权方式
	ClientModelQoderAuthType = "bearer"
	// ClientModelQoderThinkingMode Qoder 思考模式（openai 协议固定 enabled）
	ClientModelQoderThinkingMode = "enabled"
	// ClientModelQoderDefaultOutput Qoder maxOutputTokens 缺省值
	ClientModelQoderDefaultOutput = 8192
	// ClientModelDSHProfilesPath DSH profile 根目录（相对 home）
	ClientModelDSHProfilesPath = ".dsh/profiles"
	// ClientModelDSHPatchFile DSH profile 的补丁层文件名
	ClientModelDSHPatchFile = "cordis.patch.yml"
	// ClientModelDSHCredentialsFile DSH 凭证文件名（相对 DSH home）
	ClientModelDSHCredentialsFile = ".credentials.yaml"
	// ClientModelDSHDefaultProfile 无显式 profile 时优先使用的 profile 名
	ClientModelDSHDefaultProfile = "desktop"
	// ClientModelDSHEntryID DSH llm provider 条目的 patch id
	ClientModelDSHEntryID = "llm-pi-ai"
	// ClientModelDSHEntryName 该条目对应的 DSH 插件包名
	ClientModelDSHEntryName = "@deepseek-ai/dsh-llm-pi-ai"
	// ClientModelDSHProviderID 本工具写入 DSH providers 的 provider 标识
	ClientModelDSHProviderID = "aris"
	// ClientModelDSHProviderDisplayName provider 缺省展示名
	ClientModelDSHProviderDisplayName = "Aris"
	// ClientModelDSHCredentialRef 凭证引用名：同时写进 apiKeyEnv 与 credentials.refs
	ClientModelDSHCredentialRef = "ARIS_API_KEY"
	// ClientModelDSHPatchEntryPrefix patch 条目的 id 行前缀
	ClientModelDSHPatchEntryPrefix = "- id: "
	// ClientModelYAMLListItemPrefix YAML 顶层列表项前缀
	ClientModelYAMLListItemPrefix = "- "
	// ClientModelYAMLIndent YAML 两空格缩进
	ClientModelYAMLIndent = "  "
	// ClientModelYAMLKeySep YAML 键值分隔符
	ClientModelYAMLKeySep = ": "
	// ClientModelDSHCredentialsHeader 凭证文件缺失时的最小骨架
	ClientModelDSHCredentialsHeader = "version: 1\nrecords: {}\n"
	// ClientModelDSHNameWordSep 模型展示名的分词分隔符（alias 按 `-` 分词后逐词首字母大写）
	ClientModelDSHNameWordSep = "-"

	ClientModelLabelOpenCode   = "OpenCode"
	ClientModelLabelPi         = "Pi"
	ClientModelLabelCodex      = "Codex"
	ClientModelLabelClaudeCode = "Claude Code"
	// ClientModelLabelDSH DSH 展示名
	ClientModelLabelDSH = "DSH"
	// ClientModelLabelQoder Qoder 展示名
	ClientModelLabelQoder       = "Qoder"
	ClientModelLabelMiniMaxCode = "MiniMax Code"

	ClientModelAuthBearer   = "Bearer "
	ClientModelParentRel    = ".."
	ClientModelParentRelSep = "../"

	// ClientModelLabelArisMaaS Codex provider 展示名
	ClientModelLabelArisMaaS = "Aris MaaS"
	// ClientModelDefaultMemoryModel memories 表模型缺省值
	ClientModelDefaultMemoryModel = ""
	// ClientModelKeyEnv Claude Code settings.json 的 env 键
	ClientModelKeyEnv = "env"
	// ClientModelKeyReasoningEfforts DSH 模型推理强度映射键（思考级别 → 上游 reasoning_effort 值）
	ClientModelKeyReasoningEfforts = "reasoningEfforts"
	// ClientModelThinkingLevelOff Pi / DSH 的「关闭思考」级别；对应上游 reasoning_effort=none
	ClientModelThinkingLevelOff = "off"
	// ClientModelYAMLNullTag YAML null 标签（DSH reasoningEfforts 的 off: null）
	ClientModelYAMLNullTag = "!!null"
	// YAML 合并键不是普通字段；直接覆盖继承的映射可能丢失用户配置。
	ClientModelYAMLMergeTag = "!!merge"

	ClientModelClaudeEnvBaseURL   = "ANTHROPIC_BASE_URL"
	ClientModelClaudeEnvAuthToken = "ANTHROPIC_AUTH_TOKEN"
)
