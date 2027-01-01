package constant

const (
	ArisClientRootDirName    = ".aris"
	ArisClientConfigFileName = "config.json"
	ArisClientBinaryFileName = "aris"

	ArisClientSchemeHTTPS = "https"

	// ArisClientCheckPath 客户端校验 API Key 的绝对路径。
	//
	// 与服务端注册路径同源派生（CLI 前缀 + 组内 RoutePath），不得各自硬编码——
	// 路径改名只需改 CLIAPIPrefix 与对应 RoutePath（CR M1）。
	ArisClientCheckPath = CLIAPIPrefix + ArisClientCheckRoutePath

	ClientModelsListPath = ClientModelsAPIPrefix + ClientModelsRoutePath

	ArisClientDevTTYPath = "/dev/tty"
)

const (
	ArisClientAgentRegisterPath = CLIAPIPrefix + AgentGroupPath + AgentRegisterRoutePath
	ArisClientAgentReportPath   = CLIAPIPrefix + AgentGroupPath + AgentReportRoutePath
	ArisClientAgentPollPath     = CLIAPIPrefix + AgentGroupPath + AgentPollRoutePath
	ArisClientAgentEventPath    = CLIAPIPrefix + AgentGroupPath + AgentEventRoutePath
	ArisClientAgentOfflinePath  = CLIAPIPrefix + AgentGroupPath + AgentOfflineRoutePath
)

const (
	ClientEmptyList        = 0
	ClientNoBytes          = 0
	ClientVersionSeparator = "."
)

const (
	ClientFirstIndex    = 0
	ClientFirstByte     = 0
	ClientPathSeparator = "/"
)

const ClientMarkdownItem = "- "

const ClientDigestSeparator = "\x00"

const (
	ClientSpace = " "
	ClientGap   = "  "
)

const ClientNoColorEnv = "NO_COLOR"

const ClientOverflowProbeBytes = 1

const ClientEmptyLength = 0

const ClientDarwin = "darwin"

// 向导按键与屏幕布局。按键值不随提示语言变化。
const ClientRowIndent = "  "

const (
	APIKeyScopeMine = "mine"

	ArisClientInstallOriginErrorMessage = "Failed to determine server origin."
	ArisClientInstallGenErrorMessage    = "Failed to generate install script."
	ArisClientInstallScriptTmplName     = "install"
)
