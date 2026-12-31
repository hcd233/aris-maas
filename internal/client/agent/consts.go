package agent

import (
	"time"

	"github.com/hcd233/aris-maas/internal/common/constant"
)

const (
	decimalBase       = 10
	markdownHeading   = "# "
	markdownItem      = "- "
	markdownCell      = " | "
	markdownDivider   = "---"
	markdownBold      = "**"
	agentDirName      = "agent"
	deviceFileName    = "device"
	deviceBytes       = 32
	groupOrOtherWrite = 0o022
)

const (
	directoryIDFormat = "%d:%d"
	daemonLockName    = "daemon.lock"
	statusFileName    = "status.json"
	stopPrefix        = "stop-"
	restartPrefix     = "restart-"
	restartCommand    = "restart"
	restartWorkerEnv  = "ARIS_AGENT_RESTART_BOOT"
	restartCause      = "agent ready to restart"
	startTimeout      = 10 * time.Second
	statusInterval    = 250 * time.Millisecond
	maxStatusBytes    = 64 << 10
	daemonEnv         = "ARIS_AGENT_CHILD"
	pathEnv           = "PATH"
	startCommand      = "start"
	readyFD           = 3
	controlFD         = 4
	childEnabled      = "1"
	envSeparator      = "="
	digestSeparator   = "\x00"
	handshakeSize     = 1
	firstByte         = 0
	resultBuffer      = 1
)

const (
	emptyField    = ""
	pendingPID    = 0
	fileStart     = 0
	noPermissions = 0
	ignoredMode   = 0
	singleLink    = 1
)

const (
	msgRestarted           = "agent.restarted"
	msgRestartPending      = "agent.restartPending"
	msgServicePending      = "agent.servicePending"
	msgManualStart         = "agent.manualStart"
	msgRestartFailed       = "agent.restartFailed"
	msgStartError          = "agent.startError"
	msgInitRequired        = "agent.initRequired"
	msgInvalidOrigin       = "agent.invalidOrigin"
	msgStartTimeout        = "agent.startTimeout"
	msgAuthError           = "agent.authError"
	msgProtocolError       = "agent.protocolError"
	msgRegisterError       = "agent.registerError"
	msgConfigChanged       = "agent.configChanged"
	msgStopping            = "agent.stopping"
	msgActiveConfigChanged = "agent.activeConfigChanged"
)

const (
	msgFilePermission = "agent.filePermission"
	msgBootUnknown    = "agent.bootUnknown"
	msgStatusRead     = "agent.statusRead"
	msgStopFailed     = "agent.stopFailed"
	msgStopTimeout    = "agent.stopTimeout"
)

const (
	started byte = iota + 1
	alreadyRunning
	authFailed
	registerFailed
	protocolRejected
	configChanged
)

// 设备与私有目录的内部错误上下文，不把底层错误传给启动命令。
const (
	generateDeviceMessage   = "generate device identity"
	openDeviceMessage       = "open device identity"
	inspectDeviceMessage    = "inspect device identity"
	invalidDeviceMessage    = "invalid device identity"
	readDeviceMessage       = "read device identity"
	lockDirectoryMessage    = "lock agent directory"
	invalidClientDirMessage = "invalid client directory"
	createClientDirMessage  = "create client directory"
	unsafeClientDirMessage  = "unsafe client directory"
	createAgentDirMessage   = "create agent directory"
	openAgentDirMessage     = "open agent directory"
	unsafeAgentDirMessage   = "unsafe agent directory"
)

const (
	emptyList         = 0
	firstIndex        = 0
	executableBits    = 0o111
	forbiddenPathByte = 0
	minRevision       = 0
	initialGeneration = 0
	noPendingPoll     = 0
	pollStep          = 1
	firstPart         = 0
	singlePart        = 1
	noSkipped         = 0
	firstItem         = 0
	partIndexOffset   = 1
	modelsFieldBytes  = len(`,"models":[]`)
)

const (
	unassignedSequence  = 0
	sequenceStep        = 1
	eventSeparatorBytes = 1
	verifyPrefixLength  = 1
	indexToCount        = 1
)

