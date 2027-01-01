package constant

import "time"

const AgentUnsetTimestamp = 0

const (
	AgentFirstPart    = 0
	AgentSinglePart   = 1
	AgentArgumentRoot = 0
	AgentDepthStep    = 1
)

const (
	AgentMarkdownHeading   = "# "
	AgentMarkdownCell      = " | "
	AgentMarkdownDivider   = "---"
	AgentMarkdownBold      = "**"
	AgentDirName           = "agent"
	AgentDeviceFileName    = "device"
	AgentDeviceBytes       = 32
	AgentGroupOrOtherWrite = 0o022
)

const (
	AgentDirectoryIDFormat = "%d:%d"
	AgentDaemonLockName    = "daemon.lock"
	AgentStatusFileName    = "status.json"
	AgentStopPrefix        = "stop-"
	AgentRestartPrefix     = "restart-"

	AgentRestartWorkerEnv = "ARIS_AGENT_RESTART_BOOT"
	AgentRestartCause     = "agent ready to restart"
	AgentStartTimeout     = 10 * time.Second
	AgentStatusInterval   = 250 * time.Millisecond
	AgentMaxStatusBytes   = 64 << 10
	AgentDaemonEnv        = "ARIS_AGENT_CHILD"
	AgentPathEnv          = "PATH"

	AgentReadyFD       = 3
	AgentControlFD     = 4
	AgentChildEnabled  = "1"
	AgentEnvSeparator  = "="
	AgentHandshakeSize = 1

	AgentResultBuffer = 1
)

const AgentFileStart = 0

// 设备与私有目录的内部错误上下文，不把底层错误传给启动命令。
const (
	AgentGenerateDeviceMessage   = "generate device identity"
	AgentOpenDeviceMessage       = "open device identity"
	AgentInspectDeviceMessage    = "inspect device identity"
	AgentInvalidDeviceMessage    = "invalid device identity"
	AgentReadDeviceMessage       = "read device identity"
	AgentLockDirectoryMessage    = "lock agent directory"
	AgentInvalidClientDirMessage = "invalid client directory"
	AgentCreateClientDirMessage  = "create client directory"
	AgentUnsafeClientDirMessage  = "unsafe client directory"
	AgentCreateAgentDirMessage   = "create agent directory"
	AgentOpenAgentDirMessage     = "open agent directory"
	AgentUnsafeAgentDirMessage   = "unsafe agent directory"
)

const (
	AgentForbiddenPathByte = 0
	AgentMinRevision       = 0
	AgentInitialGeneration = 0
	AgentNoPendingPoll     = 0
	AgentPollStep          = 1

	AgentNoSkipped        = 0
	AgentFirstItem        = 0
	AgentPartIndexOffset  = 1
	AgentModelsFieldBytes = len(`,"models":[]`)
)

const (
	AgentUnassignedSequence  = 0
	AgentSequenceStep        = 1
	AgentEventSeparatorBytes = 1
	AgentVerifyPrefixLength  = 1
	AgentIndexToCount        = 1
)

const (
	AgentTitleIDLength        = 8
	AgentUnnamedSessionPrefix = "#"
	AgentRetryCeiling         = 15 * time.Second
	AgentRetryJitterFactor    = 5
	AgentRetryMultiplier      = 2
	AgentWakeBuffer           = 1
	AgentNoCapacity           = 0
	AgentExpiredLease         = 0
	AgentConfigChangeCode     = "agent configuration changed"
)

const (
	AgentPollRetention = 2 * time.Minute
	AgentLeaseMargin   = 5 * time.Second
	AgentFlushDelay    = 50 * time.Millisecond

	AgentOutboxLimit = 1 << 20
	// 每项至少包含序号、类型和分隔符。只预分配指针槽，普通事件按实际编码字节控制背压。
	AgentOutboxSlots = AgentOutboxLimit / len(`{"seq":1,"type":""},`)

	AgentMaxTaskBytes = 8 << 20
	// 含 120 字符改派名的失败终态单独预留空间。
	AgentTerminalReserve  = 1024
	AgentBackpressure     = 2 * time.Second
	AgentDrainTimeout     = 2 * time.Second
	AgentDrainIdleTimeout = 5 * time.Minute
)

const (
	AgentLogFileName     = "agent.log"
	AgentLogBackupName   = AgentLogFileName + ".1"
	AgentLogMaxBytes     = 5 << 20
	AgentLogMaxLine      = 4 << 10
	AgentLogVerifyBlock  = 32 << 10
	AgentLogQueueSize    = 128
	AgentLogMinDupFD     = 3
	AgentLogCloseTimeout = 500 * time.Millisecond
	AgentLogPollInterval = 200 * time.Millisecond
	AgentLogNewline      = '\n'
	AgentLogLastByte     = 1
	AgentLogStartOffset  = 0
	AgentLogNoBits       = 0
)

