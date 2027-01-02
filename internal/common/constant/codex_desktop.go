package constant

import "time"

const (
	CodexDesktopEnv          = "ARIS_CODEX_DESKTOP"
	CodexDesktopDisabled     = "0"
	CodexChatGPTApp          = "/Applications/ChatGPT.app"
	CodexDesktopApp          = "/Applications/Codex.app"
	CodexBundledCLI          = "Contents/Resources/codex-cli/bin/codex"
	CodexDesktopTimeout      = 3 * time.Second
	CodexConfirmationTimeout = 10 * time.Minute
	CodexAppInfo             = "/usr/bin/lsappinfo"
	CodexAppFind             = "find"
	CodexAppBundleID         = "bundleID=com.openai.codex"
	CodexAppBundlePath       = "bundlepath="
	CodexAppInstance         = "ASN:"
	CodexOpen                = "/usr/bin/open"
	CodexOpenBackground      = "-g"
	CodexOpenApp             = "-a"
	CodexOpenURL             = "-u"
	CodexThreadURL           = "codex://threads/"
)
