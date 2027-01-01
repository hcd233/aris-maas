package constant

import "time"

const (
	AgentLiveHeader          = "X-Aris-Live"
	AgentLiveEnabled         = "1"
	AgentCodexEvent          = "event_msg"
	AgentCodexBegan          = "task_started"
	AgentCodexAborted        = "turn_aborted"
	AgentCodexEnded          = "task_complete"
	AgentWatchRoot           = "/"
	AgentWatchJSONL          = ".jsonl"
	AgentWatchLimit          = 4096
	AgentWatchMerge          = 100 * time.Millisecond
	AgentWatchRescan         = 300 * time.Millisecond
	AgentWatchRetry          = 700 * time.Millisecond
	AgentCodexHome           = "CODEX_HOME"
	AgentCodexDir            = ".codex"
	AgentCodexSessions       = "sessions"
	AgentLiveMaxSeq          = 1<<53 - 1
	AgentLiveSeqField        = "seq"
	AgentLivePoll            = 15 * time.Second
	AgentLivePing            = 2 * time.Second
	AgentLiveReaders         = 8
	AgentLiveChannel         = "live:catalog"
	AgentLiveTargetChannel   = "live:event:"
	AgentLiveWatchChannel    = "live:watch:"
	AgentLiveOpen            = "open"
	AgentLiveRead            = "read"
	AgentLiveClose           = "close"
	AgentLivePublish         = "publish"
	AgentLiveWatch           = "watch"
	AgentLiveWatchRoute      = "/watch"
	AgentLivePublishRoute    = "/live"
	AgentLiveStreamRoute     = "/live/stream"
	ArisClientAgentWatchPath = CLIAPIPrefix + AgentGroupPath + AgentLiveWatchRoute
	ArisClientAgentLivePath  = CLIAPIPrefix + AgentGroupPath + AgentLivePublishRoute
)

var AgentLinuxDistros = []string{"ubuntu", "debian", "fedora", "rhel", "centos", "rocky", "almalinux", "arch", "manjaro", "alpine", "linuxmint", "opensuse"}

const (
	AgentSUSE            = "opensuse"
	AgentSUSELeap        = "opensuse-leap"
	AgentSUSETumbleweed  = "opensuse-tumbleweed"
	AgentSingleQuote     = `'`
	AgentDoubleQuote     = `"`
	AgentLinux           = "linux"
	AgentDistroHeader    = "X-Aris-Distro"
	AgentReleaseFile     = "/etc/os-release"
	AgentReleaseFallback = "/usr/lib/os-release"
	AgentReleaseLimit    = 64 * 1024
	AgentReleaseID       = "ID="
)
