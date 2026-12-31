package status

const (
	noConfig                = ""
	noKey                   = ""
	keySuffixLength         = 4
	maskPrefix              = "••••"
	emptyProviderList       = 0
	markdownTitle           = "# "
	markdownSection         = "\n## "
	markdownItem            = "- "
	detailSeparator         = " · "
	absentHost              = ""
	hostSuffixes            = "?#"
	resolveConfigDiagnostic = "cannot resolve configuration directory: HOME is not set"
	rowIndent               = "  "
	blankLine               = ""
	lineBreak               = "\n"
	noDetail                = ""
)

const (
	msgTitle          = "status.title"
	msgChecking       = "status.checking"
	msgServer         = "status.server"
	msgNotInitialized = "status.notInitialized"
	msgInitHint       = "status.initHint"
	msgAuth           = "status.auth"
	msgNotConfigured  = "status.notConfigured"
	msgKeyValid       = "status.keyValid"
	msgKeyInvalid     = "status.keyInvalid"
	msgProviders      = "status.providers"
	msgProviderLabel  = "status.providerLabel"
	msgMissing        = "status.missing"
	msgNoneFound      = "status.noneFound"
	msgListSeparator  = "status.listSeparator"
)