const (
	AgentLogMinTail        = 0
	AgentLogMaxTail        = 10_000
	AgentLogNoCount        = 0
	AgentLogEmpty          = ""
	AgentLogAccessMessage  = "cannot access private agent logs"
	AgentLogOptionsMessage = "invalid agent log options"
)

const (
	AgentNoWidth          = 0
	AgentWideStatus       = 64
	AgentPairColumns      = 2
	AgentFirstToolCount   = 2
	AgentNoNumericColumns = 4
	AgentLastColumnOffset = 1
	AgentDropControl      = -1

	AgentSeparator       = " · "
	AgentPanelName       = "Aris Agent"
	AgentPIDLabel        = "PID"
	AgentPIDFormat       = "%d (%s)"
	AgentCodexName       = "Codex"
	AgentPiName          = "Pi"
	AgentDSHName         = "DSH Web"
	AgentMiniMaxCodeName = "MiniMax Code"
	AgentQoderCNName     = "Qoder CN"
	AgentStartHint       = "aris agent start"
	AgentStatusHint      = "aris agent status"
	AgentStopHint        = "aris agent stop"
	AgentLogsHint        = "aris agent logs"
	AgentWarningsHint    = AgentLogsHint + " --level warn --tail 20"
)

const (
	AgentLogName       = "agent"
	AgentLogPID        = "pid"
	AgentLogTool       = "tool"
	AgentLogAction     = "action"
	AgentLogReason     = "reason"
	AgentLogTraceID    = "traceID"
	AgentLogDuration   = "duration"
	AgentLogWorkspaces = "workspaces"
	AgentLogSessions   = "sessions"
	AgentLogSkipped    = "skipped"
)

const (
	AgentAutostartFileName      = "autostart"
	AgentAutostartVersion       = "autostart-v1:"
	AgentAutostartVersion2      = "autostart-v2:"
	AgentAutostartMaxBytes      = len(AgentAutostartVersion2) + 36 + len(ClientDigestSeparator) + 64
	AgentAutostartProbeByte     = 1 // 多读一字节，拒绝带额外内容的授权文件。
	AgentAutostartLockName      = "autostart.lock"
	AgentServiceLabel           = "top.lvlvko.aris.agent"
	AgentServiceUnitName        = "aris-agent.service"
	AgentDarwinAgentsDir        = "Library/LaunchAgents"
	AgentSystemdUserDir         = ".config/systemd/user"
	AgentSystemdWantsDir        = "default.target.wants"
	AgentPlistFileName          = AgentServiceLabel + ".plist"
	AgentServiceThrottleSeconds = 10
	AgentForegroundEnv          = "ARIS_AGENT_FOREGROUND"
	AgentForegroundEnabled      = "1"
	AgentForegroundEnvEntry     = "ARIS_AGENT_FOREGROUND=1"
	AgentLaunchctlCommand       = "launchctl"
	AgentSystemctlCommand       = "systemctl"
	AgentLaunchctlBootstrap     = "bootstrap"
	AgentLaunchctlPrint         = "print"
	AgentLaunchctlKickstart     = "kickstart"
	AgentLaunchctlLoad          = "load"
	AgentLaunchctlGUI           = "gui/"
	AgentLaunchctlForceFlag     = "-w"
	AgentSystemctlStart         = "start"
	AgentSystemctlReload        = "daemon-reload"
	AgentUnitQuoteFormat        = "%q"
	AgentEnvPathFormat          = "PATH=%s"
	AgentPlistPathSep           = ":"
	AgentLaunchctlSep           = "/"
	AgentUnitWantsTarget        = "../" + AgentServiceUnitName
	AgentSystemctlUserFlag      = "--user"
	AgentUnitArgSep             = " "
	AgentNoSymlinkBits          = 0
)

const (
	AgentMaxLine      = 16 << 20
	AgentRedactedText = "[REDACTED]"
)

const (
	AgentJSONObjectStart = "{"
	AgentJSONArrayStart  = "["
	AgentJSONArrayEnd    = "]"
)

const AgentPlistTemplate = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>%s</string>
  <key>ProgramArguments</key>
  <array>
    <string>%s</string>
    <string>%s</string>
    <string>%s</string>
  </array>
  <key>WorkingDirectory</key><string>%s</string>
  <key>RunAtLoad</key><true/>
  <key>KeepAlive</key>
  <dict><key>SuccessfulExit</key><false/></dict>
  <key>ThrottleInterval</key><integer>%d</integer>
  <key>EnvironmentVariables</key>
  <dict><key>PATH</key><string>%s</string><key>ARIS_AGENT_FOREGROUND</key><string>1</string></dict>
</dict>
</plist>
`

const AgentUnitTemplate = `[Unit]
Description=Aris local Agent
[Service]
Type=simple
WorkingDirectory=%s
ExecStart=%s
Environment=%s
Environment=` + AgentForegroundEnvEntry + `
Restart=on-failure
RestartSec=%ds
[Install]
WantedBy=default.target
`