const (
	titleIDLength        = 8
	unnamedSessionPrefix = "#"
	retryCeiling         = 15 * time.Second
	retryJitterFactor    = 5
	retryMultiplier      = 2
	wakeBuffer           = 1
	noCapacity           = 0
	expiredLease         = 0
	configChangeCode     = "agent configuration changed"
)

const (
	maxRunning    = constant.AgentMaxRunning
	pollRetention = 2 * time.Minute
	leaseMargin   = 5 * time.Second
	flushDelay    = 50 * time.Millisecond
	batchLimit    = constant.AgentMaxEventCount
	outboxLimit   = 1 << 20
	// 每项至少包含序号、类型和分隔符。只预分配指针槽，背压由实际编码字节控制。
	outboxSlots     = outboxLimit / len(`{"seq":1,"type":""},`)
	envelopeReserve = constant.AgentEventReserve
	maxTaskRecords  = constant.AgentMaxEventRecords
	maxTaskBytes    = 8 << 20
	detailReserve   = 64 << 10
	// 含 120 字符改派名的失败终态单独预留空间。
	terminalReserve  = 1024
	backpressure     = 2 * time.Second
	drainTimeout     = 2 * time.Second
	drainIdleTimeout = 5 * time.Minute
)

const (
	privateDirMode  = 0o700
	privateFileMode = 0o600
	logFileName     = "agent.log"
	logBackupName   = logFileName + ".1"
	logMaxBytes     = 5 << 20
	logMaxLine      = 4 << 10
	logVerifyBlock  = 32 << 10
	logQueueSize    = 128
	logMinDupFD     = 3
	logCloseTimeout = 500 * time.Millisecond
	logPollInterval = 200 * time.Millisecond
	logNewline      = '\n'
	logLastByte     = 1
	logStartOffset  = 0
	logNoBits       = 0
)

const (
	logMinTail        = 0
	logMaxTail        = 10_000
	logNoCount        = 0
	logEmpty          = ""
	logAccessMessage  = "cannot access private agent logs"
	logOptionsMessage = "invalid agent log options"
)

const (
	logLevelInvalid = iota
	logLevelInfo
	logLevelWarn
	logLevelError
)

const (
	noWidth          = 0
	wideStatus       = 64
	pairColumns      = 2
	firstToolCount   = 2
	noNumericColumns = 4
	lastColumnOffset = 1
	dropControl      = -1
	space            = " "
	gap              = "  "
	lineBreak        = "\n"
	separator        = " · "
	panelName        = "Aris Agent"
	pidLabel         = "PID"
	pidFormat        = "%d (%s)"
	codexName        = "Codex"
	piName           = "Pi"
	startHint        = "aris agent start"
	statusHint       = "aris agent status"
	stopHint         = "aris agent stop"
	logsHint         = "aris agent logs"
	warningsHint     = logsHint + " --level warn --tail 20"
)

const (
	msgStarting          = "agent.starting"
	msgConfigStage       = "agent.configStage"
	msgConnectStage      = "agent.connectStage"
	msgStartFailed       = "agent.startFailed"
	msgNoticeTarget      = "agent.noticeTarget"
	msgMode              = "agent.mode"
	msgBackground        = "agent.background"
	msgAccess            = "agent.access"
	msgAccount           = "agent.account"
	msgNoticeAccess      = "agent.noticeAccess"
	msgOperations        = "agent.operations"
	msgNoticeActions     = "agent.noticeActions"
	msgOnline            = "agent.online"
	msgNoticeContent     = "agent.noticeContent"
	msgRetention         = "agent.retention"
	msgNoticeReplay      = "agent.noticeReplay"
	msgPermissions       = "agent.permissions"
	msgNoticePermissions = "agent.noticePermissions"
	msgDevice            = "agent.device"
	msgStopAction        = "agent.stopAction"
	msgStartAction       = "agent.startAction"
	msgStatusAction      = "agent.statusAction"
	msgExisting          = "agent.existing"
	msgConnected         = "agent.connected"
	msgNoTools           = "agent.noTools"
	msgSyncingTools      = "agent.syncingTools"
	msgListSeparator     = "agent.listSeparator"
	msgNotRunning        = "agent.notRunning"
	msgStopped           = "agent.stopped"
	msgRegistering       = "agent.registering"
	msgRunning           = "agent.running"
	msgReconnecting      = "agent.reconnecting"
)

