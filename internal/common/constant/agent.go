package constant

import "time"

const (
	AgentMaxDetailBytes   = 16 * 1024
	AgentMaxToolNameBytes = 128
)

const AgentStreamHeartbeat = 10 * time.Second

const (
	AgentPollTimeout      = 25 * time.Second
	AgentMaxResponseBytes = 1 << 20

	AgentURLSuffixes  = "?#"
	AgentIPv4Loopback = "127.0.0.1"
)
