package constant

import "time"

const (
	AgentDSHName           = "DSH Desktop"
	AgentDSHGrant          = "dsh.enabled"
	DSHDesktopBundle       = "@deepseek-ai/dsh-desktop-host"
	DSHExternalBundle      = "dsh-aris-bridge"
	DSHEntryID             = "aris-bridge"
	DSHProfileBytes        = 4 << 20
	DSHFirstColumn         = 1
	DSHFirstLine           = 1
	DSHSingleItem          = 1
	DSHMappingPair         = 2
	DSHCarriageReturn      = "\r"
	DSHComment             = "#"
	DSHManifestKey         = "dsh"
	DSHProfileKey          = "profile"
	DSHBundlesKey          = "bundles"
	DSHEmptyPatch          = "[]"
	DSHBridgeHeader        = "// Managed by Aris Agent."
	AgentMsgDSHUnavailable = "agent.dshUnavailable"
	AgentMsgDSHCleanup     = "agent.dshCleanup"
	DSHCursorSeparator     = "."
	DSHSocket              = "bridge.sock"
	DSHNetwork             = "unix"
	DSHList                = "list"
	DSHWatch               = "watch"
	DSHProceed             = `{"proceed":true}`
	DSHAccepted            = "accepted"
	DSHMessage             = "message"
	DSHReadTimeout         = 15 * time.Second
)