const (
	msgConnection    = "agent.connection"
	msgHeartbeat     = "agent.heartbeat"
	msgSync          = "agent.sync"
	msgActive        = "agent.active"
	msgDirectory     = "agent.directory"
	msgNotReported   = "agent.notReported"
	msgTools         = "agent.tools"
	msgName          = "agent.name"
	msgState         = "agent.state"
	msgWorkspaces    = "agent.workspaces"
	msgSessions      = "agent.sessions"
	msgSkipped       = "agent.skipped"
	msgReady         = "agent.ready"
	msgMissing       = "agent.missing"
	msgDegraded      = "agent.degraded"
	msgSyncing       = "agent.syncing"
	msgSkippedNotice = "agent.skippedNotice"
	msgSyncNotice    = "agent.syncNotice"
	msgLogNotice     = "agent.logNotice"
	msgTaskNotice    = "agent.taskNotice"
	msgViewLogs      = "agent.viewLogs"
)

const (
	noColorEnv    = "NO_COLOR"
	logName       = "agent"
	logPID        = "pid"
	logTool       = "tool"
	logAction     = "action"
	logReason     = "reason"
	logTraceID    = "traceID"
	logDuration   = "duration"
	logWorkspaces = "workspaces"
	logSessions   = "sessions"
	logSkipped    = "skipped"
)

const (
	msgReasonAuth        = "agent.reasonAuth"
	msgReasonNetwork     = "agent.reasonNetwork"
	msgReasonRejected    = "agent.reasonRejected"
	msgReasonLocal       = "agent.reasonLocal"
	msgReasonQueue       = "agent.reasonQueue"
	msgReasonInterrupted = "agent.reasonInterrupted"
	msgReasonTarget      = "agent.reasonTarget"
	msgReasonBusy        = "agent.reasonBusy"
	msgReasonUnsupported = "agent.reasonUnsupported"
	msgReasonApproval    = "agent.reasonApproval"
	msgReasonNative      = "agent.reasonNative"
	msgReasonLimit       = "agent.reasonLimit"
	msgReasonHistory     = "agent.reasonHistory"
	msgUnknownReason     = "agent.unknownReason"
)

const (
	autostartFileName      = "autostart"
	autostartVersion       = "autostart-v1:"
	autostartVersion2      = "autostart-v2:"
	autostartMaxBytes      = len(autostartVersion2) + 36 + len(digestSeparator) + 64
	autostartProbeByte     = 1 // 多读一字节，拒绝带额外内容的授权文件。
	autostartLockName      = "autostart.lock"
	serviceLabel           = "top.lvlvko.aris.agent"
	serviceUnitName        = "aris-agent.service"
	darwinAgentsDir        = "Library/LaunchAgents"
	systemdUserDir         = ".config/systemd/user"
	systemdWantsDir        = "default.target.wants"
	plistFileName          = serviceLabel + ".plist"
	serviceThrottleSeconds = 10
	foregroundEnv          = "ARIS_AGENT_FOREGROUND"
	foregroundEnabled      = "1"
	foregroundEnvEntry     = "ARIS_AGENT_FOREGROUND=1"
	launchctlCommand       = "launchctl"
	systemctlCommand       = "systemctl"
	launchctlBootstrap     = "bootstrap"
	launchctlPrint         = "print"
	launchctlKickstart     = "kickstart"
	launchctlLoad          = "load"
	launchctlGUI           = "gui/"
	launchctlForceFlag     = "-w"
	systemctlReload        = "daemon-reload"
	unitQuoteFormat        = "%q"
	envPathFormat          = "PATH=%s"
	plistPathSep           = ":"
	launchctlSep           = "/"
	unitWantsTarget        = "../" + serviceUnitName
	systemctlUserFlag      = "--user"
	unitArgSep             = " "
	noSymlinkBits          = 0
)

const (
	msgServiceUnitConflict    = "agent.serviceUnitConflict"
	msgServiceInstallWarning  = "agent.serviceInstallWarning"
	msgServiceActivateWarning = "agent.serviceActivateWarning"
)
