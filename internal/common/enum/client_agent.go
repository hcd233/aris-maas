package enum

const (
	AgentStartupStarted byte = iota + 1
	AgentStartupAlreadyRunning
	AgentStartupAuthFailed
	AgentStartupRegisterFailed
	AgentStartupProtocolRejected
	AgentStartupConfigChanged
)

const (
	AgentLogLevelInvalid = iota
	AgentLogLevelInfo
	AgentLogLevelWarn
	AgentLogLevelError
)
